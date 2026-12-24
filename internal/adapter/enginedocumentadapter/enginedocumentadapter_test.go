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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const (
	toolOfEngine = "TOOL_OF_THE_ENGINE_IN_THIS_TEST"
	document     = "openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      type: object\n"
)

func TestMain(m *testing.M) {
	if tool := os.Getenv(toolOfEngine); tool != "" && len(os.Args) > 1 && os.Args[1] == "engine" {
		serve(tool)
		return
	}

	os.Exit(m.Run())
}

func serve(tool string) {
	server := mcp.NewServer(&mcp.Implementation{Name: "engine", Version: "v1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: tool}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, mcptypes.OpenAPIOutput, error) {
		return nil, mcptypes.OpenAPIOutput{Document: document}, nil
	})

	_ = server.Run(context.Background(), &mcp.StdioTransport{})
}

func releasedEngineWithTool(t *testing.T, tool string) (starts func() int, cache string) {
	t.Helper()

	dir := t.TempDir()
	started := filepath.Join(dir, "started")
	script := fmt.Sprintf("#!/bin/sh\n[ \"$1\" = run ] || exit 1\npwd >> %q\nexec %q engine\n", started, os.Args[0])

	require.NoError(t, os.WriteFile(filepath.Join(dir, "go"), []byte(script), 0o755))
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(dir, "cache"))
	t.Setenv("GOWORK", "off")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")
	t.Setenv(toolOfEngine, tool)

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
		got, err := Read(context.Background(), "forge://go-build", "v1.2.3")
		require.NoError(t, err)
		require.Equal(t, document, got)
	}

	require.Equal(t, 1, starts())
	require.FileExists(t, filepath.Join(cache, "forge", "documents", "github.com", "alexandremahdhaoui", "forge", "cmd", "go-build@v1.2.3.yaml"))
}

func TestABuildKeepsTheDocumentOfAReleasedEngineThatItStartedAnyway(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	args := []string{"run", "github.com/alexandremahdhaoui/forge/cmd/go-build@v1.2.3"}

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil).
		Connect(t.Context(), &mcp.CommandTransport{Command: exec.Command("go", args...)}, nil)
	require.NoError(t, err)

	Keep(t.Context(), session, args)
	require.NoError(t, session.Close())

	got, err := Read(t.Context(), "forge://go-build", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, document, got)
	require.Equal(t, 1, starts())
}

func TestAReleasedEngineWithoutTheToolIsAskedOnlyOnce(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, "build")

	for range 2 {
		_, err := Read(t.Context(), "forge://go-build", "v1.2.3")
		require.ErrorIs(t, err, ErrNoDocument)
		require.ErrorContains(t, err, "forge://go-build")
	}

	require.Equal(t, 1, starts())
}

func TestAnEngineThatDoesNotStartIsRefusedWithItsOwnWords(t *testing.T) {
	starts, _ := releasedEngineWithTool(t, mcptypes.OpenAPITool)
	program, err := exec.LookPath("go")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\necho no package go-bui >&2\nexit 1\n"), 0o755))

	_, err = Read(t.Context(), "forge://go-bui", "v1.2.3")
	require.ErrorContains(t, err, "no package go-bui")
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

	_, err := Read(context.Background(), "forge://example.com/denied/cmd/x@v1.0.0", "v1.2.3")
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

	_, err := Read(context.Background(), "forge://own", "v1.2.3")
	require.ErrorIs(t, err, ErrNoDocument)
	require.ErrorContains(t, err, "holds no forge-dev.yaml")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge-dev.yaml"), []byte("openapi:\n  specPath: ./own.yaml\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "own.yaml"), []byte(document), 0o600))

	got, err := Read(context.Background(), "forge://own", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, document, got)
	require.Zero(t, starts())

	require.NoError(t, allowlisttest.WriteConfig(config, "example.com"))

	_, err = Read(context.Background(), "forge://own", "v1.2.3")
	require.ErrorContains(t, err, dir)
	require.NotErrorIs(t, err, ErrNoDocument)
}
