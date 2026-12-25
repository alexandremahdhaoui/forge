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

package documentcontroller_test

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

type expectation struct {
	Name    string   `yaml:"name"`
	Schemas string   `yaml:"schemas"`
	Text    string   `yaml:"text"`
	Want    []string `yaml:"want"`
}

func expectations(t *testing.T, name string) []expectation {
	t.Helper()

	content, err := os.ReadFile("testdata/" + name)
	require.NoError(t, err)

	var read []expectation
	require.NoError(t, yaml.Unmarshal(content, &read))
	require.NotEmpty(t, read)

	return read
}

func document(schemas string) *documenttypes.Document {
	lines := strings.Split(strings.Trim(schemas, "\n"), "\n")
	return documentcontroller.ReadDocument("api.yaml", "openapi: 3.0.3\ncomponents:\n  schemas:\n    "+strings.Join(lines, "\n    ")+"\n")
}

func check(t *testing.T, schemas, text string) []string {
	t.Helper()
	read := document(schemas)
	require.Empty(t, read.Findings)

	return written(documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: text, Document: read, Schema: "File"}}, nil))
}

func written(findings []documenttypes.Finding) []string {
	var lines []string
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("%s:%d:%d-%d %s %s: %s", f.Path, f.Line, f.Column, f.EndColumn, f.Rule, f.Field, f.Message))
	}

	return lines
}

func TestCheck(t *testing.T) {
	for _, test := range expectations(t, "findings.yaml") {
		t.Run(test.Name, func(t *testing.T) {
			assert.Equal(t, test.Want, check(t, test.Schemas, test.Text))
		})
	}
}

func TestASyntaxErrorIsTheOnlyFindingOfItsFile(t *testing.T) {
	read := document("File:\n  type: object")

	for name, text := range map[string]string{
		"a list without an end":          "a: 1\nb: { c: [ }\n",
		"an anchor that contains itself": "a: 1\nb: &x\n  c: *x\n",
		"an alias without an anchor":     "a: 1\nb: *x\n",
		"aliases that copy a lot":        manyAliases(),
	} {
		t.Run(name, func(t *testing.T) {
			findings := documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: text, Document: read, Schema: "File"}}, nil)

			require.Len(t, findings, 1)
			assert.Equal(t, documenttypes.RuleSyntax, findings[0].Rule)
			assert.Equal(t, "f.yaml", findings[0].Path)
		})
	}
}

func manyAliases() string {
	text := "a0: &a0 x\n"

	for level := 1; level <= 40; level++ {
		text += fmt.Sprintf("a%d: &a%d\n  - *a%d\n  - *a%d\n", level, level, level-1, level-1)
	}

	return text
}

func TestDecodeRefusesAliasesThatCopyALot(t *testing.T) {
	var got any
	require.ErrorContains(t, documentcontroller.Decode("f.yaml", manyAliases(), &got), "the aliases of the file copy more than 100000 values")
}

const fileWithAnEngine = `
File:
  type: object
  properties:
    engine:
      type: string
      format: engine
    spec:
      type: object
      x-spec-of: engine
`

const engineWithOneKey = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
      required:
        - %[1]s
      properties:
        %[1]s:
          type: string
`

func TestTheAddressOfAnEngineNamesTheDocumentOfItsSettings(t *testing.T) {
	forge := document(fileWithAnEngine)
	engine := documentcontroller.ReadDocument("forge://a", fmt.Sprintf(engineWithOneKey, "b"))
	broken := documentcontroller.ReadDocument("forge://broken", "openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      not: {}\n")
	documents := func(address string) (*documenttypes.Document, error) {
		switch address {
		case "forge://a":
			return engine, nil
		case "forge://broken":
			return broken, nil
		case "forge://empty":
			return document("Other:\n  type: object"), nil
		}

		return nil, errors.New(address + " is not on your allow list")
	}

	for name, test := range map[string]struct{ address, want string }{
		"settings":           {"forge://a", `f.yaml:3:6-7 wrong-type spec.b: the value 1 is no string, write a text, in quotes when it looks like a number`},
		"unknown address":    {"forge://b", `f.yaml:1:9-18 unknown-engine engine: forge://b is not on your allow list`},
		"no schema Spec":     {"forge://empty", `f.yaml:1:9-22 unknown-engine engine: the document of the engine "forge://empty" has no schema Spec`},
		"document of engine": {"forge://broken", `forge://broken:5:7-10 document components.schemas.Spec.not: no reader checks the word "not", remove not`},
	} {
		t.Run(name, func(t *testing.T) {
			text := "engine: " + test.address + "\nspec:\n  b: 1\n"
			findings := documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: text, Document: forge, Schema: "File"}}, documents)
			assert.Equal(t, []string{test.want}, written(findings))
		})
	}
}

func TestSettingsWithAnAliasAreCheckedForEachEngine(t *testing.T) {
	list := document(strings.Replace(fileWithAnEngine, "File:", "Entry:", 1) + "File:\n  type: array\n  items:\n    $ref: '#/components/schemas/Entry'")
	documents := func(address string) (*documenttypes.Document, error) {
		return documentcontroller.ReadDocument(address, fmt.Sprintf(engineWithOneKey, strings.TrimPrefix(address, "forge://"))), nil
	}

	text := "- engine: forge://a\n  spec: &settings\n    a: x\n- engine: forge://b\n  spec: *settings\n"
	findings := documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: text, Document: list, Schema: "File"}}, documents)

	assert.Equal(t, []string{
		`f.yaml:3:5-6 unknown-key [1].spec.a: the key "a" is unknown, the keys are b`,
		`f.yaml:5:3-7 missing-key [1].spec.b: the key "b" is missing, add b`,
	}, written(findings))
}

func TestWithoutDocumentsTheSettingsOfAnEngineAreFree(t *testing.T) {
	assert.Empty(t, check(t, fileWithAnEngine, "engine: forge://a\nspec:\n  b: 1\n"))
}

func TestReadDocumentRefusesWhatNoReaderChecks(t *testing.T) {
	for _, test := range expectations(t, "refused_documents.yaml") {
		t.Run(test.Name, func(t *testing.T) {
			assert.Equal(t, test.Want, written(documentcontroller.ReadDocument("api.yaml", test.Text).Findings))
		})
	}
}

func TestReadDocumentReadsTheOperations(t *testing.T) {
	read := documentcontroller.ReadDocument("api.yaml", `openapi: 3.0.3
paths:
  /b:
    parameters: []
    post:
      operationId: createB
    get: {}
  /a:
    delete:
      operationId: deleteA
`)

	assert.Empty(t, read.Findings)
	assert.Equal(t, []documenttypes.Operation{{Method: "DELETE", Path: "/a", ID: "deleteA"}, {Method: "GET", Path: "/b"}, {Method: "POST", Path: "/b", ID: "createB"}}, read.Operations)
}

func TestCheckValueNamesTheFieldOfEachFinding(t *testing.T) {
	read := document(`
File:
  type: object
  required:
    - command
  properties:
    command:
      type: string
    args:
      type: array
      items:
        type: string
`)

	assert.Empty(t, documentcontroller.CheckValue(read, "File", map[string]any{"command": "go", "args": []string{"a"}}))

	findings := documentcontroller.CheckValue(read, "File", map[string]any{"args": []any{"a", 5}})
	require.Len(t, findings, 2)
	assert.ElementsMatch(t, []string{"args[1]", "command"}, []string{findings[0].Field, findings[1].Field})
	assert.Len(t, documentcontroller.CheckValue(read, "File", nil), 1)
}
