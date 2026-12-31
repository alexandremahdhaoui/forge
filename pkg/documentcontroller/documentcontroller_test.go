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

func TestASyntaxErrorNamesTheLineOfTheMistake(t *testing.T) {
	const (
		noKey    = "did not find expected key"
		noDash   = "did not find expected '-' indicator"
		openList = "did not find expected ',' or ']'"
		openMap  = "did not find expected ',' or '}'"
		noEnd    = "found unexpected end of stream"
		noValue  = "mapping values are not allowed in this context"
	)

	for name, test := range map[string]struct {
		text, message string
		line          int
	}{
		"a key with too few blanks in an object":   {"a:\n  b: 1\n c: 2\nd: 3\n", noKey, 3},
		"a key with too few blanks far below":      {"a:\n  b: 1\n  c: 2\n  d: 3\n e: 4\nf: 5\n", noKey, 5},
		"a key with too few blanks in a list":      {"jobs:\n  - name: a\n   run: x\n", noDash, 3},
		"a list without an end":                    {"a: 1\nb: 2\nc: [1, 2\nd: 3\n", openList, 3},
		"a list without an end below another list": {"a: [\n  1\n]\nb: 2\nc: [1\nd: 2\n", openList, 5},
		"a list without an end right below a list": {"a: [\n  1\n]\nc: [1\nd0: 2\nd1: 2\n", openList, 4},
		"a list without an end below many values":  {"a0: {b: [\n  1\n  ], c: 2}\na1: {b: [\n  1\n  ], c: 2}\na2: \"x\n  y\"\na3: [\n  1,\n  2\n]\na4: |\n  t\n  u\na5: {b: [\n  1\n  ], c: 2}\nz: [1\n  2: [\n", openList, 19},
		"an object without a comma":                {"{a: 1,\nb: 2\nc: 3\nd: 4\n", openMap, 2},
		"a text without an end":                    {"a: 1\nb: \"x\nc: 2\n", noEnd, 2},
		"a second colon":                           {"a: 1\nb: c: d\n", noValue, 2},
		"a second document":                        {"a: 1\n---\nb: 1\n  c: 2\n", noValue, 4},
		"an alias without an anchor":               {"a: 1\nb: 2\nc: *x\nd: 3\n", "unknown anchor 'x' referenced", 3},
		"a byte that is not valid UTF-8":           {"a: 1\nb: 2\n# \xff\nc: 3\n", "invalid leading UTF-8 octet", 3},
		"no line break at the end":                 {"a:\n  b: 1\n c: 2", noKey, 3},
	} {
		for ending, breaks := range map[string]string{"line feeds": "\n", "both characters": "\r\n", "carriage returns": "\r"} {
			t.Run(name+" with "+ending, func(t *testing.T) {
				err := documentcontroller.Decode("f.yaml", strings.ReplaceAll(test.text, "\n", breaks), new(any))

				refusal, isRefusal := errors.AsType[*documentcontroller.Refusal](err)
				require.True(t, isRefusal, "%v", err)
				require.Len(t, refusal.Findings, 1)
				assert.Equal(t, test.line, refusal.Findings[0].Line)
				assert.Contains(t, refusal.Findings[0].Message, test.message)

				if strings.Contains(refusal.Findings[0].Message, "line ") {
					assert.Contains(t, refusal.Findings[0].Message, fmt.Sprintf("line %d: ", test.line))
				}
			})
		}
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
	require.ErrorContains(t, documentcontroller.Decode("f.yaml", manyAliases(), &got), "the aliases in this file expand to more than 100000 values")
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
		"settings":           {"forge://a", `f.yaml:3:6-7 wrong-type spec.b: expected a string but found 1, add quotes: "1"`},
		"unknown address":    {"forge://b", `f.yaml:1:9-18 unknown-engine engine: forge://b is not on your allow list`},
		"no schema Spec":     {"forge://empty", `f.yaml:1:9-22 unknown-engine engine: the document of engine "forge://empty" has no schema "Spec"`},
		"document of engine": {"forge://broken", `forge://broken:5:7-10 document components.schemas.Spec.not: unsupported keyword "not"`},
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
		`f.yaml:3:5-6 unknown-key [1].spec.a: unknown key "a", expected b`,
		`f.yaml:5:3-7 missing-key [1].spec.b: missing required key "b"`,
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
