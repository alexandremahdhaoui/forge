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

package engineregistry_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

func repository(files map[string]string) func(string) ([]byte, error) {
	directory := fstest.MapFS{}
	for name, text := range files {
		directory[name] = &fstest.MapFile{Data: []byte(text)}
	}

	return func(name string) ([]byte, error) { return fs.ReadFile(directory, name) }
}

const forgeYAML = `factory:
  module: example.com/tools
build:
  - name: gen-probe
    src: ./cmd/probe
    engine: forge://forge-dev
  - name: probe
    src: ./cmd/probe
    engine: forge://go-build
  - name: program
    src: ./cmd/program
    engine: forge://go-build
  - name: plain
    src: ./cmd/plain
    engine: forge://go-build
  - name: server
    src: ./src
    engine: forge://forge-dev
  - name: python
    src: ./engines/python
    engine: forge://generic-builder
  - name: everything
    src: .
    engine: forge://go-format
  - name: outside
    src: ../other/cmd/x
    engine: forge://go-build
`

func TestARepositoryDeclaresItsEnginesWithForgeYAMLAndForgeDevYAML(t *testing.T) {
	engines, err := engineregistry.DeclaredEngines(repository(map[string]string{
		"forge.yaml":                    forgeYAML,
		"forge-dev.yaml":                "kind: builder\n",
		"cmd/probe/forge-dev.yaml":      "kind: testenv-subengine\n",
		"cmd/program/forge-dev.yaml":    "kind: cli\n",
		"src/forge-dev.yaml":            "kind: mcp-server\ngenerator: forge://example.com/gen/cmd/gen\n",
		"engines/python/forge-dev.yaml": "kind: mcp-server\nlanguage: python\n",
	}))
	require.NoError(t, err)

	require.Equal(t, []registrytypes.Engine{{
		Name: "probe", Address: "example.com/tools/cmd/probe", Kind: "testenv-subengine", Directory: "cmd/probe",
	}}, engines)
}

func TestTheEnginesOfAWorkspaceCarryTheDirectoryOfTheirMember(t *testing.T) {
	files := map[string]string{
		"tools/forge.yaml":               forgeYAML,
		"tools/cmd/probe/forge-dev.yaml": "kind: builder\n",
	}

	engines, err := engineregistry.EnginesOfMembers([]string{"spec", "tools"}, repository(files))
	require.NoError(t, err)
	require.Equal(t, []registrytypes.Engine{{
		Name: "probe", Address: "example.com/tools/cmd/probe", Kind: "builder", Directory: "tools/cmd/probe",
	}}, engines)

	files["tools/forge.yaml"] = "build: ["
	_, err = engineregistry.EnginesOfMembers([]string{"spec", "tools"}, repository(files))
	require.ErrorContains(t, err, "listing the engines of tools")
}

func TestARepositoryWithoutModuleOrForgeYAMLDeclaresNoEngine(t *testing.T) {
	for _, files := range []map[string]string{
		{},
		{"forge.yaml": "build:\n  - src: ./cmd/probe\n", "cmd/probe/forge-dev.yaml": "kind: builder\n"},
	} {
		engines, err := engineregistry.DeclaredEngines(repository(files))
		require.NoError(t, err)
		require.Empty(t, engines)
	}
}

func TestABuildEntryWithAFileInsteadOfADirectoryIsNoEngine(t *testing.T) {
	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, "forge.yaml"), []byte("factory:\n  module: example.com/tools\nbuild:\n  - src: ./Containerfile\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "Containerfile"), nil, 0o600))

	engines, err := engineregistry.DeclaredEngines(func(name string) ([]byte, error) { return os.ReadFile(filepath.Join(directory, name)) })
	require.NoError(t, err)
	require.Empty(t, engines)
}

func TestABrokenForgeDevYAMLIsRefusedWithItsPath(t *testing.T) {
	_, err := engineregistry.DeclaredEngines(repository(map[string]string{
		"forge.yaml":               forgeYAML,
		"cmd/probe/forge-dev.yaml": "kind: [\n",
	}))
	require.ErrorContains(t, err, "parsing cmd/probe/forge-dev.yaml")
}
