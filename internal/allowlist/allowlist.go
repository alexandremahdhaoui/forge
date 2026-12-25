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

package allowlist

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/alexandremahdhaoui/forge/internal/adapter/userconfigadapter"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
)

const allowedByDefault = "github.com/alexandremahdhaoui"

var needsNoQuotesInYAML = regexp.MustCompile(`^[A-Za-z0-9/][A-Za-z0-9/._~+-]*(:[0-9]+/[A-Za-z0-9/._~+-]*)?$`)

type list struct {
	addresses   []string
	directories []string
}

func Address(address string) error {
	allowed, err := read()
	if err != nil {
		return err
	}

	if err := RefuseLogin(address); err != nil {
		return fmt.Errorf("forge denies it: %w", err)
	}

	bare, _, _ := strings.Cut(address, "@")
	bare = withLowerCaseHost(bare)

	if !isAddress(bare) {
		return fmt.Errorf("forge denies %q, because it is no complete address such as github.com/NAME/REPOSITORY", WithoutLogin(address))
	}

	if allowed.carriesAddress(bare) {
		return nil
	}

	return denied("the address "+bare, bare)
}

func Remote(remote string) error {
	if filepath.IsAbs(remote) {
		if err := RefuseLogin(remote); err != nil {
			return fmt.Errorf("forge denies it: %w", err)
		}

		_, err := Directory(remote)

		return err
	}

	address, ok := addressOfRemote(remote)
	if !ok {
		return fmt.Errorf("forge denies %q, because it is neither a complete address of https or ssh nor an absolute directory", WithoutLogin(remote))
	}

	return Address(address)
}

type AllowedDirectory struct {
	directory workdir.Directory
}

func (a AllowedDirectory) Directory() workdir.Directory {
	return a.directory
}

func (a AllowedDirectory) Path() string {
	return a.directory.Path()
}

func Directory(dir string) (AllowedDirectory, error) {
	resolved, err := workdir.Resolve(dir)
	if err != nil {
		return AllowedDirectory{}, err
	}

	allowed, err := read()
	if err != nil {
		return AllowedDirectory{}, err
	}

	if allowed.carriesDirectory(resolved.Path()) {
		return AllowedDirectory{directory: resolved}, nil
	}

	_, inside, err := repositoryRootAbove(resolved.Path())
	if err != nil {
		return AllowedDirectory{}, err
	}

	if !inside {
		return AllowedDirectory{}, denied(fmt.Sprintf("the directory %q is in no git repository and", resolved.Path()), resolved.Path())
	}

	if err := allowed.checkRepositoriesAround(resolved.Path()); err != nil {
		return AllowedDirectory{}, err
	}

	return AllowedDirectory{directory: resolved}, nil
}

func RepositoriesAround(dir workdir.Directory) error {
	allowed, err := read()
	if err != nil {
		return err
	}

	return allowed.checkRepositoriesAround(dir.Path())
}

func (l list) checkRepositoriesAround(dir string) error {
	for {
		if l.carriesDirectory(dir) {
			return nil
		}

		root, inside, err := repositoryRootAbove(dir)
		if err != nil {
			return err
		}

		if !inside {
			return nil
		}

		if err := l.checkOrigins(root); err != nil {
			return err
		}

		parent := filepath.Dir(root)
		if parent == root {
			return nil
		}

		dir = parent
	}
}

func (l list) checkOrigins(root string) error {
	origins, err := originsOf(root)
	if err != nil {
		return err
	}

	if len(origins) == 0 {
		return denied(fmt.Sprintf("the repository %q has no remote origin and", root), root)
	}

	for _, origin := range origins {
		address, ok := addressOfRemote(origin)
		if !ok {
			return denied(fmt.Sprintf("the remote origin of the repository %q is no complete address of https or ssh, for example because it uses a short name of your ssh configuration. Forge cannot judge it. The directory", root), root)
		}

		if !l.carriesAddress(address) {
			return denied("the repository "+address, address)
		}
	}

	return nil
}

func (l list) carriesAddress(address string) bool {
	for _, entry := range l.addresses {
		if address == entry || strings.HasPrefix(address, entry+"/") {
			return true
		}
	}

	return false
}

func (l list) carriesDirectory(dir string) bool {
	for _, entry := range l.directories {
		if dir == entry || strings.HasPrefix(dir, strings.TrimSuffix(entry, "/")+"/") {
			return true
		}
	}

	return false
}

func read() (list, error) {
	config, err := userconfigadapter.Read()
	if err != nil {
		return list{}, fmt.Errorf("reading the allow list: %w", err)
	}

	allowed := list{addresses: []string{allowedByDefault}}

	for _, entry := range config.Allow {
		address := withLowerCaseHost(strings.TrimSuffix(entry, "/"))

		switch {
		case filepath.IsAbs(entry):
			allowed.directories = append(allowed.directories, resolvedOrClean(entry))
		case isAddress(address):
			allowed.addresses = append(allowed.addresses, address)
		default:
			return list{}, fmt.Errorf("reading the allow list in %s: %q is neither an address such as github.com/NAME/REPOSITORY nor an absolute directory", location(), WithoutLogin(entry))
		}
	}

	return allowed, nil
}

func resolvedOrClean(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}

	return filepath.Clean(dir)
}

func denied(subject, entry string) error {
	if !utf8.ValidString(entry) {
		return fmt.Errorf("%s is not on your allow list, and no line in %s can allow it, because its name is no valid UTF-8. Rename the directory, or allow the directory above it", subject, location())
	}

	if !needsNoQuotesInYAML.MatchString(entry) {
		entry = strconv.Quote(entry)
	}

	return fmt.Errorf("%s is not on your allow list. When you trust it, add this line to the list `allow` in %s:\nallow:\n  - %s",
		subject, location(), entry)
}

func location() string {
	if file, ok := userconfigadapter.Path(); ok {
		return file
	}

	return "forge/config.yaml below XDG_CONFIG_HOME, because this user has no home directory"
}
