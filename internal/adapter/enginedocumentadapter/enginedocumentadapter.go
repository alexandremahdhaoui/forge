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

package enginedocumentadapter

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/yaml"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
	"github.com/alexandremahdhaoui/forge/pkg/process"
)

var (
	ErrNoDocument = errors.New("the engine has no OpenAPI document")
	errNoTool     = fmt.Errorf("%w, because this version has no tool %s", ErrNoDocument, mcptypes.OpenAPITool)
	errTooLarge   = fmt.Errorf("the engine wrote more than %d bytes", largestOutput)

	longestStart  = 5 * time.Minute
	longestAnswer = 10 * time.Second

	asked sync.Map
)

const (
	largestOutput    = 1 << 20
	longestLastWords = 4 << 10
	copyOfNoTool     = "# this version of the engine has no tool " + mcptypes.OpenAPITool + "\n"
)

func Read(ctx context.Context, address, forgeVersion string) (string, error) {
	engine, err := engineresolver.Locate(address, forgeVersion)
	if err != nil {
		return "", err
	}

	return read(ctx, address, engine)
}

func ReadBelowAnEngine(ctx context.Context, address, forgeVersion string) (string, error) {
	noProgram := func(string, string) (string, bool) { return "", false }
	noSameBuild := func(string) (string, string, bool) { return "", "", false }

	engine, err := engineresolver.LocateForTool(address, engineresolver.Tool{Version: forgeVersion, Installed: noProgram, SameBuild: noSameBuild})
	if err != nil {
		return "", err
	}

	return read(ctx, address, engine)
}

func read(ctx context.Context, address string, engine engineresolver.Engine) (string, error) {
	document, err := documentOf(ctx, engine)
	if err != nil {
		return "", fmt.Errorf("reading the document of the engine %s: %w", address, err)
	}

	return document, nil
}

func documentOf(ctx context.Context, engine engineresolver.Engine) (string, error) {
	if engine.Directory != "" {
		return documentInDirectory(engine.Directory)
	}

	file, cached := cacheFileOf(engine.Release)
	if cached {
		switch document, undamaged := readCopy(file); {
		case undamaged && document == copyOfNoTool:
			return "", errNoTool
		case undamaged:
			return document, nil
		}
	}

	document, err := askEngine(ctx, engine)
	if cached {
		keep(engine.Release, file, document, err)
	}

	return document, err
}

func keep(release, file, document string, err error) {
	switch {
	case errors.Is(err, errNoTool):
		document = copyOfNoTool
	case err != nil:
		return
	}

	if err := writeWhole(file, checksumOf(document)+"\n"+document); err != nil {
		log.Printf("forge keeps no copy of the document of %s: %v", release, err)
	}
}

func readCopy(file string) (document string, undamaged bool) {
	if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
		return "", false
	}

	content, err := os.ReadFile(file)
	checksum, document, _ := strings.Cut(string(content), "\n")

	return document, err == nil && checksum == checksumOf(document)
}

func checksumOf(document string) string {
	return fmt.Sprintf("# sha256 %x", sha256.Sum256([]byte(document)))
}

