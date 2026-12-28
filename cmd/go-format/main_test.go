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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/golangcilint"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func programsThatWriteTheirCalls(t *testing.T) (calls func() string) {
	t.Helper()

	programs := t.TempDir()
	written := filepath.Join(programs, "calls")

	for _, name := range []string{"go", "golangci-lint"} {
		script := "#!/bin/sh\n[ \"$1\" = --version ] && echo 'has version " + golangcilint.Version + "' && exit\necho \"" + name + " $*\" >> " + written + "\n"
		require.NoError(t, os.WriteFile(filepath.Join(programs, name), []byte(script), 0o755))
	}

	t.Setenv("PATH", programs)
	t.Setenv("GOFUMPT_VERSION", "")
	t.Setenv("GOLANGCI_LINT_VERSION", "")
	t.Chdir(t.TempDir())

	return func() string {
		answer, err := os.ReadFile(written)
		require.NoError(t, err)
		return string(answer)
	}
}

func TestTheFirstNamedDirectoryIsFormatted(t *testing.T) {
	for _, test := range []struct {
		name  string
		input mcptypes.BuildInput
		spec  Spec
		want  string
	}{
		{"the path of the spec", mcptypes.BuildInput{Path: "input", Src: "src"}, Spec{Path: "spec"}, "spec"},
		{"the path of the step", mcptypes.BuildInput{Path: "input", Src: "src"}, Spec{}, "input"},
		{"the source of the step", mcptypes.BuildInput{Src: "src"}, Spec{}, "src"},
		{"no directory", mcptypes.BuildInput{}, Spec{}, "."},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := programsThatWriteTheirCalls(t)

			artifacts, err := Build(t.Context(), test.input, &test.spec)
			require.NoError(t, err)
			require.Len(t, artifacts, 1)
			assert.Equal(t, test.want, artifacts[0].Location)
			assert.Equal(t, "go run mvdan.cc/gofumpt@v0.12.0 -w "+test.want+"\n", calls())
		})
	}
}

func TestTheFormattersOfTheLintStageRunAfterGofumpt(t *testing.T) {
	calls := programsThatWriteTheirCalls(t)
	require.NoError(t, os.WriteFile(".golangci.yml", []byte("version: \"2\"\n"), 0o644))

	_, err := Build(t.Context(), mcptypes.BuildInput{Src: "."}, &Spec{})
	require.NoError(t, err)
	assert.Equal(t, "go run mvdan.cc/gofumpt@v0.12.0 -w .\ngolangci-lint fmt .\n", calls())
}
