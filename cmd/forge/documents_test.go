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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const (
	documentOfOwn = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
      properties:
        tags:
          type: string
`

	projectWithOwnEngine = `name: small
artifactStorePath: .forge/artifact-store.yaml
engines:
  - alias: own
    engine: ./own
  - alias: silent
    engine: ./silent
  - alias: both
    type: builder
    builder:
      - engine: forge://own
      - engine: forge://silent
test:
`

	oneStage = `  - name: unit
    runner: forge://own
`
)

func projectWithStages(t *testing.T, stages string) (dir, configPath string) {
	t.Helper()

	dir = t.TempDir()
	for name, content := range map[string]string{
		"forge.yaml": projectWithOwnEngine + stages, "own/forge-dev.yaml": "openapi:\n  specPath: ./own.yaml\n",
		"own/own.yaml": documentOfOwn, "silent/main.go": "package main\n",
	} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	t.Cleanup(func() { engineresolver.Use(engineresolver.Registry{}) })

	return dir, filepath.Join(dir, "forge.yaml")
}

func askForDocuments(t *testing.T, dir string, addresses ...string) (*mcp.CallToolResult, []EngineDocument) {
	t.Helper()

	result, output, err := handleDocumentsTool(context.Background(), nil, DocumentsInput{Addresses: addresses, CWD: dir})
	require.NoError(t, err)

	if result.IsError {
		return result, nil
	}

	return result, output.(DocumentsOutput).Documents
}

func TestTheToolDocumentsAnswersEachAddressWithItsDocumentOrARefusal(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)

	_, got := askForDocuments(t, dir,
		"forge://own", "alias://own", "forge://silent", "alias://both", "alias://missing", "forge://denied.example/x/y/cmd/z")

	require.Len(t, got, 6)
	require.Equal(t, EngineDocument{Address: "forge://own", Document: documentOfOwn}, got[0])
	require.Equal(t, EngineDocument{Address: "alias://own", Document: documentOfOwn}, got[1])

	for i, reason := range map[int]string{
		2: "holds no forge-dev.yaml", 3: "starts several engines", 4: "engine alias not found: missing", 5: "denied.example/x/y/cmd/z",
	} {
		require.Empty(t, got[i].Document)
		require.Contains(t, got[i].Refusal, reason)
	}
}

func TestTheToolDocumentsAnswersNothingInADeniedRepository(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)
	config := t.TempDir()
	require.NoError(t, allowlisttest.WriteConfig(config, "example.com"))
	t.Setenv("XDG_CONFIG_HOME", config)

	result, _ := askForDocuments(t, dir, "forge://own")
	require.True(t, result.IsError)
}

func TestAMistakeInASecondStageWithTheSameRunnerIsFoundAtItsPlace(t *testing.T) {
	dir, configPath := projectWithStages(t, oneStage+`    spec:
      tags: unit
  - name: e2e
    runner: forge://own
    spec:
      tag: e2e
`)
	askForDocuments(t, dir)

	_, _, err := checkConfig(configPath, func(ref engineReference) { t.Errorf("forge started %s", ref.URI) })
	require.ErrorContains(t, err, configPath+`:21:7: unknown key "tag", did you mean "tags"?`)
}

func TestAnEngineWithoutADocumentKeepsItsSpecAndGetsAWarning(t *testing.T) {
	dir, configPath := projectWithStages(t, "  - name: unit\n    runner: forge://silent\n    spec:\n      anything: 1\n")

	output := lint(t, LintInput{Path: configPath, CWD: dir})
	require.Empty(t, output.Findings)
	require.Len(t, output.Warnings, 1)
	require.Contains(t, output.Warnings[0], "forge://silent")
}

func TestTheToolLintAndConfigValidateFindAnAbsentSpecAndAWrongSpecOfAnAliasAtTheSamePlace(t *testing.T) {
	const documentOfNeeds = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
      required:
        - command
      properties:
        command:
          type: string
`

	const engines = `name: small
artifactStorePath: .forge/artifact-store.yaml
engines:
  - alias: own
    engine: ./own
  - alias: needs
    engine: ./needs
  - alias: one
    type: builder
    builder:
      - engine: forge://needs
  - alias: complete
    type: builder
    builder:
      - engine: forge://needs
        spec:
          command: x
  - alias: both
    type: builder
    builder:
      - engine: forge://own
      - engine: forge://needs
  - alias: free
    engine: ./free
`

	const absent = `forge://needs requires a spec: missing required key "command"`

	for name, test := range map[string]struct {
		rest string
		want []string
	}{
		"an entry of build":                {"build:\n  - name: a\n    src: .\n    engine: forge://needs\n", []string{"26:5 " + absent}},
		"the second of two equal stages":   {"test:\n  - name: a\n    runner: forge://own\n  - name: b\n    runner: forge://needs\n  - runner: forge://needs\n    name: c\n", []string{"28:5 " + absent, "30:5 " + absent}},
		"an alias with one engine":         {"build:\n  - name: a\n    src: .\n    engine: alias://one\n", []string{"26:5 " + absent}},
		"an alias that brings the spec":    {"build:\n  - name: a\n    src: .\n    engine: alias://complete\n", []string{}},
		"an engine without a schema Spec":  {"build:\n  - name: a\n    src: .\n    engine: forge://free\n", []string{`28:13 the document of engine "forge://free" has no schema "Spec"`}},
		"an alias with two engines":        {"build:\n  - name: a\n    src: .\n    engine: alias://both\n", []string{"26:5 " + absent}},
		"an engine below an alias testenv": {"  - alias: cluster\n    type: testenv\n    testenv:\n      - engine: forge://needs\n", []string{"28:9 " + absent}},
		"the testenv of a stage": {"test:\n  - name: a\n    runner: forge://own\n    testenv: forge://needs\n    spec:\n      tags: x\n", []string{
			`26:5 forge://needs gets no spec as the testenv of a stage: missing required key "command"`,
		}},
		"a wrong spec for two engines": {"build:\n  - name: a\n    src: .\n    engine: alias://both\n    spec:\n      command: x\n", []string{
			`30:7 alias://both passes this spec to forge://own: unknown key "command", expected tags`,
		}},
		"a wrong key for both engines": {"build:\n  - name: a\n    src: .\n    engine: alias://both\n    spec:\n      plant: 1\n", []string{
			`29:5 alias://both passes this spec to forge://needs: missing required key "command"`,
			`30:7 alias://both passes this spec to forge://needs: unknown key "plant", expected command`,
			`30:7 alias://both passes this spec to forge://own: unknown key "plant", expected tags`,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			dir, configPath := projectWithStages(t, "")
			for engine, document := range map[string]string{
				"needs": documentOfNeeds, "free": "openapi: 3.0.3\ncomponents:\n  schemas:\n    Other:\n      type: object\n",
			} {
				require.NoError(t, os.MkdirAll(filepath.Join(dir, engine), 0o755))
				require.NoError(t, os.WriteFile(filepath.Join(dir, engine, "forge-dev.yaml"), []byte("openapi:\n  specPath: ./own.yaml\n"), 0o600))
				require.NoError(t, os.WriteFile(filepath.Join(dir, engine, "own.yaml"), []byte(document), 0o600))
			}
			require.NoError(t, os.WriteFile(configPath, []byte(engines+test.rest), 0o600))

			found := messagesOf(lint(t, LintInput{CWD: dir}))
			require.Equal(t, test.want, found)

			if len(test.want) == 0 {
				return
			}

			askForDocuments(t, dir)

			_, answer, err := checkConfig(configPath, func(ref engineReference) { t.Errorf("forge started %s", ref.URI) })
			require.Nil(t, answer)

			for _, message := range test.want {
				place, text, _ := strings.Cut(message, " ")
				require.ErrorContains(t, err, configPath+":"+place+": "+text)
			}
		})
	}
}