func documentInDirectory(dir string) (string, error) {
	allowed, err := allowlist.Directory(dir)
	if err != nil {
		return "", err
	}

	content, err := os.ReadFile(filepath.Join(allowed.Path(), "forge-dev.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("%w, because %s holds no forge-dev.yaml", ErrNoDocument, dir)
	}

	if err != nil {
		return "", err
	}

	var cell struct {
		OpenAPI struct {
			SpecPath string `json:"specPath"`
		} `json:"openapi"`
	}

	if err := yaml.Unmarshal(content, &cell); err != nil {
		return "", fmt.Errorf("reading forge-dev.yaml in %s: %w", dir, err)
	}

	if cell.OpenAPI.SpecPath == "" {
		return "", fmt.Errorf("%w, because forge-dev.yaml in %s names no openapi.specPath", ErrNoDocument, dir)
	}

	document, err := os.ReadFile(filepath.Join(allowed.Path(), cell.OpenAPI.SpecPath))

	return string(document), err
}

func askEngine(caller context.Context, engine engineresolver.Engine) (string, error) {
	untilASignal, listenNoMore := process.UntilASignal(caller)
	defer func() {
		stoppedByASignal := untilASignal.Err() != nil && caller.Err() == nil

		listenNoMore()

		if stoppedByASignal {
			_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
		}
	}()

	dir, leave, err := directoryToStartIn(engine)
	if err != nil {
		return "", err
	}
	defer leave()

	command, args, err := engine.Command()
	if err != nil {
		return "", err
	}

	ctx, end := context.WithCancelCause(untilASignal)

	cmd := process.CommandThatEndsWith(ctx, command, append(slices.Clone(args), "--mcp")...)
	cmd.Dir = dir

	var said lastWords
	cmd.Stderr = &said

	stop := func(reason error) {
		end(reason)
		_ = cmd.Wait()
	}

	answers, errOfAnswers := cmd.StdoutPipe()
	questions, errOfQuestions := cmd.StdinPipe()

	if err := errors.Join(errOfAnswers, errOfQuestions, cmd.Start()); err != nil {
		stop(err)
		return "", fmt.Errorf("starting the engine: %w", err)
	}

	tooSlow := time.AfterFunc(longestStart, func() { end(noAnswerWithin(longestStart)) })
	defer tooSlow.Stop()

	client := mcp.NewClient(&mcp.Implementation{Name: "forge", Version: "v1"}, nil)

	session, err := client.Connect(ctx, mcputil.EngineStreams(&limitedOutput{answers, largestOutput, end}, questions), nil)
	if err != nil {
		stop(err)
		return "", fmt.Errorf("starting the engine: %w: %s", context.Cause(ctx), strings.TrimSpace(string(said)))
	}

	tooSlow.Stop()

	document, err := documentFrom(ctx, session)
	stop(err)

	return document, err
}

func noAnswerWithin(limit time.Duration) error {
	return fmt.Errorf("no answer within %s", limit)
}

type limitedOutput struct {
	io.ReadCloser
	left int
	end  context.CancelCauseFunc
}

func (o *limitedOutput) Read(part []byte) (int, error) {
	n, err := o.ReadCloser.Read(part)
	if o.left -= n; o.left < 0 {
		err = errTooLarge
		o.end(err)
	}

	return n, err
}

type lastWords []byte

func (w *lastWords) Write(part []byte) (int, error) {
	*w = append(*w, part...)
	*w = (*w)[max(0, len(*w)-longestLastWords):]

	return len(part), nil
}

func Keep(ctx context.Context, command string, args []string) {
	end := slices.Index(args, "--")
	throughFactory := end >= 0

	if !throughFactory {
		end = len(args)
	}

	if end == 0 {
		return
	}

	engine := engineresolver.Engine{Engine: forgepath.EngineStartedBy(args[end-1], command, args...), ThroughFactory: throughFactory}

	file, cached := cacheFileOf(engine.Release)
	if !cached {
		return
	}

	if _, before := asked.LoadOrStore(file, true); before {
		return
	}

	if _, err := documentOf(ctx, engine); err != nil && !errors.Is(err, errNoTool) {
		log.Printf("forge reads no document of %s: %v", engine.Release, err)
	}
}

func documentFrom(ctx context.Context, session *mcp.ClientSession) (document string, err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, longestAnswer, noAnswerWithin(longestAnswer))
	defer cancel()

	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("asking for the tools: %w", cmp.Or(context.Cause(ctx), err))
	}

	if !slices.ContainsFunc(tools.Tools, func(tool *mcp.Tool) bool { return tool.Name == mcptypes.OpenAPITool }) {
		return "", errNoTool
	}

	answer, err := session.CallTool(ctx, &mcp.CallToolParams{Name: mcptypes.OpenAPITool, Arguments: map[string]any{}})
	if err != nil {
		return "", fmt.Errorf("calling the tool %s: %w", mcptypes.OpenAPITool, cmp.Or(context.Cause(ctx), err))
	}

	return documentIn(answer)
}

func directoryToStartIn(engine engineresolver.Engine) (string, func(), error) {
	if engine.ThroughFactory {
		current, err := allowlist.Directory(".")

		return current.Path(), func() {}, err
	}

	empty, err := os.MkdirTemp("", "forge-document-")
	if err != nil {
		return "", nil, fmt.Errorf("creating an empty directory for the engine: %w", err)
	}

	return empty, func() { _ = os.RemoveAll(empty) }, nil
}

func documentIn(answer *mcp.CallToolResult) (string, error) {
	content, err := json.Marshal(answer.StructuredContent)
	if err != nil {
		return "", fmt.Errorf("reading the answer of the tool %s: %w", mcptypes.OpenAPITool, err)
	}

	var output mcptypes.OpenAPIOutput
	if err := json.Unmarshal(content, &output); err != nil {
		return "", fmt.Errorf("reading the answer of the tool %s: %w", mcptypes.OpenAPITool, err)
	}

	if answer.IsError || output.Document == "" {
		return "", fmt.Errorf("the tool %s returned no document", mcptypes.OpenAPITool)
	}

	if len(output.Document) > largestOutput {
		return "", errTooLarge
	}

	return output.Document, nil
}

func cacheFileOf(release string) (string, bool) {
	dir, err := os.UserCacheDir()
	if err != nil || release == "" {
		return "", false
	}

	return filepath.Join(dir, "forge", "documents", filepath.FromSlash(release)+".yaml"), true
}

func writeWhole(file, text string) error {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}

	part, err := os.CreateTemp(filepath.Dir(file), ".part-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(part.Name()) }()

	_, err = part.WriteString(text)
	if err := errors.Join(err, part.Close()); err != nil {
		return err
	}

	return os.Rename(part.Name(), file)
}
