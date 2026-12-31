//go:build unit

// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/adapter/engineadapter"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const projectWithFilesOfStages = `name: small
artifactStorePath: .forge/artifact-store.yaml
build:
  - name: e2e
    src: ./both
    engine: forge://forge-dev
test:
  - name: cases
    runner: forge://plays-cases
    spec:
      cases: e2e/cases.yaml
      limit: 5
  - name: more-cases
    runner: forge://plays-cases
    spec:
      targets:
        shop:
          documents:
            - ./e2e/../e2e/cases.yaml
  - name: both
    runner: forge://plays-cases
    spec:
      cases: both/cases.yaml
  - name: unit
    runner: forge://has-no-lint
    spec:
      config: unit.yaml
  - name: without-spec
    runner: forge://has-no-lint
`

func writeProjectWithStages(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range map[string]string{
		"forge.yaml":          projectWithFilesOfStages,
		"e2e/cases.yaml":      "a: {}\n",
		"both/cases.yaml":     "a: {}\n",
		"both/forge-dev.yaml": "generator: forge://own\nwiring:\n  specPath: ./cases.yaml\n",
		"unit.yaml":           "a: {}\n",
		"nobody.yaml":         "a: {}\n",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	return resolved
}

func withRunner(t *testing.T, answer func(question questionForARunner) (any, error)) *[]questionForARunner {
	t.Helper()

	asked := []questionForARunner{}

	previous := askRunner
	askRunner = func(runner string, _ *forge.Spec, question questionForARunner) (any, error) {
		if runner == "forge://has-no-lint" {
			return nil, fmt.Errorf("asking: %w", engineadapter.ErrNoTool)
		}

		asked = append(asked, question)

		return answer(question)
	}

	t.Cleanup(func() { askRunner = previous })

	return &asked
}

func TestTheToolLintAsksTheRunnerOfEachStageThatReadsTheFile(t *testing.T) {
	dir := writeProjectWithStages(t)
	file := dir + "/e2e/cases.yaml"
	unsaved := "unsaved: true\n"

	asked := withRunner(t, func(questionForARunner) (any, error) { return findingIn(file), nil })
	output := lint(t, LintInput{CWD: dir, Path: "e2e/cases.yaml", Text: &unsaved})

	require.Empty(t, output.Warnings)
	require.Len(t, output.Findings, 1, "two stages with the same mistake give one finding")
	require.Equal(t, "e2e/cases.yaml", output.Findings[0].Path)

	require.Len(t, *asked, 2)
	require.Equal(t, questionForARunner{
		Path: file, Text: unsaved, RootDir: dir, Spec: map[string]any{"cases": "e2e/cases.yaml", "limit": 5.0},
	}, (*asked)[0])

	lint(t, LintInput{CWD: dir, Path: "e2e/cases.yaml"})
	require.Equal(t, "a: {}\n", (*asked)[2].Text, "without unsaved text the runner gets the text of the file")
}

func TestAMistakeThatABuildAndATestStageFindAppearsOnce(t *testing.T) {
	dir := writeProjectWithStages(t)
	file := dir + "/both/cases.yaml"

	cells := withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(file), nil })
	stages := withRunner(t, func(questionForARunner) (any, error) { return findingIn(file), nil })
	output := lint(t, LintInput{CWD: dir, Path: file})

	require.Len(t, *cells, 1)
	require.Len(t, *stages, 1)
	require.Len(t, output.Findings, 1)
	require.Empty(t, output.Warnings)
}

func TestAFileThatNoStageCanLintGivesAWarning(t *testing.T) {
	dir := writeProjectWithStages(t)
	asked := withRunner(t, func(questionForARunner) (any, error) { return nil, errors.New("asked") })

	for _, file := range []string{"unit.yaml", "nobody.yaml"} {
		output := lint(t, LintInput{CWD: dir, Path: file})
		require.Empty(t, output.Findings)
		require.Equal(t, []string{"no build entry and no test stage can lint " + file}, output.Warnings)
	}

	require.Empty(t, *asked)
}

func TestTheToolLintStartsNoRunnerInADeniedRepository(t *testing.T) {
	dir := writeProjectWithStages(t)
	allowlisttest.Allow(t, "example.com")

	asked := withRunner(t, func(questionForARunner) (any, error) { return nil, errors.New("asked") })
	output := lint(t, LintInput{CWD: dir, Path: "e2e/cases.yaml"})

	require.Empty(t, *asked)
	require.Contains(t, output.Warnings[0], "forge starts no engine here, so it lints nothing")
}

func TestARunnerFromADeniedAddressDoesNotStart(t *testing.T) {
	_, err := askRunner("forge://denied.example/x/y/cmd/z", &forge.Spec{}, questionForARunner{})
	require.ErrorContains(t, err, "denied.example/x/y/cmd/z")
	require.ErrorContains(t, err, "allow list")
}

func linesShownBy(output LintOutput) []string {
	messages := make([]string, len(output.Findings))
	for i, finding := range output.Findings {
		messages[i] = fmt.Sprintf("%s:%d: %s", finding.Path, finding.Line, finding.Message)
	}

	return messages
}

func TestAnEngineThatCannotLintIsAnErrorAndHidesNoKnownMistake(t *testing.T) {
	dir := writeProjectWithStages(t)
	file := dir + "/both/cases.yaml"
	ended := errors.New("it ended")

	withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(file), nil })

	missing := askRunner
	askRunner = func(_ string, config *forge.Spec, question questionForARunner) (any, error) {
		return missing("forge://engine-that-does-not-exist", config, question)
	}

	t.Cleanup(func() { askRunner = missing })

	messages := linesShownBy(lint(t, LintInput{CWD: dir, Path: "both/cases.yaml"}))
	require.Len(t, messages, 2)
	require.Contains(t, messages[0], "both/cases.yaml:1: lint failed: the test stage both: ")
	require.Contains(t, messages[0], "engine-that-does-not-exist")
	require.Equal(t, "both/cases.yaml:2: no", messages[1])

	withForgeDev(t, func(cellOfFile) (any, error) { return nil, ended })
	withRunner(t, func(questionForARunner) (any, error) { return findingIn(file), nil })

	output := lint(t, LintInput{CWD: dir, Path: "both/cases.yaml"})
	require.Equal(t, []string{
		"both/cases.yaml:1: lint failed: the cell " + dir + "/both: it ended",
		"both/cases.yaml:2: no",
	}, linesShownBy(output))
	require.Empty(t, output.Warnings)
}

func TestARunnerMayReportTheLintedFileAndOtherFilesOfTheProject(t *testing.T) {
	dir := writeProjectWithStages(t)
	outside, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	shared := filepath.Join(outside, "cases.yaml")
	require.NoError(t, os.WriteFile(shared, []byte("a: {}\n"), 0o600))
	require.NoError(t, os.Remove(filepath.Join(dir, "both", "cases.yaml")))
	require.NoError(t, os.Symlink(shared, filepath.Join(dir, "both", "cases.yaml")))
	withForgeDev(t, func(cellOfFile) (any, error) { return map[string]any{}, nil })

	other := filepath.Join(outside, "other.yaml")

	for reported, want := range map[string]string{
		shared:                "both/cases.yaml:2: no",
		dir + "/unit.yaml":    dir + "/unit.yaml:2: no",
		other:                 "both/cases.yaml:1: lint failed: the test stage both: the runner forge://plays-cases reports a mistake in " + other + ", which is outside of the project " + dir,
		dir + "/../some.yaml": "both/cases.yaml:1: lint failed: the test stage both: the runner forge://plays-cases reports a mistake in " + dir + "/../some.yaml, which is outside of the project " + dir,
	} {
		withRunner(t, func(questionForARunner) (any, error) { return findingIn(reported), nil })
		require.Equal(t, []string{want}, linesShownBy(lint(t, LintInput{CWD: dir, Path: "both/cases.yaml"})), reported)
	}
}
