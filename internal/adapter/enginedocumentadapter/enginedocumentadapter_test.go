//go:build unit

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
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/process"
)

const (
	toolOfEngine    = "TOOL_OF_THE_ENGINE_IN_THIS_TEST"
	processOfEngine = "FILE_FOR_THE_PROCESS_OF_THE_ENGINE_IN_THIS_TEST"
	document        = "openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      type: object\n"
)

func TestMain(m *testing.M) {
	switch tool := os.Getenv(toolOfEngine); {
	case tool != "" && os.Args[1] == "engine":
		serve(tool)
	case tool != "" && os.Args[1] == "forge":
		_, _ = Read(context.Background(), "forge://go-build", "v0.58.1")

		time.Sleep(time.Minute)
	default:
		os.Exit(m.Run())
	}
}

const (
	neverStarts       = "never starts"
	neverAnswers      = "never answers"
	neverStopsWriting = "never stops writing"
	tooLarge          = "too large"
)

func serve(behavior string) {
	tool, answer := behavior, document
	_ = os.WriteFile(os.Getenv(processOfEngine), []byte(strconv.Itoa(os.Getpid())), 0o600)

	switch behavior {
	case neverStarts:
		time.Sleep(time.Hour)
	case neverStopsWriting:
		for text := `"` + strings.Repeat("x", 64<<10); ; time.Sleep(time.Millisecond) {
			_, _ = os.Stdout.WriteString(text)
			text = strings.Trim(text, `"`)
		}
	case neverAnswers:
		tool = mcptypes.OpenAPITool
	case tooLarge:
		tool, answer = mcptypes.OpenAPITool, document+"# "+strings.Repeat("x", 2<<20)
	}

	server := mcp.NewServer(&mcp.Implementation{Name: "engine", Version: "v1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: tool}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, mcptypes.OpenAPIOutput, error) {
		if behavior == neverAnswers {
			time.Sleep(time.Hour)
		}

		return nil, mcptypes.OpenAPIOutput{Document: answer}, nil
	})

	_ = server.Run(context.Background(), &mcp.StdioTransport{})
}

func waitAtMost(t *testing.T, start, answer time.Duration) {
	t.Helper()

	startBefore, answerBefore := longestStart, longestAnswer
	longestStart, longestAnswer = start, answer
	t.Cleanup(func() { longestStart, longestAnswer = startBefore, answerBefore })
}

func keepAfterABuildWithGoBuild(ctx context.Context) {
	asked.Clear()
	Keep(ctx, "go", []string{"run", "github.com/alexandremahdhaoui/forge/cmd/go-build@v0.58.1"})
}

func requireNoEngineAlive(t *testing.T) {
	t.Helper()

	written, err := os.ReadFile(os.Getenv(processOfEngine))
	require.NoError(t, err)
	engine, err := strconv.Atoi(string(written))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(engine, syscall.SIGKILL) })

	require.Eventually(t, func() bool { return !process.Runs(engine) }, 5*time.Second, 10*time.Millisecond, "the engine is still alive")
}

func copyOfGoBuild(cache string) string {
	return filepath.Join(cache, "forge", "documents", "github.com", "alexandremahdhaoui", "forge", "cmd", "go-build@v0.58.1.yaml")
}

func TestAnEngineThatHangsOrWritesTooMuchIsRefusedWithinTheLimitAndLeavesNoCopy(t *testing.T) {
	for behavior, limit := range map[string]struct {
		start, answer time.Duration
		refusal       string
	}{
		neverStarts:       {time.Second, time.Minute, "starting the engine: no answer within 1s"},
		neverAnswers:      {time.Minute, time.Second, "calling the tool openapi: no answer within 1s"},
		neverStopsWriting: {3 * time.Second, time.Minute, "starting the engine: the engine wrote more than 1048576 bytes"},
		tooLarge:          {time.Minute, time.Minute, "the engine wrote more than 1048576 bytes"},
	} {
		t.Run(behavior, func(t *testing.T) {
			_, cache := releasedEngineWithTool(t, behavior)
			waitAtMost(t, limit.start, limit.answer)

			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()

			_, err := Read(ctx, "forge://go-build", "v0.58.1")
			require.ErrorContains(t, err, limit.refusal)
			require.NotErrorIs(t, err, ErrNoDocument)
			require.NoFileExists(t, copyOfGoBuild(cache))
			requireNoEngineAlive(t)
		})
	}
}

func TestACtrlCDuringACheckEndsForgeAndTheHangingEngine(t *testing.T) {
	releasedEngineWithTool(t, neverStarts)

	forge := exec.Command(os.Args[0], "forge")
	require.NoError(t, forge.Start())
	t.Cleanup(func() { _ = forge.Process.Kill() })

	require.Eventually(t, func() bool {
		written, _ := os.ReadFile(os.Getenv(processOfEngine))
		return len(written) > 0
	}, 20*time.Second, 10*time.Millisecond)

	require.NoError(t, forge.Process.Signal(os.Interrupt))
	require.ErrorContains(t, forge.Wait(), "signal: interrupt")
	requireNoEngineAlive(t)
}

