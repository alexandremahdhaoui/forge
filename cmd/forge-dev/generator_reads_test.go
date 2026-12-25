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
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func repositoryWithCell(t *testing.T, configuration string) (repository, cell string) {
	t.Helper()

	repository = t.TempDir()
	cell = filepath.Join(repository, "cell")

	require.NoError(t, os.MkdirAll(cell, 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(repository, "shared"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "shared", "one.yaml"), []byte("a: 1\n"), 0o644))
	writeKindFixture(t, cell, configuration)

	return repository, cell
}

func generateReading(t *testing.T, cell string, reads ...any) (*forge.Artifact, error) {
	t.Helper()

	withStubGenerator(t, &stubGeneratorCaller{answer: map[string]any{
		"files": []any{map[string]any{"path": "zz_generated_gui.rs", "content": "// x\n"}},
		"reads": reads,
	}})

	return generate(context.Background(), mcptypes.BuildInput{Name: "gui", Src: cell, Engine: "forge://forge-dev"})
}

func digestOf(artifact *forge.Artifact, path string) string {
	for _, dependency := range artifact.Dependencies {
		if dependency.Path == path {
			return dependency.Digest
		}
	}

	return ""
}

func TestAFileOutsideOfTheCellThatTheGeneratorReadIsRecorded(t *testing.T) {
	repository, cell := repositoryWithCell(t, customKindYaml())
	file := filepath.Join(repository, "shared", "one.yaml")

	artifact, err := generateReading(t, cell, "../shared/one.yaml")
	require.NoError(t, err)

	want, err := forge.DigestFile(file)
	require.NoError(t, err)
	require.Equal(t, want, digestOf(artifact, file))
}

func TestForgeSkipsACellOnlyWhenItsGeneratorSaidWhatItRead(t *testing.T) {
	_, cell := repositoryWithCell(t, customKindYaml())

	silent, err := generateReading(t, cell)
	require.NoError(t, err)
	require.Empty(t, silent.Dependencies)

	readsNothing, err := generateReading(t, cell, []any{}...)
	require.NoError(t, err)
	require.NotEmpty(t, readsNothing.Dependencies)
}

func TestADirectoryIsRecordedAfterTheGeneratorWroteIntoIt(t *testing.T) {
	_, cell := repositoryWithCell(t, customKindYaml())

	artifact, err := generateReading(t, cell, ".")
	require.NoError(t, err)

	now, err := forge.DigestFileOrNamesInDirectory(cell)
	require.NoError(t, err)
	require.Equal(t, now, digestOf(artifact, cell))
}

func TestADirectoryThatTheGeneratorReadIsRecordedByTheNamesInside(t *testing.T) {
	repository, cell := repositoryWithCell(t, customKindYaml())
	directory := filepath.Join(repository, "shared")

	digest := func() string {
		artifact, err := generateReading(t, cell, "../shared")
		require.NoError(t, err)

		return digestOf(artifact, directory)
	}

	first := digest()
	require.True(t, strings.HasPrefix(first, forge.DigestPrefix))

	require.NoError(t, os.WriteFile(filepath.Join(directory, "one.yaml"), []byte("a: 2\n"), 0o644))
	require.Equal(t, first, digest(), "the text of a file is no name")

	require.NoError(t, os.WriteFile(filepath.Join(directory, "two.yaml"), nil, 0o644))
	require.NotEqual(t, first, digest())
}

func TestAPathThatTheGeneratorReadAndThatDoesNotExistIsRefusedBeforeAnyFileIsWritten(t *testing.T) {
	_, cell := repositoryWithCell(t, customKindYaml())

	_, err := generateReading(t, cell, "../shared/one.yaml", "../shared/missing.yaml")

	require.ErrorContains(t, err, "forge://example.com/org/gui-gen/engines/gui-gen")
	require.ErrorContains(t, err, "../shared/missing.yaml")
	require.ErrorContains(t, err, "does not exist")
	require.NoFileExists(t, filepath.Join(cell, "zz_generated_gui.rs"))
}

func TestAnEmptyOrAbsolutePathInTheListOfReadFilesIsRefused(t *testing.T) {
	repository, cell := repositoryWithCell(t, customKindYaml())

	for _, path := range []string{"", filepath.Join(repository, "shared", "one.yaml")} {
		_, err := generateReading(t, cell, path)
		require.ErrorContains(t, err, "below reads, write it relative to the engine directory")
	}
}

func TestAFileThatOnlyTheConfigGeneratorReadIsRecorded(t *testing.T) {
	configuration := strings.Replace(customKindYaml(), "generator: forge://example.com/org/gui-gen/engines/gui-gen",
		"generator: forge://example.com/org/gui-gen/engines/gui-gen\nconfigGenerator: forge://example.com/org/config-gen/cmd/config-gen", 1)
	repository, cell := repositoryWithCell(t, configuration)

	caller := &readingConfigCaller{}
	previous := newGeneratorCaller
	newGeneratorCaller = func() generatorCaller { return caller }
	t.Cleanup(func() { newGeneratorCaller = previous })

	artifact, err := generate(context.Background(), mcptypes.BuildInput{Name: "gui", Src: cell, Engine: "forge://forge-dev"})

	require.NoError(t, err)
	require.NotEmpty(t, digestOf(artifact, filepath.Join(repository, "shared", "one.yaml")))
}

type readingConfigCaller struct{}

func (readingConfigCaller) ResolveEngine(address string) (string, []string, error) {
	return address, nil, nil
}

func (readingConfigCaller) CallMCP(command string, _ []string, _ string, _ any) (any, error) {
	if strings.Contains(command, "config-gen") {
		return map[string]any{
			"files": []any{map[string]any{"path": "zz_generated_config.rs", "content": "// x\n"}},
			"reads": []any{"../shared/one.yaml"},
		}, nil
	}

	return map[string]any{
		"files": []any{map[string]any{"path": "zz_generated_gui.rs", "content": "// x\n"}},
		"reads": []any{},
	}, nil
}