func TestAnEngineInTheSpecOfAnEngineIsCheckedLikeAnEngineOfForgeYAML(t *testing.T) {
	const documentOfMachines = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
      properties:
        providers:
          type: array
          items:
            type: object
            properties:
              engine:
                type: string
                format: engine
              spec:
                type: object
                x-spec-of: engine
`

	for provider, want := range map[string]string{
		"forge://own":                         "",
		"forge://ownn":                        "resolving forge://ownn: ",
		"forge://denied.example/x/y/cmd/z":    "denied.example/x/y/cmd/z is not on your allow list",
		"./build/bin/machines-of-this-laptop": "21:23 unsupported engine protocol: ./build/bin/machines-of-this-laptop is not the address of an engine. Write a forge:// address, for example forge://machines-of-this-laptop",
		"alias://own":                         "Write the forge:// address behind the alias",
	} {
		t.Run(provider, func(t *testing.T) {
			dir, configPath := projectWithStages(t, "")
			require.NoError(t, os.MkdirAll(filepath.Join(dir, "machines"), 0o755))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "machines", "forge-dev.yaml"), []byte("openapi:\n  specPath: ./own.yaml\n"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(dir, "machines", "own.yaml"), []byte(documentOfMachines), 0o600))
			require.NoError(t, os.WriteFile(configPath, []byte(strings.TrimSuffix(projectWithOwnEngine, "test:\n")+`  - alias: machines
    engine: ./machines
  - alias: cluster
    type: testenv
    testenv:
      - engine: forge://machines
        spec:
          providers:
            - engine: `+provider+`
              spec:
                tags: x
`), 0o600))

			found := messagesOf(lint(t, LintInput{CWD: dir}))
			if want == "" {
				require.Empty(t, found)
				return
			}

			require.Len(t, found, 1)
			require.Contains(t, found[0], want)
		})
	}
}

func TestAnEngineBelowTestenvMayFilterVariablesAndNeverSeesTheFilter(t *testing.T) {
	dir, configPath := projectWithStages(t, "")
	cluster := strings.TrimSuffix(projectWithOwnEngine, "test:\n") + `  - alias: cluster
    type: testenv
    testenv:
      - engine: forge://own
        spec:
          tags: x
          envPropagation:
            whitelist:
              - HOME
`
	require.NoError(t, os.WriteFile(configPath, []byte(cluster), 0o600))
	require.Empty(t, lint(t, LintInput{CWD: dir}).Findings)

	spec, err := forge.ReadSpecFromPath(configPath)
	require.NoError(t, err)

	refs := extractEngineURIs(spec)
	require.Len(t, refs, 1)
	require.Equal(t, map[string]any{"tags": "x"}, refs[0].Spec)
	require.Contains(t, spec.Engines[3].Testenv[0].Spec, "envPropagation")

	alsoInABuild := cluster + "build:\n  - name: a\n    src: .\n    engine: forge://own\n    spec:\n      envPropagation:\n        disabled: true\n"
	require.Equal(t, []string{`27:7 unknown key "envPropagation", expected tags`}, messagesOf(lint(t, LintInput{CWD: dir, Text: &alsoInABuild})))
}

func TestEachAnswerOfAnEngineBelongsToItsOwnEntry(t *testing.T) {
	refs := []engineReference{{URI: "alias://first", SpecName: "a"}, {URI: "alias://second", SpecName: "b"}}
	results := askEveryEngine(refs, &forge.Spec{}, "forge.yaml", func(engineReference) {})

	require.Len(t, results, 2)

	for i, result := range results {
		require.Equal(t, refs[i], result.Ref)
		require.Contains(t, result.Output.InfraError, refs[i].URI)
	}
}

func lint(t *testing.T, input LintInput) LintOutput {
	t.Helper()

	result, output, err := handleLintTool(context.Background(), nil, input)
	require.NoError(t, err)
	require.False(t, result.IsError)

	return output.(LintOutput)
}

func messagesOf(output LintOutput) []string {
	messages := make([]string, len(output.Findings))
	for i, finding := range output.Findings {
		messages[i] = fmt.Sprintf("%d:%d %s", finding.Line, finding.Column, finding.Message)
	}

	return messages
}

func TestTheToolLintReadsTheUnsavedTextAndItsNewAlias(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)
	unsaved := strings.NewReplacer("alias: own", "alias: renamed", "forge://own", "forge://renamed").
		Replace(projectWithOwnEngine + oneStage + "    spec:\n      tag: x\n")

	require.Empty(t, lint(t, LintInput{CWD: dir}).Findings)
	require.Equal(t, []string{`17:7 unknown key "tag", did you mean "tags"?`},
		messagesOf(lint(t, LintInput{CWD: dir, Text: &unsaved})))
}

func TestTheToolLintNamesAMistakeInEveryStateOfATextThatSomebodyWrites(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)

	for text, message := range map[string]string{
		"name: [": "1:1 yaml",
		"name: small\nartifactStorePath: x\nplanted: 1\n":             `3:1 unknown key "planted"`,
		"name: small\nartifactStorePath: x\nbuild: 5\n":               `3:8 expected a list but found 5`,
		"name: small\nartifactStorePath: x\nengines:\n  - alias: a\n": "1:1 ",
		projectWithOwnEngine + "  - name: a\n    runner: alias://b\n": "engine alias not found: b",
	} {
		got := messagesOf(lint(t, LintInput{CWD: dir, Text: &text}))
		require.NotEmpty(t, got, text)
		require.Contains(t, got[0], message)
	}
}

func TestTheToolLintReadsOnlyTheStructureInADeniedRepository(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage+"    spec:\n      tag: x\n    planted: 1\n")
	config := t.TempDir()
	require.NoError(t, allowlisttest.WriteConfig(config, "example.com"))
	t.Setenv("XDG_CONFIG_HOME", config)

	output := lint(t, LintInput{CWD: dir})
	require.Len(t, output.Findings, 1)
	require.Contains(t, output.Findings[0].Message, "planted")
	require.Len(t, output.Warnings, 1)
	require.Contains(t, output.Warnings[0], "forge lints no spec of an engine here")
}