func TestABuildWaitsOnlyShortlyForADocumentAndKeepsNoLargeOne(t *testing.T) {
	for _, behavior := range []string{neverAnswers, tooLarge} {
		t.Run(behavior, func(t *testing.T) {
			_, cache := releasedEngineWithTool(t, behavior)
			waitAtMost(t, time.Minute, time.Second)

			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()

			keepAfterABuildWithGoBuild(ctx)
			require.NoError(t, ctx.Err())
			require.NoFileExists(t, copyOfGoBuild(cache))
			requireNoEngineAlive(t)
		})
	}
}

func TestADamagedCopyIsReplacedByTheDocumentOfTheEngine(t *testing.T) {
	starts, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	file := copyOfGoBuild(cache)

	_, err := Read(t.Context(), "forge://go-build", "v0.58.1")
	require.NoError(t, err)

	whole, err := os.ReadFile(file)
	require.NoError(t, err)

	for name, damage := range map[string]string{
		"empty": "", "a space": " ", "a new line": "\n", "one half": string(whole[:len(whole)/2]), "a cut end": string(whole[:len(whole)-3]),
		"another document": strings.Replace(string(whole), "object", "string", 1), "the copy of an older forge": document,
	} {
		for way, repair := range map[string]func(){
			"a check": func() { _, _ = Read(t.Context(), "forge://go-build", "v0.58.1") },
			"a build": func() { keepAfterABuildWithGoBuild(t.Context()) },
		} {
			t.Run(name+" is repaired by "+way, func(t *testing.T) {
				require.NoError(t, os.WriteFile(file, []byte(damage), 0o600))
				repair()

				before := starts()
				got, err := Read(t.Context(), "forge://go-build", "v0.58.1")
				require.NoError(t, err)
				require.Equal(t, document, got)
				require.Equal(t, before, starts())
			})
		}
	}
}

func TestACopyThatIsNoFileNeverBlocksAnEditor(t *testing.T) {
	_, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	file := copyOfGoBuild(cache)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, syscall.Mkfifo(file, 0o600))

	answered := make(chan string, 1)
	go func() {
		got, _ := Read(t.Context(), "forge://go-build", "v0.58.1")
		answered <- got
	}()

	select {
	case got := <-answered:
		require.Equal(t, document, got)
	case <-time.After(20 * time.Second):
		t.Fatal("the named pipe blocks the read")
	}
}

func TestAReaderOfAnOldCopyNeverSeesHalfOfTheNewOne(t *testing.T) {
	_, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	file := copyOfGoBuild(cache)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte("old"), 0o600))

	reader, err := os.Open(file)
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()

	_, err = Read(t.Context(), "forge://go-build", "v0.58.1")
	require.NoError(t, err)

	seen, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, "old", string(seen))

	entries, err := os.ReadDir(filepath.Dir(file))
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

func TestAFailedStartIsNeverRememberedAsAnEngineWithoutTheTool(t *testing.T) {
	_, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	program, err := exec.LookPath("go")
	require.NoError(t, err)
	working, err := os.ReadFile(program)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\nexit 1\n"), 0o755))

	_, err = Read(t.Context(), "forge://go-build", "v0.58.1")
	require.Error(t, err)
	require.NoFileExists(t, copyOfGoBuild(cache))

	require.NoError(t, os.WriteFile(program, working, 0o755))

	got, err := Read(t.Context(), "forge://go-build", "v0.58.1")
	require.NoError(t, err)
	require.Equal(t, document, got)
}

func TestABuildThroughAReleasedForgeFactoryKeepsTheDocumentUnderTheAddressOfTheEngine(t *testing.T) {
	const factory = "example.com/x/cmd/forge-factory@v0.9.0"

	for engine, kept := range map[string]bool{"example.com/a/cmd/engine@v1.0.0": true, "example.com/a/cmd/engine": false} {
		t.Run(engine, func(t *testing.T) {
			_, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
			Keep(t.Context(), "go", []string{"run", factory, "run", "--quiet", engine, "--", "--mcp"})

			documents := filepath.Join(cache, "forge", "documents")
			require.NoFileExists(t, filepath.Join(documents, factory+".yaml"))

			_, err := os.Stat(filepath.Join(documents, engine+".yaml"))
			require.Equal(t, kept, err == nil)
		})
	}
}

func releasedEngineWithTool(t *testing.T, tool string) (starts func() int, cache string) {
	t.Helper()

	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = run ] || exit 1\npwd >> %q\n%q engine\nexit $?\n", started, os.Args[0])

	require.NoError(t, os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("GOWORK", "off")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")
	t.Setenv(toolOfEngine, tool)
	t.Setenv(processOfEngine, filepath.Join(dir, "process"))

	return func() int {
		lines, _ := os.ReadFile(started)
		return strings.Count(string(lines), "\n")
	}, filepath.Join(dir, "cache")
}

