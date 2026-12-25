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

package golangcilint

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func programInPath(t *testing.T, script string) string {
	t.Helper()

	directory := t.TempDir()
	path := filepath.Join(directory, "golangci-lint")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755))
	t.Setenv("PATH", directory)

	return path
}

func TestTheGuideOfGoLintNamesTheVersionThatRuns(t *testing.T) {
	guide, err := os.ReadFile("../../cmd/go-lint/docs/usage.md")
	require.NoError(t, err)
	assert.Contains(t, string(guide), "go-lint runs golangci-lint "+Version+".")
}

func TestCommandRunsOneVersion(t *testing.T) {
	withoutTheLetter := strings.TrimPrefix(Version, "v")

	for _, test := range []struct {
		name, inPath, variable string
		want                   []string
	}{
		{"without a program in PATH the version of forge is downloaded", "", "", []string{"go", "run", module + "@" + Version, "fmt"}},
		{"without a program in PATH the version of the variable is downloaded", "", "v2.7.0", []string{"go", "run", module + "@v2.7.0", "fmt"}},
		{"a program with the version of forge runs", withoutTheLetter, "", []string{"golangci-lint", "fmt"}},
		{"a program with the letter v before its version runs", Version, "", []string{"golangci-lint", "fmt"}},
		{"a program with the version of the variable runs", "2.7.0", "v2.7.0", []string{"golangci-lint", "fmt"}},
		{"the variable wins over a program with another version", withoutTheLetter, "v2.7.0", []string{"go", "run", module + "@v2.7.0", "fmt"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(versionVariable, test.variable)
			t.Setenv("PATH", t.TempDir())

			if test.inPath != "" {
				programInPath(t, "echo 'golangci-lint has version "+test.inPath+" built with go1.26.5 from (unknown)'")
			}

			repositoryNeedsGo(t, "go1.26.7")

			command, err := Command("fmt")
			require.NoError(t, err)

			command.Args[0] = filepath.Base(command.Args[0])
			assert.Equal(t, test.want, command.Args)
		})
	}
}

func repositoryNeedsGo(t *testing.T, version string) {
	t.Helper()

	script := "#!/bin/sh\n[ \"$*\" = 'env GOVERSION' ] && echo " + version + "\n"
	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("PATH"), "go"), []byte(script), 0o755))
}

func TestAProgramThatAnOlderGoBuiltGetsReplacedByADownloadThatTheGoOfTheRepositoryBuilds(t *testing.T) {
	t.Setenv(versionVariable, "")
	programInPath(t, "echo 'golangci-lint has version "+Version+" built with go1.26.5 from abc'")
	repositoryNeedsGo(t, "go1.27.5")

	command, err := Command("run")
	require.NoError(t, err)
	assert.Equal(t, []string{"go", "run", module + "@" + Version, "run"}, command.Args)
	assert.Contains(t, command.Env, "GOTOOLCHAIN=go1.27.5+auto")
}

func TestAnotherVersionInPathIsRefusedWithBothNumbers(t *testing.T) {
	t.Setenv(versionVariable, "")
	path := programInPath(t, "echo 'golangci-lint has version 2.6.0 built with go1.25.3 from abc'")

	_, err := Command("run")
	assert.EqualError(t, err, `golangci-lint v2.6.0 stands at `+path+` and forge runs `+Version+`, `+
		`install `+Version+` with "go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@`+Version+`", or set GOLANGCI_LINT_VERSION=v2.6.0 to keep your version`)
}

func TestAProgramThatNamesNoVersionIsRefused(t *testing.T) {
	t.Setenv(versionVariable, "")
	programInPath(t, "echo hello")

	_, err := Command("run")
	assert.ErrorContains(t, err, "names no version")
}

func TestTheSettingsAreFoundInTheDirectoryAndAboveIt(t *testing.T) {
	repository := t.TempDir()
	below := filepath.Join(repository, "cmd", "app")
	require.NoError(t, os.MkdirAll(below, 0o755))
	t.Chdir(below)

	found, err := HasSettings()
	require.NoError(t, err)
	assert.False(t, found)

	for _, directory := range []string{below, repository} {
		settings := filepath.Join(directory, ".golangci.yml")
		require.NoError(t, os.WriteFile(settings, []byte("version: \"2\"\n"), 0o644))

		found, err = HasSettings()
		require.NoError(t, err)
		assert.True(t, found, directory)
		require.NoError(t, os.Remove(settings))
	}
}
