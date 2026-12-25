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

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
)

const projectWithCells = `name: small
artifactStorePath: .forge/artifact-store.yaml
build:
  - name: tool
    src: ./tool
    engine: forge://forge-dev
  - name: tool-binary
    src: ./tool
    engine: forge://go-build
  - name: server
    src: ./tool/src/driver/rest
    engine: forge://forge-dev
  - name: client
    src: ./client
    engine: forge://forge-dev
  - name: image
    src: ./Containerfile
    engine: forge://container-build
`

func writeProject(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range map[string]string{
		"forge.yaml":                           projectWithCells,
		"Containerfile":                        "FROM scratch\n",
		"api/memo.v1.yaml":                     "openapi: 3.0.3\n",
		"tool/forge-dev.yaml":                  "generator: forge://own\nwiring:\n  specPath: ./wiring.yaml\n",
		"tool/wiring.yaml":                     "ports: {}\n",
		"tool/controllers.yaml":                "controllers: {}\n",
		"tool/src/driver/rest/forge-dev.yaml":  "generator: forge://silent\nopenapi:\n  specPath: ../../../../api/memo.v1.yaml\n",
		"client/forge-dev.yaml":                "openapi:\n  specPath: ../api/memo.v1.yaml\n",
		"own/forge-dev.yaml":                   "openapi:\n  specPath: ./own.yaml\n",
		"own/own.yaml":                         documentOfOwn,
		"orphan/cli.yaml":                      "commands: {}\n",
		"tool/src/driver/rest/zz_generated.rs": "",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	return resolved
}

func withForgeDev(t *testing.T, answer func(cell cellOfFile) (any, error)) *[]cellOfFile {
	t.Helper()

	var asked []cellOfFile

	previous := askForgeDev
	askForgeDev = func(cell cellOfFile) (any, error) {
		asked = append(asked, cellOfFile{Src: cell.Src, Path: cell.Path, Text: cell.Text})
		return answer(cell)
	}

	t.Cleanup(func() { askForgeDev = previous })

	return &asked
}

func findingIn(path string) map[string]any {
	return map[string]any{"findings": []any{map[string]any{
		"path": path, "line": 2, "column": 3, "endColumn": 6, "rule": "refused", "message": "no",
	}}}
}

func TestTheToolLintPassesEachFileToTheCellsThatReadIt(t *testing.T) {
	dir := writeProject(t)
	unsaved := "unsaved: true\n"

	for name, want := range map[string][]cellOfFile{
		"tool/forge-dev.yaml":   {{Src: dir + "/tool", Path: dir + "/tool/forge-dev.yaml", Text: unsaved}},
		"tool/wiring.yaml":      {{Src: dir + "/tool", Path: dir + "/tool/wiring.yaml", Text: unsaved}},
		"tool/controllers.yaml": {{Src: dir + "/tool"}},
		"orphan/cli.yaml":       nil,
		"api/memo.v1.yaml": {
			{Src: dir + "/tool/src/driver/rest", Path: dir + "/api/memo.v1.yaml", Text: unsaved},
			{Src: dir + "/client", Path: dir + "/api/memo.v1.yaml", Text: unsaved},
		},
	} {
		asked := withForgeDev(t, func(cell cellOfFile) (any, error) { return findingIn(cell.Path), nil })
		output := lint(t, LintInput{CWD: dir, Path: name, Text: &unsaved})

		require.Equal(t, want, *asked, name)
		require.Len(t, output.Findings, min(len(want), 1), "%s: two cells with the same refusal give one finding", name)

		if name != "tool/controllers.yaml" && want != nil {
			require.Equal(t, name, output.Findings[0].Path)
			require.Empty(t, output.Warnings)
		}
	}
}

func TestTheToolLintAnswersThePathOfTheCallerForAFileThatOnlyTheGeneratorOpens(t *testing.T) {
	dir := writeProject(t)
	withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(dir + "/tool/controllers.yaml"), nil })

	output := lint(t, LintInput{CWD: dir, Path: "tool/controllers.yaml"})
	require.Equal(t, "tool/controllers.yaml", output.Findings[0].Path)
}

