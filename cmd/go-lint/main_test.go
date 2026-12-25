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
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/golangcilint"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const projectWithAFormatStep = `name: test-project
artifactStorePath: artifact-store.yaml
build:
  - name: format-code
    src: .
    engine: forge://go-format
`

const projectWithoutAFormatStep = `name: test-project
artifactStorePath: artifact-store.yaml
`

func projectWhereTheLinterSays(t *testing.T, forgeYAML, answer string, exitCode string) {
	t.Helper()

	t.Setenv("GOLANGCI_LINT_VERSION", "")
	t.Chdir(t.TempDir())
	require.NoError(t, os.WriteFile("forge.yaml", []byte(forgeYAML), 0o644))

	programs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(programs, "answer"), []byte(answer), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(programs, "golangci-lint"), []byte(`#!/bin/sh
case "$*" in
--version) echo "golangci-lint has version `+golangcilint.Version+`" ;;
"run --fix=false") while IFS= read -r line; do echo "$line"; done < `+programs+`/answer; exit `+exitCode+` ;;
*) echo "wrong arguments $*"; exit 9 ;;
esac
`), 0o755))
	t.Setenv("PATH", programs)
}

func TestAStageWithoutMistakesPasses(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithAFormatStep, "0 issues.\n", "0")

	report, err := Run(t.Context(), mcptypes.RunInput{ID: "a", Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "passed", report.Status)
	assert.Equal(t, "a", report.ID)
	assert.Empty(t, report.ErrorMessage)
}

func TestAWrongFormatIsReportedWithFileLineAndTheCommandThatRepairsIt(t *testing.T) {
	const answer = "a.go:3:1: File is not properly formatted (goimports)\nimport \"strings\"\n^\nb/b.go:12:7: var b is unused (unused)\nvar b = 2\n2 issues:\n* goimports: 1\n* unused: 1\n"
	const mistakes = "linting failed with exit code 1\na.go:3:1: File is not properly formatted (goimports)\nb/b.go:12:7: var b is unused (unused)\n"

	for name, test := range map[string]struct{ forgeYAML, repair string }{
		"with a format step":    {projectWithAFormatStep, `"forge build format-code" repairs the format`},
		"without a format step": {projectWithoutAFormatStep, `add a step with the engine forge://go-format to build in forge.yaml, then "forge build" repairs the format`},
	} {
		t.Run(name, func(t *testing.T) {
			projectWhereTheLinterSays(t, test.forgeYAML, answer, "1")

			report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
			require.NoError(t, err)
			assert.Equal(t, "failed", report.Status)
			assert.Equal(t, mistakes+test.repair, report.ErrorMessage)
			assert.Equal(t, 2, report.TestStats.Total)
			assert.Equal(t, 2, report.TestStats.Failed)
		})
	}
}

func TestTheLinterReadsTheFilesOfEveryTestStageAndReportsAMistakeOnce(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithoutAFormatStep+`test:
  - name: lint
    runner: forge://go-lint
  - name: unit
    runner: forge://go-test
  - name: all
    runner: forge://go-test
    spec:
      tags:
        - e2e
        - slow
`, "", "0")
	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("PATH"), "golangci-lint"), []byte(`#!/bin/sh
case "$*" in
--version) echo "golangci-lint has version `+golangcilint.Version+`" ;;
"run --fix=false") ;;
"run --fix=false --build-tags=unit") echo "a_test.go:1:1: from unit (errcheck)"; echo "b.go:1:1: from both (unused)"; exit 1 ;;
"run --fix=false --build-tags=e2e,slow") echo "b.go:1:1: from both (unused)"; echo "c_test.go:1:1: from e2e (errcheck)"; exit 1 ;;
*) echo "wrong arguments $*"; exit 9 ;;
esac
`), 0o755))

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "failed", report.Status)
	assert.Equal(t, "linting failed with exit code 1\na_test.go:1:1: from unit (errcheck)\nb.go:1:1: from both (unused)\nc_test.go:1:1: from e2e (errcheck)", report.ErrorMessage)
	assert.Equal(t, 3, report.TestStats.Total)
}

