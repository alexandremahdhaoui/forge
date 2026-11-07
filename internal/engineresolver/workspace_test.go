//go:build unit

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

package engineresolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/stretchr/testify/require"
)

const forgeModulePath = "github.com/alexandremahdhaoui/forge"

func chdirIntoWorkspaceWith(t *testing.T, modules ...string) string {
	t.Helper()

	root := t.TempDir()
	goWork := "go 1.26\n\nuse (\n"
	for i, module := range modules {
		dir := filepath.Join(root, "m"+string(rune('a'+i)))
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"),
			[]byte("module "+module+"\n\ngo 1.26\n"), 0o600))
		goWork += "\t./" + filepath.Base(dir) + "\n"
	}
	goWork += ")\n"
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.work"), []byte(goWork), 0o600))

	cwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(filepath.Join(root, "ma")))
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	t.Setenv("GOWORK", "")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	return root
}

func TestABuiltinInAWorkspaceCarryingForgeRunsUnversionedFromTheCallersDirectory(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller", forgeModulePath)

	inv, err := ResolveForgeURI("forge://go-build", "v1.2.3")
	require.NoError(t, err)

	require.Equal(t, Invocation{Command: "go", Args: []string{"run", forgeModulePath + "/cmd/go-build"}}, inv)
}

func TestABuiltinOutsideAWorkspaceCarryingForgeKeepsThePinnedVersion(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	inv, err := ResolveForgeURI("forge://go-build", "v1.2.3")
	require.NoError(t, err)

	require.Equal(t, "go", inv.Command)
	require.Equal(t, []string{"run", forgeModulePath + "/cmd/go-build@v1.2.3"}, inv.Args)
}

func TestABuiltinWithADescribeVersionOutsideAWorkspaceRunsAsABinaryBuiltFromTheStampedDir(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	forgeDir := t.TempDir()
	forgeDir, err := filepath.EvalSymlinks(forgeDir)
	require.NoError(t, err)
	for _, command := range []string{"forge", "go-build"} {
		require.NoError(t, os.MkdirAll(filepath.Join(forgeDir, "cmd", command), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(forgeDir, "cmd", command, "main.go"),
			[]byte("package main\n\nfunc main() {}\n"), 0o600))
	}
	require.NoError(t, os.WriteFile(filepath.Join(forgeDir, "go.mod"),
		[]byte("module "+forgeModulePath+"\n\ngo 1.26\n"), 0o600))

	previous := forgepath.SourceDir
	forgepath.SourceDir = forgeDir
	t.Cleanup(func() { forgepath.SourceDir = previous })

	inv, err := resolveBuiltin("forge://go-build", "go-build", "v0.50.10-16-gda6c582")
	require.NoError(t, err)

	require.Equal(t, Invocation{Command: filepath.Join(forgeDir, "build", "local-engines", "go-build")}, inv)
	require.FileExists(t, inv.Command)
}

func TestParseEngineURIAndResolveForgeURIAgreeOnABuiltin(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller", forgeModulePath)

	engineType, parsed, err := ParseEngineURI("forge://testenv", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, EngineTypeMCP, engineType)

	inv, err := ResolveForgeURI("forge://testenv", "v1.2.3")
	require.NoError(t, err)
	require.Equal(t, inv, parsed)
}

func TestAnUnversionedMemberOutsideTheWorkspaceGoesToForgeFactoryWithNoVersion(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	inv, err := ResolveForgeURI("forge://example.com/other/cmd/tool", "v1.2.3")
	require.NoError(t, err)

	require.NotEqual(t, "go", inv.Command)
	require.Equal(t, "", inv.Dir)
	require.Equal(t, []string{"run", "--quiet", "example.com/other/cmd/tool", "--", "--mcp"}, inv.Args[len(inv.Args)-5:])
}

func TestANestedGoWorkModuleListedAfterItsParentOwnsItsPackagesAndRunsAtItsOwnDeclaredVersion(t *testing.T) {
	const (
		engine    = "example.com/engines/sub/cmd/gen"
		parentPin = "v0.9.0"
		nestedPin = "v0.1.1-0.20261107201018-5c2ba1e12ef8"
	)

	root := chdirIntoWorkspaceWith(t, "example.com/caller", "example.com/engines", "example.com/engines/sub")
	writeFile(t, filepath.Join(root, "forge-factory.yaml"), "name: x\n")
	writeFile(t, filepath.Join(root, FactoryEnginesPath),
		"modules:\n  - module: example.com/engines\n    version: "+parentPin+"\n"+
			"  - module: example.com/engines/sub\n    version: "+nestedPin+"\n")

	inv, err := ResolveForgeURI("forge://"+engine, "v1.2.3")
	require.NoError(t, err)

	require.Equal(t, Invocation{Command: "go", Args: []string{"run", engine + "@" + nestedPin}}, inv)
}