func TestTheToolLintSaysWhenNoCellGetsTheTextOfAFile(t *testing.T) {
	dir := writeProject(t)
	withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(dir + "/tool/wiring.yaml"), nil })

	output := lint(t, LintInput{CWD: dir, Path: "orphan/cli.yaml"})
	require.Equal(t, []string{"no build entry has a cell that reads orphan/cli.yaml, so forge lints nothing"}, output.Warnings)

	unsaved := "unsaved: true\n"
	output = lint(t, LintInput{CWD: dir, Path: "tool/controllers.yaml", Text: &unsaved})
	require.Equal(t, dir+"/tool/wiring.yaml", output.Findings[0].Path)
	require.Equal(t, []string{"forge linted the saved text of tool/controllers.yaml, save the file to lint your changes"}, output.Warnings)

	require.NoError(t, os.WriteFile(filepath.Join(dir, "client", "forge-dev.yaml"), []byte("openapi: ["), 0o600))
	require.Contains(t, lint(t, LintInput{CWD: dir, Path: "api/memo.v1.yaml"}).Warnings[0], "forge does not know the files of the cell "+dir+"/client")

	require.NoError(t, os.Remove(filepath.Join(dir, "forge.yaml")))
	require.Contains(t, lint(t, LintInput{CWD: dir, Path: "tool/wiring.yaml"}).Warnings[0], "forge finds the cell of tool/wiring.yaml through the build entries")
}

func TestTheToolLintFindsTheProjectOfAnAbsolutePath(t *testing.T) {
	dir := writeProject(t)
	nested := filepath.Join(dir, "api", "forge.yaml")
	require.NoError(t, os.WriteFile(nested, []byte("name: nested\nartifactStorePath: .forge/artifact-store.yaml\n"), 0o600))
	t.Chdir(t.TempDir())

	asked := withForgeDev(t, func(cell cellOfFile) (any, error) { return findingIn(cell.Path), nil })
	output := lint(t, LintInput{Path: dir + "/tool/wiring.yaml"})

	require.Equal(t, []cellOfFile{{Src: dir + "/tool"}}, *asked)
	require.Empty(t, output.Warnings)

	require.Empty(t, lint(t, LintInput{Path: nested}).Findings)

	inBoth := dir + "/api/memo.v1.yaml"
	output = lint(t, LintInput{Path: inBoth})
	require.Equal(t, []string{"no build entry has a cell that reads " + inBoth + ", so forge lints nothing"}, output.Warnings, "the project nearest to the file counts")

	output = lint(t, LintInput{CWD: dir, Path: inBoth})
	require.Empty(t, output.Warnings, "the given project counts before the nearest one")
	require.Len(t, output.Findings, 1)

	foreign := filepath.Join(t.TempDir(), "cli.yaml")
	output = lint(t, LintInput{Path: foreign, Text: new(string)})
	require.Contains(t, output.Warnings[0], "forge finds the cell of "+foreign+" through the build entries")
}

func TestTheToolLintGivesNoWarningForATextThatIsSaved(t *testing.T) {
	dir := writeProject(t)
	withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(dir + "/tool/controllers.yaml"), nil })

	saved := "controllers: {}\n"
	output := lint(t, LintInput{CWD: dir, Path: "tool/controllers.yaml", Text: &saved})
	require.Len(t, output.Findings, 1)
	require.Empty(t, output.Warnings)

	require.Empty(t, lint(t, LintInput{CWD: dir, Path: "tool/controllers.yaml"}).Warnings)
}

func TestTheToolLintStartsNoForgeDevInADeniedRepository(t *testing.T) {
	dir := writeProject(t)
	allowlisttest.Allow(t, "example.com")

	asked := withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(""), nil })
	output := lint(t, LintInput{CWD: dir, Path: "tool/wiring.yaml"})

	require.Empty(t, *asked)
	require.Empty(t, output.Findings)
	require.Contains(t, output.Warnings[0], "forge starts no engine here, so forge-dev lints nothing")
}

func TestTheToolLintRefusesAGeneratedFileByName(t *testing.T) {
	dir := writeProject(t)

	result, _, err := handleLintTool(context.Background(), nil, LintInput{CWD: dir, Path: "tool/src/driver/rest/zz_generated.rs"})
	require.NoError(t, err)
	require.True(t, result.IsError)
}