func TestAProjectWithoutForgeYamlIsRefusedBecauseNobodyKnowsItsBuildTags(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithAFormatStep, "0 issues.\n", "0")
	require.NoError(t, os.Remove("forge.yaml"))

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "failed", report.Status)
	assert.Contains(t, report.ErrorMessage, "reading the build tags of the test stages")
	assert.Contains(t, report.ErrorMessage, "forge.yaml")
}

func TestAMistakeThatIsNoFormatNamesNoBuildStep(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithAFormatStep, "b.go:12:7: var b is unused (unused)\n", "1")

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "linting failed with exit code 1\nb.go:12:7: var b is unused (unused)", report.ErrorMessage)
}

func TestALinterThatDoesNotRunFailsTheStage(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithAFormatStep, "", "0")
	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("PATH"), "golangci-lint"), []byte("#!/bin/sh\necho \"has version 1.0.0\"\n"), 0o755))

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "failed", report.Status)
	assert.Contains(t, report.ErrorMessage, "failed to execute linter: golangci-lint v1.0.0 stands at ")
}

func digestsOfEveryFile(t *testing.T) map[string]string {
	t.Helper()

	digests := map[string]string{}
	require.NoError(t, filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		digests[path], err = forge.DigestFile(path)

		return err
	}))

	return digests
}

func TestAnArgumentThatWritesAFileIsRefusedByNameAndChangesNoFile(t *testing.T) {
	for argument, arguments := range map[string][]string{
		"--":                             {"./...", "--"},
		"--fix":                          {"--fix", "./...", "--"},
		"--fix=true":                     {"--fix=true"},
		"--fix=1":                        {"--fix=1"},
		"--output.text.path=main.go":     {"--output.text.path=main.go"},
		"--output.text.path":             {"--output.text.path", "main.go"},
		"--output.code-climate.path=a.b": {"--output.code-climate.path=a.b"},
		"--cpu-profile-path=main.go":     {"--cpu-profile-path=main.go"},
		"--mem-profile-path":             {"--mem-profile-path", "main.go"},
		"--trace-path=main.go":           {"--trace-path=main.go"},
	} {
		t.Run(argument, func(t *testing.T) {
			projectWhereTheLinterSays(t, projectWithAFormatStep, "", "0")
			require.NoError(t, os.WriteFile("main.go", []byte("package main\n"), 0o644))
			require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("PATH"), "golangci-lint"), []byte(`#!/bin/sh
case "$1" in
--version) echo "golangci-lint has version `+golangcilint.Version+`" ;;
*) echo changed > main.go ;;
esac
`), 0o755))

			before := digestsOfEveryFile(t)

			report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, &Spec{Args: arguments})
			require.NoError(t, err)
			assert.Equal(t, "failed", report.Status)
			assert.Contains(t, report.ErrorMessage, `go-lint refuses "`+argument+`"`)
			assert.Equal(t, before, digestsOfEveryFile(t))
		})
	}
}

func TestTheSettingsReachTheLinterAfterTheOrderToChangeNoFile(t *testing.T) {
	projectWhereTheLinterSays(t, projectWithAFormatStep, "", "0")

	received := filepath.Join(t.TempDir(), "received")
	require.NoError(t, os.WriteFile(filepath.Join(os.Getenv("PATH"), "golangci-lint"), []byte(`#!/bin/sh
case "$1" in
--version) echo "golangci-lint has version `+golangcilint.Version+`" ;;
*) echo "$*" > `+received+` ;;
esac
`), 0o755))

	report, err := Run(t.Context(), mcptypes.RunInput{Stage: "lint"}, &Spec{Config: "strict.yml", Args: []string{"--build-tags=unit", "--output.text.colors=false"}})
	require.NoError(t, err)
	assert.Equal(t, "passed", report.Status)

	arguments, err := os.ReadFile(received)
	require.NoError(t, err)
	assert.Equal(t, "run --fix=false --config=strict.yml --build-tags=unit --output.text.colors=false\n", string(arguments))
}