func TestAWorkspaceMemberEngineResolvesThroughRunLocalThenTheUriVersionThenTheDeclaredVersionThenARefusal(t *testing.T) {
	const (
		engine   = "example.com/engines/cmd/gen"
		declared = "v0.1.1-0.20261107201018-5c2ba1e12ef8"
	)

	declaresEngines := "modules:\n  - module: example.com/engines\n    version: " + declared + "\n" +
		"  - module: example.com/other\n    version: v0.3.0\n"
	declaresOnlyOther := "modules:\n  - module: example.com/other\n    version: v0.3.0\n"
	declaresAWiderModuleFirst := "modules:\n  - module: example.com\n    version: v0.9.0\n" +
		"  - module: example.com/engines\n    version: " + declared + "\n"

	tests := []struct {
		name         string
		uri          string
		runLocal     bool
		workDir      string
		engines      string
		noFactory    bool
		want         Invocation
		wantTailArgs []string
		wantErr      []string
		wantNoErr    []string
	}{
		{
			name:    "an entry whose module equals the go.work module wins over an earlier entry that also carries the package",
			uri:     "forge://" + engine,
			workDir: "ma",
			engines: declaresAWiderModuleFirst,
			want:    Invocation{Command: "go", Args: []string{"run", engine + "@" + declared}},
		},
		{
			name:      "a member with no forge-factory.yaml above it is refused saying no factory was found",
			uri:       "forge://" + engine,
			workDir:   "ma",
			noFactory: true,
			wantErr:   []string{engine, "go.work module example.com/engines,", "no forge-factory.yaml was found", "declares a version for module example.com/engines,", "FORGE_RUN_LOCAL_ENABLED=true"},
			wantNoErr: []string{"version: <Go pseudo version of a pushed commit>", "on the member of module"},
		},
		{
			name:     "run local mode runs the checkout even when the uri and the factory both carry a version",
			uri:      "forge://" + engine + "@v9.9.9",
			runLocal: true,
			workDir:  "ma",
			engines:  declaresEngines,
			want:     Invocation{Command: "go", Args: []string{"run", engine}},
		},
		{
			name:    "a run inside the module's own repository runs the checkout even when the uri and the factory both carry a version",
			uri:     "forge://" + engine + "@v9.9.9",
			workDir: "mb",
			engines: declaresEngines,
			want:    Invocation{Command: "go", Args: []string{"run", engine}},
		},
		{
			name:    "a uri version runs the package at that version ahead of the declared one",
			uri:     "forge://" + engine + "@v9.9.9",
			workDir: "ma",
			engines: declaresEngines,
			want:    Invocation{Command: "go", Args: []string{"run", engine + "@v9.9.9"}},
		},
		{
			name:    "a uri with no version runs the package at the version the factory declares for its module",
			uri:     "forge://" + engine,
			workDir: "ma",
			engines: declaresEngines,
			want:    Invocation{Command: "go", Args: []string{"run", engine + "@" + declared}},
		},
		{
			name:    "a member whose module declares no version is refused naming the package the module the factory line and the run local switch",
			uri:     "forge://" + engine,
			workDir: "ma",
			engines: declaresOnlyOther,
			wantErr: []string{engine, "go.work module example.com/engines,", "version: <Go pseudo version of a pushed commit>", "on the member of module example.com/engines in forge-factory.yaml", "FORGE_RUN_LOCAL_ENABLED=true"},
		},
		{
			name:         "a module go.work does not carry keeps the forge-factory run path with its version even when the factory declares one",
			uri:          "forge://example.com/other/cmd/tool@v1.0.0",
			workDir:      "ma",
			engines:      declaresEngines,
			wantTailArgs: []string{"run", "--quiet", "example.com/other/cmd/tool@v1.0.0", "--", "--mcp"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := chdirIntoWorkspaceWith(t, "example.com/caller", "example.com/engines")
			if !tt.noFactory {
				writeFile(t, filepath.Join(root, "forge-factory.yaml"), "name: x\n")
				writeFile(t, filepath.Join(root, FactoryEnginesPath), tt.engines)
			}
			require.NoError(t, os.Chdir(filepath.Join(root, tt.workDir)))

			if tt.runLocal {
				t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")
			}

			inv, err := ResolveForgeURI(tt.uri, "v1.2.3")

			if tt.wantErr != nil {
				require.Error(t, err)
				for _, fragment := range tt.wantErr {
					require.Contains(t, err.Error(), fragment)
				}
				for _, fragment := range tt.wantNoErr {
					require.NotContains(t, err.Error(), fragment)
				}

				return
			}

			require.NoError(t, err)

			if tt.wantTailArgs != nil {
				require.NotEqual(t, "go", inv.Command)
				require.Equal(t, tt.wantTailArgs, inv.Args[len(inv.Args)-len(tt.wantTailArgs):])

				return
			}

			require.Equal(t, tt.want, inv)
		})
	}
}