const companionThatPrints = `#!/bin/sh
content=$(cat /dev/stdin)
echo "$*" > "$0.args"
case "$content" in
  *membrs*) echo 'NAME: reading /dev/stdin: json: unknown field "membrs"' >&2; exit 1;;
  *broken*) echo 'NAME: reading /dev/stdin: yaml: line 3: did not find expected key' >&2; exit 1;;
  *crash*) echo 'no network' >&2; exit 1;;
esac
echo fine
`

func TestTheToolLintPassesTheFilesOfForgeFactoryAndForgeCIToTheirProgram(t *testing.T) {
	dir := writeProject(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", t.TempDir())

	for _, name := range []string{"forge-factory", "forge-ci"} {
		program := filepath.Join(bin, name)
		require.NoError(t, os.WriteFile(program, []byte(strings.ReplaceAll(companionThatPrints, "NAME", name)), 0o755))

		file := name + ".yaml"
		for text, want := range map[string][]string{
			"name: x\n":              {},
			"membrs: []\n":           {`1:1 reading ` + file + `: json: unknown field "membrs"`},
			"a: 1\nb: 2\n  broken\n": {`3:1 reading ` + file + `: yaml: line 3: did not find expected key`},
		} {
			require.Equal(t, want, messagesOf(lint(t, LintInput{CWD: dir, Path: file, Text: &text})), name)
		}

		args, err := os.ReadFile(program + ".args")
		require.NoError(t, err)
		require.Equal(t, "validate --config /dev/stdin --root "+dir+"\n", string(args))

		text := "crash"
		result, _, err := handleLintTool(context.Background(), nil, LintInput{CWD: dir, Path: file, Text: &text})
		require.NoError(t, err)
		require.True(t, result.IsError, "a program that fails without a message about the file is no mistake in the file")
	}
}

func TestTheToolDocumentsReturnsTheDocumentsOfFiles(t *testing.T) {
	dir := writeProject(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge.yaml"), []byte(projectWithCells+"engines:\n  - alias: own\n    engine: ./own\n"), 0o600))

	_, output, err := handleDocumentsTool(context.Background(), nil, DocumentsInput{CWD: dir, Files: []string{
		"forge.yaml", "tool/forge-dev.yaml", "tool/wiring.yaml", "api/memo.v1.yaml", "tool/controllers.yaml", "forge-ci.yaml",
	}})
	require.NoError(t, err)

	refused := "no OpenAPI document describes this file"
	require.Equal(t, []FileDocument{
		{File: "forge.yaml", Document: api.Forge, Schema: "Spec"},
		{File: "tool/forge-dev.yaml", Document: api.ForgeDev, Schema: "Config"},
		{File: "tool/wiring.yaml", Document: documentOfOwn},
		{File: "api/memo.v1.yaml", Refusal: refused},
		{File: "tool/controllers.yaml", Refusal: refused},
		{File: "forge-ci.yaml", Refusal: refused},
	}, output.(DocumentsOutput).Files)
}

func TestTheDocumentOfForgeYamlNeedsNoAllowListAndTheDocumentOfACellFileDoes(t *testing.T) {
	dir := writeProject(t)
	allowlisttest.Allow(t, "example.com")

	_, output, err := handleDocumentsTool(context.Background(), nil, DocumentsInput{CWD: dir, Files: []string{"forge.yaml", "tool/wiring.yaml"}})
	require.NoError(t, err)

	files := output.(DocumentsOutput).Files
	require.Equal(t, api.Forge, files[0].Document)
	require.Contains(t, files[1].Refusal, "forge starts no engine here")
}

func TestTheToolLintLetsForgeDevReadASavedFileItself(t *testing.T) {
	dir := writeProject(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "tool", "wiring.yaml"), []byte("ports: {} # \xff\n"), 0o600))

	asked := withForgeDev(t, func(cellOfFile) (any, error) { return findingIn(dir + "/tool/wiring.yaml"), nil })
	output := lint(t, LintInput{CWD: dir, Path: "tool/wiring.yaml"})

	require.Equal(t, []cellOfFile{{Src: dir + "/tool"}}, *asked, "JSON replaces a wrong byte, so a copy of the text hides the mistake")
	require.Equal(t, "tool/wiring.yaml", output.Findings[0].Path)
}
