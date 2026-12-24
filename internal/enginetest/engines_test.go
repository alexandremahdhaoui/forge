//go:build integration

// Copyright 2024 Alexandre Mahdhaoui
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

package enginetest_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/enginetest"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

// getRepoRoot returns the repository root directory.
func getRepoRoot(t *testing.T) string {
	t.Helper()

	// Try to find the repo root by looking for go.mod
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	dir := cwd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("Could not find repository root (no go.mod found)")
		}
		dir = parent
	}
}

func TestAllEnginesHaveVersionSupport(t *testing.T) {
	repoRoot := getRepoRoot(t)
	engines := enginetest.AllEngines(repoRoot)

	for _, engine := range engines {
		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestBinaryExists(t, engine)
			enginetest.TestVersionCommand(t, engine)
		})
	}
}

func TestAllMCPEnginesHaveMCPSupport(t *testing.T) {
	repoRoot := getRepoRoot(t)
	engines := enginetest.AllEngines(repoRoot)

	for _, engine := range engines {
		if !engine.SupportsMCP {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestMCPMode(t, engine)
		})
	}
}

func TestEnginesList(t *testing.T) {
	repoRoot := getRepoRoot(t)
	engines := enginetest.AllEngines(repoRoot)

	expectedEngines := map[string]bool{
		"forge":                  true,
		"go-build":               true,
		"container-build":        true,
		"generic-builder":        true,
		"testenv":                true,
		"testenv-kind":           true,
		"testenv-lcr":            true,
		"testenv-helm-install":   true,
		"go-test":                true,
		"go-lint-licenses":       true,
		"go-lint-tags":           true,
		"generic-test-runner":    true,
		"go-format":              true,
		"go-lint":                true,
		"go-gen-mocks":           true,
		"go-gen-openapi":         true,
		"forge-dev":              true,
		"container-build-simple": true,
		"go-gen-bpf":             true,
		"go-gen-protobuf":        true,
		"rust-license-header":    true,
		"license-header":         true,
		"license-lint":           true,
	}

	for _, engine := range engines {
		if !expectedEngines[engine.Name] {
			t.Errorf("Unexpected engine in list: %s", engine.Name)
		}
		delete(expectedEngines, engine.Name)
	}

	if len(expectedEngines) > 0 {
		for name := range expectedEngines {
			t.Errorf("Missing engine from list: %s", name)
		}
	}
}

func TestMCPEnginesConfiguration(t *testing.T) {
	repoRoot := getRepoRoot(t)
	engines := enginetest.AllEngines(repoRoot)

	// Verify which engines should support MCP
	expectedMCPEngines := map[string]bool{
		"forge":                  true,
		"go-build":               true,
		"container-build":        true,
		"generic-builder":        true,
		"testenv":                true,
		"testenv-kind":           true,
		"testenv-lcr":            true,
		"testenv-helm-install":   true,
		"go-test":                true,
		"go-lint-licenses":       true,
		"go-lint-tags":           true,
		"generic-test-runner":    true,
		"go-format":              true,
		"go-lint":                true,
		"go-gen-mocks":           true,
		"go-gen-openapi":         true,
		"forge-dev":              true,
		"container-build-simple": true,
		"go-gen-bpf":             true,
		"go-gen-protobuf":        true,
		"rust-license-header":    true,
		"license-header":         true,
		"license-lint":           true,
	}

	for _, engine := range engines {
		expected := expectedMCPEngines[engine.Name]
		if engine.SupportsMCP != expected {
			t.Errorf("Engine %s: expected SupportsMCP=%v, got %v",
				engine.Name, expected, engine.SupportsMCP)
		}
	}
}

// TestAllBuildEnginesImplementBuildBatch verifies that all build engines
// implement both "build" and "buildBatch" MCP tools. This test ensures that
// the issue where go-gen-openapi was missing buildBatch never happens again.
func TestAllBuildEnginesImplementBuildBatch(t *testing.T) {
	repoRoot := getRepoRoot(t)
	engines := enginetest.AllEngines(repoRoot)

	// Build engines are those that should implement build and buildBatch tools
	buildEngines := map[string]bool{
		"go-build":        true,
		"container-build": true,
		"go-gen-openapi":  true,
		"go-gen-mocks":    true,
		"generic-builder": true,
	}

	for _, engine := range engines {
		if !buildEngines[engine.Name] {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestAnEngineOffersTools(t, engine, "build", "buildBatch")
		})
	}
}

func TestEveryTestRunnerOffersTheToolRun(t *testing.T) {
	repoRoot := getRepoRoot(t)
	runners := 0

	for _, engine := range enginetest.AllEngines(repoRoot) {
		declaration, err := os.ReadFile(filepath.Join(repoRoot, "cmd", engine.Name, "forge-dev.yaml"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatalf("reading the declaration of %s: %v", engine.Name, err)
		}

		if !strings.Contains(string(declaration), "\nkind: test-runner\n") {
			continue
		}

		runners++

		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestAnEngineOffersTools(t, engine, "run")
		})
	}

	if runners == 0 {
		t.Fatal("no engine declares the kind test-runner")
	}
}

