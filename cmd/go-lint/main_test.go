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

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func programInPath(t *testing.T, name, script string) string {
	t.Helper()

	directory := t.TempDir()
	path := filepath.Join(directory, name)
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	t.Setenv("PATH", directory)

	return path
}

func TestGolangciLintVersion(t *testing.T) {
	const module = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"

	for _, test := range []struct {
		name, inPath, variable string
		want                   []string
	}{
		{"without a program in PATH the version of go-lint is downloaded", "", "", []string{"go", "run", module + "@v2.13.1"}},
		{"without a program in PATH the version of the variable is downloaded", "", "v2.7.0", []string{"go", "run", module + "@v2.7.0"}},
		{"a program with the version of go-lint runs", "2.13.1", "", []string{"golangci-lint"}},
		{"a program with the letter v before its version runs", "v2.13.1", "", []string{"golangci-lint"}},
		{"a program with the version of the variable runs", "2.7.0", "v2.7.0", []string{"golangci-lint"}},
		{"the variable wins over a program with another version", "2.13.1", "v2.7.0", []string{"go", "run", module + "@v2.7.0"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(versionVariable, test.variable)
			t.Setenv("PATH", t.TempDir())

			if test.inPath != "" {
				programInPath(t, "golangci-lint", "echo 'golangci-lint has version "+test.inPath+" built with go1.26.5 from (unknown)'")
			}

			got, err := linter()
			require.NoError(t, err)

			got[0] = filepath.Base(got[0])
			assert.Equal(t, test.want, got)
		})
	}
}

func TestAnotherVersionInPathIsRefusedWithBothNumbers(t *testing.T) {
	t.Setenv(versionVariable, "")
	path := programInPath(t, "golangci-lint", "echo 'golangci-lint has version 2.6.0 built with go1.25.3 from abc'")

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "failed", report.Status)
	assert.Equal(t, `failed to execute linter: golangci-lint v2.6.0 stands at `+path+` and go-lint runs v2.13.1, `+
		`install v2.13.1 with "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.1", or set GOLANGCI_LINT_VERSION=v2.6.0 to keep your version`, report.ErrorMessage)
}

func TestAProgramThatNamesNoVersionIsRefused(t *testing.T) {
	t.Setenv(versionVariable, "")
	programInPath(t, "golangci-lint", "echo hello")

	_, err := linter()
	assert.ErrorContains(t, err, "names no version")
}

func TestGolangciLintCommandArgs(t *testing.T) {
	for script, want := range map[string]struct {
		status string
		total  int
	}{
		`case "$1" in --version) echo 'has version 2.13.1' ;; run) [ "$2" = --fix ] ;; esac`:           {"passed", 0},
		`case "$1" in --version) echo 'has version 2.13.1' ;; run) [ "$2" = --fix ] && exit 1 ;; esac`: {"failed", 1},
	} {
		t.Setenv(versionVariable, "")
		programInPath(t, "golangci-lint", script)

		report, err := Run(t.Context(), mcptypes.RunInput{ID: "a", Stage: "lint"}, nil)
		require.NoError(t, err)
		assert.Equal(t, want.status, report.Status)
		assert.Equal(t, want.total, report.TestStats.Total)
		assert.Equal(t, "a", report.ID)
	}
}
