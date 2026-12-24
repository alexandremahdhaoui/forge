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
	require.ErrorContains(t, err, configPath+`:21:7: the key "tag" is unknown, the keys are tags`)
}

func TestAnEngineWithoutADocumentKeepsItsSpecAndGetsAWarning(t *testing.T) {
	dir, configPath := projectWithStages(t, "  - name: unit\n    runner: forge://silent\n    spec:\n      anything: 1\n")

	output := check(t, CheckInput{Path: configPath, CWD: dir})
	require.Empty(t, output.Findings)
	require.Len(t, output.Warnings, 1)
	require.Contains(t, output.Warnings[0], "forge://silent")
}

func check(t *testing.T, input CheckInput) CheckOutput {
	t.Helper()

	result, output, err := handleCheckTool(context.Background(), nil, input)
	require.NoError(t, err)
	require.False(t, result.IsError)

	return output.(CheckOutput)
}

func messagesOf(output CheckOutput) []string {
	messages := make([]string, len(output.Findings))
	for i, finding := range output.Findings {
		messages[i] = fmt.Sprintf("%d:%d %s", finding.Line, finding.Column, finding.Message)
	}

	return messages
}

func TestTheToolCheckReadsTheUnsavedTextAndItsNewAlias(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)
	unsaved := strings.NewReplacer("alias: own", "alias: renamed", "forge://own", "forge://renamed").
		Replace(projectWithOwnEngine + oneStage + "    spec:\n      tag: x\n")

	require.Empty(t, check(t, CheckInput{CWD: dir}).Findings)
	require.Equal(t, []string{`17:7 the key "tag" is unknown, the keys are tags, write tags`},
		messagesOf(check(t, CheckInput{CWD: dir, Text: &unsaved})))
}

func TestTheToolCheckNamesAMistakeInEveryStateOfATextThatSomebodyWrites(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage)

	for text, message := range map[string]string{
		"name: [": "1:1 yaml",
		"name: small\nartifactStorePath: x\nplanted: 1\n":             `3:1 the key "planted" is unknown`,
		"name: small\nartifactStorePath: x\nbuild: 5\n":               `3:8 the value 5 is no array`,
		"name: small\nartifactStorePath: x\nengines:\n  - alias: a\n": "1:1 ",
		projectWithOwnEngine + "  - name: a\n    runner: alias://b\n": "engine alias not found: b",
	} {
		got := messagesOf(check(t, CheckInput{CWD: dir, Text: &text}))
		require.NotEmpty(t, got, text)
		require.Contains(t, got[0], message)
	}
}

func TestTheToolCheckChecksOnlyTheStructureInADeniedRepository(t *testing.T) {
	dir, _ := projectWithStages(t, oneStage+"    spec:\n      tag: x\n    planted: 1\n")
	config := t.TempDir()
	require.NoError(t, allowlisttest.WriteConfig(config, "example.com"))
	t.Setenv("XDG_CONFIG_HOME", config)

	output := check(t, CheckInput{CWD: dir})
	require.Len(t, output.Findings, 1)
	require.Contains(t, output.Findings[0].Message, "planted")
	require.Len(t, output.Warnings, 1)
	require.Contains(t, output.Warnings[0], "forge checks no spec of an engine here")
}
