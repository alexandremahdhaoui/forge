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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func buildWithReads(t *testing.T, reads ...any) (*forge.Artifact, string, error) {
	t.Helper()

	cell := filepath.Join(t.TempDir(), "cell")
	require.NoError(t, os.Mkdir(cell, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cell, "..", "shared.yaml"), []byte("a: 1\n"), 0o644))
	writeKindFixture(t, cell, customKindYaml())

	answer := answerWith("zz_generated_gui.rs")
	answer["reads"] = reads
	withStubGenerator(t, &stubGeneratorCaller{answer: answer})

	artifact, err := generate(t.Context(), mcptypes.BuildInput{Name: "fixture-gui", Src: cell, Engine: "forge://forge-dev"})

	return artifact, cell, err
}

func TestAFileThatAGeneratorReadIsRecordedWithItsContent(t *testing.T) {
	artifact, cell, err := buildWithReads(t, "../shared.yaml", "forge-dev.yaml")
	require.NoError(t, err)

	shared := filepath.Join(filepath.Dir(cell), "shared.yaml")
	want, err := forge.DependencyOf(shared)
	require.NoError(t, err)
	assert.Contains(t, artifact.Dependencies, want)

	times := map[string]int{}
	for _, dependency := range artifact.Dependencies {
		times[dependency.Path]++
	}

	assert.Equal(t, 1, times[filepath.Join(cell, "forge-dev.yaml")])
}

func TestAWrongPathUnderReadsRefusesTheWholeAnswer(t *testing.T) {
	for path, reason := range map[string]string{
		"../absent.yaml": "answered a file under reads that forge-dev cannot find",
		"..":             "answered .. under reads, and this is no file",
		"/etc/hostname":  `answered the path "/etc/hostname" under reads, write it relative to the engine directory`,
		"":               `answered the path "" under reads`,
	} {
		_, cell, err := buildWithReads(t, path)
		require.ErrorContains(t, err, reason)
		assert.NoFileExists(t, filepath.Join(cell, "zz_generated_gui.rs"))
	}
}