func registerEngineIn(t *testing.T, dir string) {
	t.Helper()

	repository, err := workdir.Resolve(dir)
	require.NoError(t, err)

	registry, err := engineresolver.Load(&forge.Spec{Engines: []forge.EngineConfig{{Alias: "own", Engine: dir}}}, repository)
	require.NoError(t, err)
	engineresolver.Use(registry)
	t.Cleanup(func() { engineresolver.Use(engineresolver.Registry{}) })
}

func TestAReleasedEngineStartsOnceAndItsDocumentComesFromTheDiskAfterwards(t *testing.T) {
	starts, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)

	for range 2 {
		got, err := Read(context.Background(), "forge://go-build", "v0.58.1")
		require.NoError(t, err)
		require.Equal(t, document, got)
	}

	require.Equal(t, 1, starts())
	require.FileExists(t, filepath.Join(cache, "forge", "documents", "github.com", "alexandremahdhaoui", "forge", "cmd", "go-build@v0.58.1.yaml"))
}

func TestABuildKeepsTheDocumentOfAReleasedEngineThatItStartedAnyway(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	keepAfterABuildWithGoBuild(t.Context())

	got, err := Read(t.Context(), "forge://go-build", "v0.58.1")
	require.NoError(t, err)
	require.Equal(t, document, got)
	require.Equal(t, 1, starts())
}

func TestABuildWithManyEntriesAsksAHangingEngineOnlyOnce(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, neverAnswers)
	waitAtMost(t, time.Minute, time.Second)
	keepAfterABuildWithGoBuild(t.Context())

	var entries sync.WaitGroup
	for range 4 {
		entries.Go(func() {
			Keep(t.Context(), "go", []string{"run", "github.com/alexandremahdhaoui/forge/cmd/go-build@v0.58.1"})
		})
	}

	entries.Wait()
	require.Equal(t, 1, starts())
}

func TestAReleasedEngineWithoutTheToolIsAskedOnlyOnce(t *testing.T) {
	starts, cache := releasedEngineWithTool(t, "build")

	for range 2 {
		_, err := Read(t.Context(), "forge://go-build", "v0.58.1")
		require.ErrorIs(t, err, ErrNoDocument)
		require.ErrorContains(t, err, "forge://go-build")
	}

	kept, err := os.ReadFile(copyOfGoBuild(cache))
	require.NoError(t, err)
	require.Contains(t, string(kept), "this version of the engine has no tool openapi")

	require.Equal(t, 1, starts())
}

func TestAnEngineThatDoesNotStartIsRefusedWithItsOwnWords(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	program, err := exec.LookPath("go")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\necho no version v0.0.9 >&2\nexit 1\n"), 0o755))

	_, err = Read(t.Context(), "forge://go-build@v0.0.9", "v0.58.1")
	require.ErrorContains(t, err, "no version v0.0.9")
	require.NotErrorIs(t, err, ErrNoDocument)
	require.Zero(t, starts())
}

func TestTheAllowListDecidesBeforeTheCopyOnTheDisk(t *testing.T) {
	starts, cache := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	config := t.TempDir()
	require.NoError(t, allowlisttest.WriteConfig(config, "example.com/allowed"))
	t.Setenv("XDG_CONFIG_HOME", config)

	copied := filepath.Join(cache, "forge", "documents", "example.com", "denied", "cmd", "x@v1.0.0.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(copied), 0o755))
	require.NoError(t, os.WriteFile(copied, []byte(document), 0o600))

	_, err := Read(context.Background(), "forge://example.com/denied/cmd/x@v1.0.0", "v0.58.1")
	require.ErrorContains(t, err, "example.com/denied/cmd/x")
	require.Zero(t, starts())
}

func TestTheDocumentOfAnEngineInADirectoryIsReadWithoutAStart(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	dir := t.TempDir()
	registerEngineIn(t, dir)

	config := t.TempDir()
	require.NoError(t, allowlisttest.WriteConfig(config, dir))
	t.Setenv("XDG_CONFIG_HOME", config)

	_, err := Read(context.Background(), "forge://own", "v0.58.1")
	require.ErrorIs(t, err, ErrNoDocument)
	require.ErrorContains(t, err, "holds no forge-dev.yaml")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge-dev.yaml"), []byte("openapi:\n  specPath: ./own.yaml\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "own.yaml"), []byte(document), 0o600))

	got, err := Read(context.Background(), "forge://own", "v0.58.1")
	require.NoError(t, err)
	require.Equal(t, document, got)
	require.Zero(t, starts())

	require.NoError(t, allowlisttest.WriteConfig(config, "example.com"))

	_, err = Read(context.Background(), "forge://own", "v0.58.1")
	require.ErrorContains(t, err, dir)
	require.NotErrorIs(t, err, ErrNoDocument)
}
