// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package engineregistry

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

const (
	Toolchain                  = "github.com/alexandremahdhaoui/forge-self-factory"
	IndexFile                  = "index.json"
	SignatureFile              = "index.json.sig"
	MirrorEnv                  = "FORGE_DIST_MIRROR"
	LastReleaseWithoutRegistry = "v0.59.0"

	largestIndex    = 16 << 20
	largestProgram  = 1 << 30
	longestDownload = 5 * time.Minute
)

var (
	ErrNoRegistry = errors.New("this version has no registry of engines")

	errAbsent = errors.New("the source has no such file")

	digestForm = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

type Reader struct {
	Address string
	Cache   string
	Store   string
	Mirror  string
	Keys    Keys
}

func NewReader() (Reader, error) {
	keys, err := PublicKeys()
	if err != nil {
		return Reader{}, err
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		return Reader{}, fmt.Errorf("finding the cache of the registry: %w", err)
	}

	return Reader{
		Address: Toolchain,
		Cache:   filepath.Join(cache, "forge", "registry"),
		Store:   toolresolver.StoreDir(),
		Mirror:  os.Getenv(MirrorEnv),
		Keys:    keys,
	}, nil
}

func (r Reader) Read(ctx context.Context, version string) (registrytypes.Index, error) {
	index, err := r.read(ctx, version)
	if err != nil {
		return registrytypes.Index{}, fmt.Errorf("reading the registry %s %s: %w", r.Address, version, err)
	}

	return index, nil
}

func (r Reader) read(ctx context.Context, version string) (registrytypes.Index, error) {
	if err := allowlist.Address(r.Address); err != nil {
		return registrytypes.Index{}, err
	}

	if !HasRegistry(version) {
		return registrytypes.Index{}, fmt.Errorf("%w. Only a release after %s has one", ErrNoRegistry, LastReleaseWithoutRegistry)
	}

	directory := filepath.Join(r.Cache, filepath.FromSlash(r.Address), version)

	if index, err := r.keptIn(directory, version); err == nil {
		return index, nil
	}

	return r.download(ctx, directory, version)
}

func HasRegistry(version string) bool {
	return semver.Canonical(version) == version && semver.Prerelease(version) == "" && semver.Compare(version, LastReleaseWithoutRegistry) > 0
}

func (r Reader) keptIn(directory, version string) (registrytypes.Index, error) {
	text, errOfText := os.ReadFile(filepath.Join(directory, IndexFile))
	signature, errOfSignature := os.ReadFile(filepath.Join(directory, SignatureFile))

	if err := errors.Join(errOfText, errOfSignature); err != nil {
		return registrytypes.Index{}, err
	}

	return r.open(text, signature, version)
}

func (r Reader) open(text, signature []byte, version string) (registrytypes.Index, error) {
	index, err := Open(text, signature, r.Keys)
	if err != nil {
		return registrytypes.Index{}, err
	}

	if index.Release.Repo != r.Address || index.Release.Tag != version {
		return registrytypes.Index{}, fmt.Errorf("%w, because its source answers with the registry %s %s", ErrUnproven, index.Release.Repo, index.Release.Tag)
	}

	return index, nil
}

func Open(text, signature []byte, known Keys) (registrytypes.Index, error) {
	if !known.Verify(text, signature) {
		return registrytypes.Index{}, fmt.Errorf("%w, because its signature fits no public key of this program. "+
			"For a newer release, install the newest forge. For an older release, use the engine of a newer one", ErrUnproven)
	}

	var index registrytypes.Index
	if err := json.Unmarshal(text, &index); err != nil {
		return registrytypes.Index{}, fmt.Errorf("parsing %s: %w", IndexFile, err)
	}

	return index, nil
}

func (r Reader) download(ctx context.Context, directory, version string) (registrytypes.Index, error) {
	signature, err := r.fetch(ctx, version, SignatureFile, largestIndex, func() {})
	if errors.Is(err, errAbsent) {
		return registrytypes.Index{}, fmt.Errorf("%w, because its signature %s is missing: %w", ErrUnproven, SignatureFile, err)
	}

	if err != nil {
		return registrytypes.Index{}, err
	}

	text, err := r.fetch(ctx, version, IndexFile, largestIndex, func() {})
	if err != nil {
		return registrytypes.Index{}, err
	}

	index, err := r.open(text, signature, version)
	if err != nil {
		return registrytypes.Index{}, err
	}

	if err := errors.Join(
		writeWhole(filepath.Join(directory, SignatureFile), signature, 0o644),
		writeWhole(filepath.Join(directory, IndexFile), text, 0o644),
	); err != nil {
		return registrytypes.Index{}, fmt.Errorf("keeping a copy of the registry: %w", err)
	}

	return index, nil
}

func (r Reader) Program(ctx context.Context, index registrytypes.Index, tool registrytypes.Tool, platform string) (string, bool, error) {
	program, released := tool.Platforms[platform]
	if !released {
		return "", false, nil
	}

	if !digestForm.MatchString(program.Digest) {
		return "", false, fmt.Errorf("the registry %s %s names the digest %q for %s, and a digest is sha256 with 64 letters", index.Release.Repo, index.Release.Tag, program.Digest, tool.Name)
	}

	file := filepath.Join(r.Store, "blobs", "sha256", strings.TrimPrefix(program.Digest, "sha256:"))

	defer oneAtATime(file)()

	if digest, err := forge.DigestFile(file); err == nil && digest == program.Digest {
		return file, true, nil
	}

	content, err := r.fetch(ctx, index.Release.Tag, program.Asset, largestProgram, func() {
		_, _ = fmt.Fprintf(os.Stderr, "downloading %s %s, %s\n", tool.Name, index.Release.Tag, megabytes(program.Size))
	})
	if err != nil {
		return "", false, fmt.Errorf("downloading the program of the engine %s: %w", tool.Name, err)
	}

	if digest := digestOf(content); digest != program.Digest {
		return "", false, fmt.Errorf("the program %s has the digest %s, and the registry %s %s names %s, so forge does not start it",
			program.Asset, digest, index.Release.Repo, index.Release.Tag, program.Digest)
	}

	if err := writeWhole(file, content, 0o555); err != nil {
		return "", false, fmt.Errorf("keeping the program %s: %w", program.Asset, err)
	}

	return file, true, nil
}

var downloads sync.Map

func oneAtATime(file string) (leave func()) {
	download, _ := downloads.LoadOrStore(file, &sync.Mutex{})
	download.(*sync.Mutex).Lock()

	return download.(*sync.Mutex).Unlock
}

func megabytes(size int64) string {
	const megabyte = 1_000_000

	return fmt.Sprintf("%d MB", max(1, (size+megabyte/2)/megabyte))
}

func (r Reader) fetch(ctx context.Context, version, name string, largest int64, beforeTheContent func()) ([]byte, error) {
	if name == "" || name != filepath.Base(name) {
		return nil, fmt.Errorf("%q is no name of a released file", name)
	}

	source := r.Mirror
	if source == "" {
		source = "https://" + r.Address + "/releases/download/" + version
	}

	if !strings.HasPrefix(source, "http://") && !strings.HasPrefix(source, "https://") {
		content, err := os.ReadFile(filepath.Join(source, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("%w: %w", errAbsent, err)
		}

		return content, err
	}

	ctx, cancel := context.WithTimeout(ctx, longestDownload)
	defer cancel()

	question, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(source, "/")+"/"+name, nil)
	if err != nil {
		return nil, err
	}

	failed := func(reason error) error {
		return &DownloadError{Source: strings.TrimSuffix(question.URL.Redacted(), "/"+name), Reason: reason}
	}

	answer, err := http.DefaultClient.Do(question)
	if err != nil {
		var withAddress *url.Error
		if errors.As(err, &withAddress) {
			err = withAddress.Err
		}

		return nil, failed(err)
	}

	defer func() { _ = answer.Body.Close() }()

	switch answer.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: %s answers %s", errAbsent, question.URL.Redacted(), answer.Status)
	default:
		return nil, failed(fmt.Errorf("the server answers %s", answer.Status))
	}

	beforeTheContent()

	content, err := io.ReadAll(io.LimitReader(answer.Body, largest+1))
	if err != nil {
		return nil, failed(err)
	}

	if int64(len(content)) > largest {
		return nil, fmt.Errorf("%s has more than %d bytes", question.URL.Redacted(), largest)
	}

	return content, nil
}

type DownloadError struct {
	Source string
	Reason error
}

func (e *DownloadError) Error() string {
	return fmt.Sprintf("forge cannot download from %s: %v", e.Source, e.Reason)
}

func (e *DownloadError) Unwrap() error { return e.Reason }

func digestOf(content []byte) string {
	sum := sha256.Sum256(content)

	return "sha256:" + hex.EncodeToString(sum[:])
}

func writeWhole(file string, content []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}

	part, err := writeWhileNoProgramStarts(filepath.Dir(file), content)
	defer func() { _ = os.Remove(part) }()

	if err != nil {
		return err
	}

	if err := os.Chmod(part, mode); err != nil {
		return err
	}

	return os.Rename(part, file)
}

func writeWhileNoProgramStarts(directory string, content []byte) (string, error) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	part, err := os.CreateTemp(directory, ".part-")
	if err != nil {
		return "", err
	}

	_, err = part.Write(content)

	return part.Name(), errors.Join(err, part.Close())
}
