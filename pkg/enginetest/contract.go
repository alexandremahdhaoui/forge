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

package enginetest

import (
	"encoding/json"
	"os/exec"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestEveryEngine(t *testing.T, repoRoot string) {
	t.Helper()

	for _, engine := range Engines(t, repoRoot) {
		t.Run(engine.Name, func(t *testing.T) {
			t.Run("it prints its version", func(t *testing.T) { TestTheVersion(t, engine.Name, engine.BinaryPath) })
			t.Run("it offers the tools of its kind", func(t *testing.T) { testTheTools(t, engine) })
			t.Run("it returns its document", func(t *testing.T) { testTheDocument(t, engine) })
			t.Run("it refuses an unknown key", func(t *testing.T) { testAnUnknownKey(t, engine) })
			t.Run("it answers what it declares", func(t *testing.T) { testTheDeclaration(t, engine) })
			t.Run("it reads its spec through the types of its schema", func(t *testing.T) { testTheReadsOfTheSpec(t, engine) })

			if engine.Kind != "builder" {
				return
			}

			t.Run("it refuses a platform that it does not declare", func(t *testing.T) { testThePlatforms(t, engine) })
			t.Run("it never writes a lockfile", func(t *testing.T) { buildWithoutWritingALockfile(t, engine, map[string]any{}) })
		})
	}
}

func TestTheVersion(t *testing.T, name, binaryPath string) {
	t.Helper()

	for _, flag := range []string{"version", "--version", "-v"} {
		output, err := exec.CommandContext(t.Context(), binaryPath, flag).Output()
		require.NoError(t, err, "running %s %s", name, flag)

		for _, field := range []string{name + " version", "commit:", "built:", "go:", "platform:"} {
			require.Contains(t, string(output), field, "the answer of %s %s", name, flag)
		}
	}
}

func testTheTools(t *testing.T, engine Engine) {
	t.Helper()

	session, _ := start(t, engine, t.TempDir())
	defer func() { _ = session.Close() }()

	offered, err := session.ListTools(t.Context(), nil)
	require.NoError(t, err)

	var names []string
	for _, tool := range offered.Tools {
		names = append(names, tool.Name)
	}

	require.Subset(t, names, append([]string{"config-validate", mcptypes.OpenAPITool}, toolsOfKind[engine.Kind]...))
}

func testTheDocument(t *testing.T, engine Engine) {
	t.Helper()

	got := ask(t, engine, t.TempDir(), mcptypes.OpenAPITool, map[string]any{})

	var returned struct {
		Document string `json:"document"`
	}

	require.NoError(t, json.Unmarshal([]byte(got.structured), &returned))
	require.Equal(t, engine.Document, returned.Document)
}

func testAnUnknownKey(t *testing.T, engine Engine) {
	t.Helper()

	got := validate(t, engine, map[string]any{"plantedKey": "x"})

	require.False(t, got.Valid)
	require.Contains(t, got.text, `the key \"plantedKey\" is unknown`)
}

func testTheDeclaration(t *testing.T, engine Engine) {
	t.Helper()

	got := validate(t, engine, map[string]any{})
	require.Equal(t, engine.Kind, got.Kind)

	if engine.Kind != "builder" {
		return
	}

	declared := engine.Platforms
	if len(declared) == 0 {
		declared = []string{"host"}
	}

	require.Equal(t, declared, got.Capabilities.Platforms)
	require.Equal(t, engine.Frozen, got.Capabilities.Frozen)
}

type validation struct {
	Valid        bool   `json:"valid"`
	Kind         string `json:"kind"`
	Capabilities struct {
		Platforms []string `json:"platforms"`
		Frozen    bool     `json:"frozen"`
	} `json:"capabilities"`
	text string
}

func validate(t *testing.T, engine Engine, spec map[string]any) validation {
	t.Helper()

	got := validation{text: ask(t, engine, t.TempDir(), "config-validate", map[string]any{"spec": spec}).structured}
	require.NoError(t, json.Unmarshal([]byte(got.text), &got))

	return got
}

func testThePlatforms(t *testing.T, engine Engine) {
	t.Helper()

	malformed := buildFor(t, engine, "plan9")
	require.True(t, malformed.isError)
	require.Contains(t, malformed.text, "plan9")

	foreign := buildFor(t, engine, "plan9/mips")

	if slices.Contains(engine.Platforms, "any") {
		require.NotContains(t, foreign.text, "it declares platforms")
		return
	}

	require.True(t, foreign.isError)
	require.Contains(t, foreign.text, "plan9/mips")
	require.Contains(t, foreign.text, "cannot build")
}

func buildFor(t *testing.T, engine Engine, platform string) answer {
	t.Helper()

	return ask(t, engine, t.TempDir(), "build", map[string]any{
		"name":      "probe",
		"engine":    "forge://" + engine.Name,
		"src":       ".",
		"platforms": []string{platform},
		"spec":      map[string]any{},
	})
}
