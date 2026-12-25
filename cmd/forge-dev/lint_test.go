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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/mcpcaller"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const cellWithEveryDocument = `name: fixture-gui
kind: gui
generator: forge://example.com/org/gui-gen/engines/gui-gen
version: 0.1.0
language: rust
openapi:
  specPath: ./spec.openapi.yaml
proto:
  specPath: ./hello.proto
wiring:
  specPath: ./wiring.yaml
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
layout:
  windows:
    - name: main-window
    - nam: second-window
`

const wiringWithAMistake = `ports:
  clock:
    kind: readClock
  store:
    knd: readFile
`

func writeCell(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	writeKindFixture(t, dir, cellWithEveryDocument)

	for name, text := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600))
	}

	return dir
}

func writeCellWithEveryDocument(t *testing.T) string {
	t.Helper()

	return writeCell(t, map[string]string{"hello.proto": "syntax = \"proto3\";\n", "wiring.yaml": wiringWithAMistake})
}

func lintCell(t *testing.T, input LintInput) []string {
	t.Helper()

	output, err := Lint(context.Background(), input)
	require.NoError(t, err)

	lines := make([]string, len(output.Findings))
	for i, finding := range output.Findings {
		lines[i] = fmt.Sprintf("%s:%d:%d: %s", finding.Path, finding.Line, finding.Column, finding.Message)
	}

	return lines
}

func requireTheSameRefusals(t *testing.T, dir string, want ...string) {
	t.Helper()

	for i := range want {
		want[i] = dir + "/" + want[i]
	}

	require.Equal(t, want, lintCell(t, LintInput{Src: dir}))

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture", Src: dir, Engine: "forge://forge-dev"})
	require.ErrorContains(t, err, strings.Join(want, "\n"))
}

func contentOf(t *testing.T, dir string) map[string]string {
	t.Helper()

	content := map[string]string{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			content[path] = "directory"
			return err
		}

		text, err := os.ReadFile(path)
		content[path] = string(text)

		return err
	}))

	return content
}

func refusal(document, message string, path ...any) map[string]any {
	return map[string]any{"document": document, "path": path, "message": message}
}

func answerRefusals(refusals ...any) map[string]any {
	return map[string]any{"refusals": refusals}
}

func TestABuildAndTheToolLintPlaceEveryRefusalOfAGeneratorOnTheSameLine(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	withStubGenerator(t, &stubGeneratorCaller{answer: answerRefusals(
		refusal("wiring", "the key knd is unknown, write kind", "ports", "store", "knd"),
		refusal("openapi", "greeting is too short", "components", "schemas", "Spec", "required", float64(0)),
		refusal("proto", "the file has no service", "service"),
		refusal("config", "the key nam is unknown, write name", "layout", "windows", float64(1), "nam"),
	)})

	requireTheSameRefusals(
		t, dir,
		"forge-dev.yaml:18:7: the key nam is unknown, write name",
		"hello.proto:1:1: the file has no service",
		"spec.openapi.yaml:14:11: greeting is too short",
		"wiring.yaml:5:5: the key knd is unknown, write kind",
	)
}

func TestARefusalWithAPathDeeperThanTheFileStandsAtTheLastKnownKey(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	withStubGenerator(t, &stubGeneratorCaller{answer: answerRefusals(
		refusal("wiring", "the key path is missing, add path", "ports", "store", "path"),
		refusal("config", "a third window is missing", "layout", "windows", float64(2), "name"),
		refusal("openapi", "without a path"),
	)})

	requireTheSameRefusals(
		t, dir,
		"forge-dev.yaml:16:3: a third window is missing",
		"spec.openapi.yaml:1:1: without a path",
		"wiring.yaml:4:3: the key path is missing, add path",
	)
}

func TestTheSingleErrorOfAnOldGeneratorStandsAtTheStartOfItsDocument(t *testing.T) {
	stub := &stubGeneratorCaller{err: &mcpcaller.RefusedCall{Message: "emitting the cell: unknown key knd"}}
	withStubGenerator(t, stub)

	requireTheSameRefusals(t, writeCellWithEveryDocument(t), "wiring.yaml:1:1: emitting the cell: unknown key knd")

	dir := t.TempDir()
	writeKindFixture(t, dir, customKindYaml())
	requireTheSameRefusals(t, dir, "spec.openapi.yaml:1:1: emitting the cell: unknown key knd")
}

func TestAGeneratorThatDoesNotStartIsMarkedAtItsKey(t *testing.T) {
	withStubGenerator(t, &stubGeneratorCaller{err: errors.New("connection closed")})

	requireTheSameRefusals(t, writeCellWithEveryDocument(t),
		"forge-dev.yaml:3:1: generator: calling generator forge://example.com/org/gui-gen/engines/gui-gen: connection closed")
}

func TestABuildAndTheToolLintPlaceEveryMistakeOfTheCellOnTheSameLine(t *testing.T) {
	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_a.rs"))})

	engine := "name: fixture-engine\nkind: %s\nversion: 0.1.0\nopenapi:\n  specPath: ./spec.openapi.yaml\n%sgenerate:\n  packageName: main\n"

	for name, test := range map[string]struct {
		config string
		spec   string
		want   []string
	}{
		"an unknown key": {
			config: strings.Replace(customKindYaml(), "packageName", "packageNam", 1),
			want: []string{
				`forge-dev.yaml:8:1: the key "packageName" is missing, add packageName`,
				`forge-dev.yaml:9:3: the key "packageNam" is unknown, the keys are buildFunc, checkFunc, createFunc, deleteFunc, docsBaseURL, handlersFunc, packageName, runFunc, specTypes, write packageName`,
			},
		},
		"two commands with one name and a key of another kind": {
			config: "name: fixture-cli\nkind: cli\nversion: 0.1.0\nopenapi:\n  specPath: ./spec.openapi.yaml\ngenerate:\n  packageName: main\n  checkFunc: check\nlayout:\n  commands:\n    - name: run\n      description: x\n    - name: run\n      description: x\n",
			want: []string{
				"forge-dev.yaml:8:3: generate.checkFunc: only an engine that forge-dev generates in go calls this function, remove the key",
				`forge-dev.yaml:13:7: layout.commands[1].name: duplicate command name "run"`,
			},
		},
		"a tool with an unknown schema": {
			config: fmt.Sprintf(engine, "mcp-server", "layout:\n  tools:\n    - name: get\n      description: x\n      input: Missing\n"),
			want:   []string{`forge-dev.yaml:10:7: layout.tools[0].input: schema "Missing" not found in components.schemas`},
		},
		"a spec file that does not exist": {
			config: strings.Replace(customKindYaml(), "./spec.openapi.yaml", "./absent.yaml", 1),
			want:   []string{"forge-dev.yaml:7:3: openapi.specPath: the spec file DIR/absent.yaml does not exist"},
		},
		"a word that no reader checks": {
			config: fmt.Sprintf(engine, "builder", ""),
			spec:   strings.Replace(minimalSpec, "description:", "not:", 1),
			want:   []string{`spec.openapi.yaml:12:11: no reader checks the word "not", remove not`},
		},
		"a document without the schema Spec": {
			config: fmt.Sprintf(engine, "builder", ""),
			spec:   strings.Replace(minimalSpec, "Spec:", "Other:", 1),
			want:   []string{"spec.openapi.yaml:6:3: spec must have a 'Spec' schema as the main entry point"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeKindFixture(t, dir, test.config)

			if test.spec != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "spec.openapi.yaml"), []byte(test.spec), 0o600))
			}

			for i := range test.want {
				test.want[i] = strings.Replace(test.want[i], "DIR", dir, 1)
			}

			requireTheSameRefusals(t, dir, test.want...)
		})
	}
}

func TestACellWithoutItsUsageTextIsRefusedAtTheStartOfForgeDevYaml(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	require.NoError(t, os.Remove(filepath.Join(dir, "docs", "usage.md")))

	requireTheSameRefusals(t, dir, "forge-dev.yaml:1:1: docs/usage.md is required but not found at "+dir+"/docs/usage.md")
}

func TestTheToolLintHandsTheUnsavedTextOfEachFileToTheGenerator(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	stub := &stubGeneratorCaller{answer: answerRefusals(refusal("wiring", "the key knd is unknown", "ports", "store", "knd"))}
	withStubGenerator(t, stub)

	unsaved := "ports:\n  store:\n    knd: x\n"
	require.Equal(t, []string{dir + "/wiring.yaml:3:5: the key knd is unknown"},
		lintCell(t, LintInput{Src: dir, Path: filepath.Join(dir, "wiring.yaml"), Text: unsaved}))
	require.Equal(t, unsaved, stub.model.WiringSpec)

	require.Equal(t, []string{dir + `/forge-dev.yaml:1:1: the key "generate" is missing, add generate`},
		lintCell(t, LintInput{Src: dir, Path: filepath.Join(dir, "forge-dev.yaml"), Text: "name: a\nkind: b\nversion: 0.1.0\n"})[:1])

	stub.answer = answerFiles(headeredFile("zz_generated_a.rs"))
	lintCell(t, LintInput{Src: dir, Path: filepath.Join(dir, "spec.openapi.yaml"), Text: minimalSpec + "# unsaved\n"})
	require.Contains(t, stub.model.OpenAPISpec, "# unsaved")
}

func TestTheToolLintWritesAndRemovesNothing(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_old.rs"))})

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture", Src: dir, Engine: "forge://forge-dev"})
	require.NoError(t, err)

	before := contentOf(t, dir)

	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("deep/zz_generated_new.rs"))})
	require.Empty(t, lintCell(t, LintInput{Src: dir}))
	require.Equal(t, before, contentOf(t, dir))

	withStubGenerator(t, &stubGeneratorCaller{answer: answerRefusals(refusal("wiring", "no"))})
	require.Len(t, lintCell(t, LintInput{Src: dir}), 1)
	require.Equal(t, before, contentOf(t, dir))
}

func TestABuildThatAGeneratorRefusesWritesNothing(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	before := contentOf(t, dir)

	withStubGenerator(t, &stubGeneratorCaller{answer: answerRefusals(refusal("wiring", "no"))})

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture", Src: dir, Engine: "forge://forge-dev"})
	require.Error(t, err)
	require.Equal(t, before, contentOf(t, dir))
}

func TestAWrongAnswerOfAGeneratorIsNamedAtTheStartOfForgeDevYaml(t *testing.T) {
	dir := writeCellWithEveryDocument(t)

	for want, answer := range map[string]map[string]any{
		"answered files and refusals": {"files": []any{headeredFile("zz_generated_a.rs")}, "refusals": []any{refusal("wiring", "no")}},
		"answered no files":           {},
		`refuses a part of the document "wirin", and this cell has only wiring, proto, openapi, config: no`: answerRefusals(refusal("wirin", "no")),
	} {
		withStubGenerator(t, &stubGeneratorCaller{answer: answer})

		found := lintCell(t, LintInput{Src: dir})
		require.Len(t, found, 1)
		require.Contains(t, found[0], "forge-dev.yaml:1:1: ")
		require.Contains(t, found[0], want)
	}
}

func TestAGeneratorOutsideOfTheAllowListIsMarkedAtItsKeyAndNeverStarts(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	allowlisttest.Allow(t, dir)

	found := lintCell(t, LintInput{Src: dir})

	require.Len(t, found, 1)
	require.Contains(t, found[0], dir+"/forge-dev.yaml:3:1: generator: resolving generator forge://example.com/org/gui-gen/engines/gui-gen: forge does not start")
}

func TestNoRefusalShowsTheLoginInTheAddressOfAGenerator(t *testing.T) {
	for _, scheme := range []string{"forge://", "https://"} {
		dir := writeCellWithEveryDocument(t)
		path := filepath.Join(dir, "forge-dev.yaml")
		text := strings.Replace(cellWithEveryDocument, "forge://example.com", scheme+"user:SECRET@example.com", 1)
		require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

		found := lintCell(t, LintInput{Src: dir})

		require.Len(t, found, 1)
		require.Contains(t, found[0], scheme+"example.com/org/gui-gen/engines/gui-gen")
		require.NotContains(t, found[0], "SECRET")
	}
}

func TestTheToolLintStartsNoGeneratorInADirectoryOutsideOfTheAllowList(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	allowlisttest.Allow(t, "example.com")

	stub := &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_a.rs"))}
	withStubGenerator(t, stub)

	_, err := Lint(context.Background(), LintInput{Src: dir})
	require.ErrorContains(t, err, "forge-dev starts no generator for "+dir)
	require.Empty(t, stub.model)
}

func TestAWrongByteInASavedFileIsRefusedByTheBuildAndTheToolLint(t *testing.T) {
	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_a.rs"))})

	for name, text := range map[string]string{"spec.openapi.yaml": minimalSpec, "forge-dev.yaml": cellWithEveryDocument} {
		dir := writeCellWithEveryDocument(t)
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(text+"# \xff\n"), 0o600))

		requireTheSameRefusals(t, dir, name+":1:1: yaml: invalid leading UTF-8 octet")
	}
}

func TestTheToolLintRefusesTheTextOfAFileThatTheCellDoesNotRead(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_a.rs"))})

	_, err := Lint(context.Background(), LintInput{Src: dir, Path: filepath.Join(dir, "other.yaml"), Text: "a: 1\n"})
	require.ErrorContains(t, err, "the cell "+dir+" reads no file "+dir+"/other.yaml")
}

func TestABuildNamesTheFileThatItCannotWrite(t *testing.T) {
	dir := writeCellWithEveryDocument(t)
	withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_a.rs"))})
	require.NoError(t, os.Mkdir(filepath.Join(dir, "zz_generated_a.rs"), 0o755))

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture", Src: dir, Engine: "forge://forge-dev"})
	require.ErrorContains(t, err, "writing "+dir+"/zz_generated_a.rs")
}