// TestEveryBuildEngineHoldsThePlatformContract holds every builder to the
// platform contract over real MCP. A malformed platform is refused by every
// engine, naming it. A platform no toolchain targets is refused by name by
// an engine that declares the host, and admitted by declaration by an
// engine that declares any - its own tooling then decides, which is what
// "any" means. A builder that ignored the platform it was handed would
// answer a host binary under a foreign name, which is the defect this
// exists to keep out.
func TestEveryBuildEngineHoldsThePlatformContract(t *testing.T) {
	repoRoot := getRepoRoot(t)

	// What each builder declares in its forge-dev.yaml.
	declaresAny := map[string]bool{
		"go-build": true, "generic-builder": true, "container-build-simple": true,
	}
	buildEngines := map[string]bool{
		"container-build": true, "forge-dev": true, "go-format": true, "go-gen-bpf": true,
		"go-gen-mocks": true, "go-gen-openapi": true, "go-gen-protobuf": true,
		"rust-license-header": true, "license-header": true,
	}
	for name := range declaresAny {
		buildEngines[name] = true
	}

	for _, engine := range enginetest.AllEngines(repoRoot) {
		if !buildEngines[engine.Name] {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestPlatformRefusal(t, engine, declaresAny[engine.Name])
		})
	}
}

// lockfileSpecs is what each builder needs in its spec to attempt a build
// of a plain Go module. An engine absent here builds with an empty spec
// and may fail; the invariant holds either way.
var lockfileSpecs = map[string]map[string]any{
	"generic-builder": {"command": "go", "args": []string{"build", "-o", "{{ .Dest }}/probe", "."}},
}

func runLocalEnv(repoRoot string) []string {
	return []string{"FORGE_RUN_LOCAL_ENABLED=true", "FORGE_RUN_LOCAL_BASEDIR=" + repoRoot}
}

// TestEveryBuildEngineNeverWritesALockfile is the invariant every builder
// holds whether or not it reads a frozen input: a build never writes a
// lockfile. Regenerating one is `forge-factory lock`, never a build.
func TestEveryBuildEngineNeverWritesALockfile(t *testing.T) {
	repoRoot := getRepoRoot(t)

	buildEngines := map[string]bool{
		"go-build": true, "generic-builder": true, "container-build-simple": true,
		"container-build": true, "forge-dev": true, "go-format": true, "go-gen-bpf": true,
		"go-gen-mocks": true, "go-gen-openapi": true, "go-gen-protobuf": true,
		"rust-license-header": true, "license-header": true,
	}

	for _, engine := range enginetest.AllEngines(repoRoot) {
		if !buildEngines[engine.Name] {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			spec := lockfileSpecs[engine.Name]
			if spec == nil {
				spec = map[string]any{}
			}

			mustBuild := map[string]bool{"go-build": true, "generic-builder": true}[engine.Name]

			enginetest.TestABuildNeverWritesALockfile(t, engine, spec, runLocalEnv(repoRoot), mustBuild)
		})
	}
}

// TestAStaleLockfileFailsAFrozenBuild holds the engines that declare the
// frozen capability to it: a go.sum missing one line fails the build
// naming go.sum, and the lock is not repaired on the way to failing.
func TestAStaleLockfileFailsAFrozenBuild(t *testing.T) {
	repoRoot := getRepoRoot(t)

	declaresFrozen := map[string]bool{"go-build": true, "generic-builder": true}

	for _, engine := range enginetest.AllEngines(repoRoot) {
		if !declaresFrozen[engine.Name] {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			spec := lockfileSpecs[engine.Name]
			if spec == nil {
				spec = map[string]any{}
			}

			enginetest.TestAStaleLockfileFailsTheBuild(t, engine, spec, runLocalEnv(repoRoot))
		})
	}
}

func TestEveryEngineReturnsItsDocumentAndRefusesAKeyThatTheDocumentDoesNotKnow(t *testing.T) {
	repoRoot := getRepoRoot(t)

	for _, engine := range enginetest.AllEngines(repoRoot) {
		if engine.Name == "forge" {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			ctx := t.Context()
			session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil).
				Connect(ctx, &mcp.CommandTransport{Command: exec.CommandContext(ctx, engine.BinaryPath, "--mcp")}, nil)
			require.NoError(t, err)

			defer func() { _ = session.Close() }()

			want, err := os.ReadFile(filepath.Join(repoRoot, "cmd", engine.Name, "spec.openapi.yaml"))
			require.NoError(t, err)

			answer, err := session.CallTool(ctx, &mcp.CallToolParams{Name: mcptypes.OpenAPITool, Arguments: map[string]any{}})
			require.NoError(t, err)
			require.Equal(t, map[string]any{"document": string(want)}, answer.StructuredContent)

			answer, err = session.CallTool(ctx, &mcp.CallToolParams{
				Name: "config-validate", Arguments: map[string]any{"spec": map[string]any{"plantedKey": "x"}},
			})
			require.NoError(t, err)
			require.Contains(t, fmt.Sprint(answer.StructuredContent), `the key "plantedKey" is unknown`)
		})
	}
}

// TestBuildersAnswerTheirFrozenDeclaration holds config-validate's answer
// to what forge-dev.yaml declares, for one engine that reads frozen and one
// that does not.
func TestBuildersAnswerTheirFrozenDeclaration(t *testing.T) {
	repoRoot := getRepoRoot(t)

	want := map[string]bool{"go-build": true, "generic-builder": true, "go-format": false, "go-gen-mocks": false}

	for _, engine := range enginetest.AllEngines(repoRoot) {
		wantFrozen, listed := want[engine.Name]
		if !listed {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			enginetest.TestAnEngineAnswersItsDeclaration(t, engine, wantFrozen)
		})
	}
}
