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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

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
	lines := []string{}
	for _, f := range findings {
		lines = append(lines, fmt.Sprintf("%s:%d:%d-%d %s %s: %s", f.Path, f.Line, f.Column, f.EndColumn, f.Rule, f.Field, f.Message))
	}

	return lines
}

func TestCheck(t *testing.T) {
	for _, test := range []struct {
		name, schemas, text string
		want                []string
	}{
		{
			name:    "a wrong key in a list names its field and the nearest key",
			schemas: "File: { type: object, properties: { images: { type: array, items: { type: object, properties: { name: { type: string } } } } } }",
			text:    "images:\n  - { name: a }\n  - { nam: b }\n",
			want:    []string{`f.yaml:3:7-10 unknown-key images[1].nam: the key "nam" is unknown, the keys are name, write name`},
		},
		{
			name:    "a wrong key that is far from every key gets no repair",
			schemas: "File: { type: object, properties: { ab: { type: string } } }",
			text:    "cd: x\n",
			want:    []string{`f.yaml:1:1-3 unknown-key cd: the key "cd" is unknown, the keys are ab`},
		},
		{
			name:    "an object that declares nothing refuses every key",
			schemas: "File: { type: object }",
			text:    "a: 1\n",
			want:    []string{`f.yaml:1:1-2 unknown-key a: the key "a" is unknown, no key is allowed here, remove a`},
		},
		{
			name:    "free keys accept every value when the schema says true",
			schemas: "File: { type: object, additionalProperties: true }",
			text:    "a: { b: [1, x] }\n",
		},
		{
			name:    "a missing key of a list entry marks the first word of the entry",
			schemas: "File: { type: array, items: { type: object, required: [b], properties: { a: { type: integer }, b: { type: integer } } } }",
			text:    "- a: 1\n",
			want:    []string{`f.yaml:1:3-4 missing-key [0].b: the key "b" is missing, add b`},
		},
		{
			name:    "the value of a duplicate key is checked too",
			schemas: "File: { type: object, additionalProperties: { type: integer } }",
			text:    "a: 1\na: b\n",
			want: []string{
				`f.yaml:2:1-2 duplicate-key a: the key "a" stands twice, remove one of them`,
				`f.yaml:2:4-5 wrong-type a: the value b is no integer, write a number without quotes, such as 1`,
			},
		},
		{
			name:    "one anchor with two aliases gives one finding",
			schemas: "File: { type: object, additionalProperties: { type: object, properties: { a: { type: integer } } } }",
			text:    "x: &base { b: 1 }\ny: *base\nz: *base\n",
			want:    []string{`f.yaml:1:12-13 unknown-key x.b: the key "b" is unknown, the keys are a`},
		},
		{
			name:    "a value with an anchor is marked without its anchor",
			schemas: "File: { type: object, properties: { a: { type: string } } }",
			text:    "a: &x 5\n",
			want:    []string{`f.yaml:1:7-8 wrong-type a: the value 5 is no string, write a text, in quotes when it looks like a number`},
		},
		{
			name:    "a decimal text is no integer and an octal text is one",
			schemas: "File: { type: array, items: { type: integer, maximum: 9 } }",
			text:    "- 1.0\n- 0o7\n- 0x10\n",
			want: []string{
				`f.yaml:1:3-6 wrong-type [0]: the value 1.0 is no integer, write a number without quotes, such as 1`,
				`f.yaml:3:3-7 bounds [2]: the value 0x10 is too large, the largest value is 9, write 9 or less`,
			},
		},
		{
			name:    "a choice beside keys takes the keys of both sides",
			schemas: "File: { type: object, properties: { name: { type: string } }, oneOf: [{ $ref: '#/components/schemas/A' }, { $ref: '#/components/schemas/B' }], discriminator: { propertyName: kind } }\nA: { type: object, properties: { kind: { type: string }, a: { type: string } } }\nB: { type: object, properties: { kind: { type: string }, b: { type: string } } }",
			text:    "name: x\nkind: B\na: z\n",
			want:    []string{`f.yaml:3:1-2 unknown-key a: the key "a" is unknown, the keys are b, kind, name`},
		},
		{
			name:    "a key in two parts of allOf fits both parts",
			schemas: "File: { allOf: [{ type: object, properties: { a: { type: string } } }, { type: object, properties: { a: { enum: [x, y] } } }] }",
			text:    "a: z\n",
			want:    []string{`f.yaml:1:4-5 unknown-value a: the value "z" is unknown, the values are x, y`},
		},
		{
			name:    "a word beside a reference counts",
			schemas: "File: { type: object, properties: { a: { $ref: '#/components/schemas/Name', maxLength: 1 } } }\nName: { type: string }",
			text:    "a: xy\n",
			want:    []string{`f.yaml:1:4-6 bounds a: the text has 2 characters, write at most 1 character`},
		},
		{
			name:    "an empty value fits a nullable schema only",
			schemas: "File: { type: object, properties: { a: { type: string, nullable: true }, b: { type: string } } }",
			text:    "a:\nb:\n",
			want:    []string{`f.yaml:2:1-2 wrong-type b: the value is no string, write a text, in quotes when it looks like a number`},
		},
		{
			name:    "a type with null accepts an empty value and still checks its type",
			schemas: "File: { type: object, properties: { a: { type: [string, 'null'] }, b: { type: ['null', string] } } }",
			text:    "a:\nb: 5\n",
			want:    []string{`f.yaml:2:4-5 wrong-type b: the value 5 is no string, write a text, in quotes when it looks like a number`},
		},
		{
			name:    "a choice without a kind keeps only the names of the chosen schema",
			schemas: "File: { type: object, properties: { a: { oneOf: [{ type: string, x-defines: port }, { type: integer }] }, b: { type: string, x-refers: port } } }",
			text:    "a: 5\nb: \"5\"\n",
			want:    []string{`f.yaml:2:4-7 unknown-name b: the port "5" is unknown, no port is defined`},
		},
		{
			name:    "a choice without a kind prefers the schema whose type fits",
			schemas: "File: { type: object, properties: { a: { oneOf: [{ type: integer }, { type: object, properties: { b: { type: integer }, c: { type: integer } } }] } } }",
			text:    "a: { b: x, c: y }\n",
			want: []string{
				`f.yaml:1:9-10 wrong-type a.b: the value x is no integer, write a number without quotes, such as 1`,
				`f.yaml:1:15-16 wrong-type a.c: the value y is no integer, write a number without quotes, such as 1`,
			},
		},
		{
			name:    "a line break in a word is written as two characters",
			schemas: "File: { type: object, properties: { a: { enum: [x] } } }",
			text:    "a: \"y\\nz\"\n",
			want:    []string{`f.yaml:1:4-10 unknown-value a: the value "y\nz" is unknown, the values are x`},
		},
		{
			name:    "a bound is written in its shortest form",
			schemas: "File: { type: object, properties: { a: { type: number, maximum: 1.50 }, b: { type: integer, minimum: 1e3 } } }",
			text:    "a: 2\nb: 1\n",
			want: []string{
				`f.yaml:1:4-5 bounds a: the value 2 is too large, the largest value is 1.5, write 1.5 or less`,
				`f.yaml:2:4-5 bounds b: the value 1 is too small, the smallest value is 1000, write 1000 or more`,
			},
		},
		{
			name:    "a key that is a list is no text",
			schemas: "File: { type: object, additionalProperties: { type: integer } }",
			text:    "? [a, b]\n: x\n",
			want:    []string{`f.yaml:1:4-5 wrong-type : the value is no string, write a text, in quotes when it looks like a number`},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.want == nil {
				test.want = []string{}
			}

			assert.Equal(t, test.want, check(t, test.schemas, test.text))
		})
	}
}

func TestASyntaxErrorIsTheOnlyFindingOfItsFile(t *testing.T) {
	read := document("File: { type: object }")

	for name, text := range map[string]string{
		"a list without an end":          "a: 1\nb: { c: [ }\n",
		"an anchor that contains itself": "a: 1\nb: &x { c: *x }\n",
		"an alias without an anchor":     "a: 1\nb: *x\n",
	} {
		t.Run(name, func(t *testing.T) {
			findings := documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: text, Document: read, Schema: "File"}}, nil)

			require.Len(t, findings, 1)
			assert.Equal(t, documenttypes.RuleSyntax, findings[0].Rule)
			assert.Equal(t, "f.yaml", findings[0].Path)
		})
	}
}

func TestTheAddressOfAnEngineNamesTheDocumentOfItsSettings(t *testing.T) {
	forge := document("File: { type: object, properties: { engine: { type: string, format: engine }, spec: { type: object, x-spec-of: engine } } }")
	engine := documentcontroller.ReadDocument("forge://a", "openapi: 3.0.3\ncomponents: { schemas: { Spec: { type: object, required: [b], properties: { b: { type: string } } } } }\n")
	broken := documentcontroller.ReadDocument("forge://broken", "openapi: 3.0.3\ncomponents: { schemas: { Spec: { not: {} } } }\n")
	documents := func(address string) (*documenttypes.Document, error) {
		switch address {
		case "forge://a":
			return engine, nil
		case "forge://broken":
			return broken, nil
		case "forge://empty":
			return document("Other: { type: object }"), nil
		}

		return nil, errors.New(address + " is not on your allow list")
	}

	for name, test := range map[string]struct{ text, want string }{
		"settings":           {"engine: forge://a\nspec: { b: 1 }\n", `f.yaml:2:12-13 wrong-type spec.b: the value 1 is no string, write a text, in quotes when it looks like a number`},
		"unknown address":    {"engine: forge://b\nspec: { b: 1 }\n", `f.yaml:1:9-18 unknown-engine engine: forge://b is not on your allow list`},
		"no schema Spec":     {"engine: forge://empty\nspec: { b: 1 }\n", `f.yaml:1:9-22 unknown-engine engine: the document of the engine "forge://empty" has no schema Spec`},
		"document of engine": {"engine: forge://broken\nspec: { b: 1 }\n", `forge://broken:2:34-37 document components.schemas.Spec.not: no reader checks the word "not", remove not`},
	} {
		t.Run(name, func(t *testing.T) {
			findings := documentcontroller.Check([]documenttypes.Source{{Path: "f.yaml", Text: test.text, Document: forge, Schema: "File"}}, documents)
			assert.Equal(t, []string{test.want}, written(findings))
		})
	}
}

func TestWithoutDocumentsTheSettingsOfAnEngineAreFree(t *testing.T) {
	assert.Empty(t, check(t, "File: { type: object, properties: { engine: { type: string, format: engine }, spec: { type: object, x-spec-of: engine } } }", "engine: forge://a\nspec: { b: 1 }\n"))
}

func TestReadDocumentRefusesWhatNoReaderChecks(t *testing.T) {
	for _, test := range []struct {
		name, text string
		want       []string
	}{
		{"no version", "components: { schemas: {} }\n", []string{`api.yaml:1:1-11 document openapi: the key "openapi" is missing, add openapi`}},
		{"a word with the wrong type", "openapi: 3.0.3\ncomponents: { schemas: { A: { type: object, required: a } } }\n", []string{`api.yaml:2:55-56 document components.schemas.A.required: the value a is no array, write a list, each entry starts with a dash`}},
		{"a list in place of a text", "openapi: 3.0.3\ncomponents: { schemas: { A: { type: string, pattern: [a] } } }\n", []string{`api.yaml:2:45-52 document components.schemas.A.pattern: the value is no string, write a text, in quotes when it looks like a number`}},
		{"a circle through allOf", "openapi: 3.0.3\ncomponents: { schemas: { A: { allOf: [{ $ref: '#/components/schemas/A' }] } } }\n", []string{`api.yaml:2:47-71 document components.schemas.A.allOf[0].$ref: the schema "A" refers only to itself, write its type`}},
		{"an address outside of the document", "openapi: 3.0.3\ncomponents: { schemas: { A: { $ref: 'b.yaml#/B' } } }\n", []string{`api.yaml:2:37-48 document components.schemas.A.$ref: the schema "b.yaml#/B" is unknown, the schemas are A`}},
		{"a kind that points nowhere", "openapi: 3.0.3\ncomponents: { schemas: { A: { oneOf: [{ $ref: '#/components/schemas/B' }], discriminator: { propertyName: k, mapping: { b: C } } }, B: { type: object } } }\n", []string{`api.yaml:2:124-125 document components.schemas.A.discriminator.mapping.b: the schema "C" is unknown, the schemas are A, B`}},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, written(documentcontroller.ReadDocument("api.yaml", test.text).Findings))
		})
	}
}

func TestReadDocumentReadsTheOperations(t *testing.T) {
	read := documentcontroller.ReadDocument("api.yaml", "openapi: 3.0.3\npaths:\n  /b: { parameters: [], post: { operationId: createB }, get: {} }\n  /a: { delete: { operationId: deleteA } }\n")

	assert.Empty(t, read.Findings)
	assert.Equal(t, []documenttypes.Operation{{Method: "DELETE", Path: "/a", ID: "deleteA"}, {Method: "GET", Path: "/b"}, {Method: "POST", Path: "/b", ID: "createB"}}, read.Operations)
}

func TestCheckValueNamesTheFieldOfEachFinding(t *testing.T) {
	read := document("File: { type: object, required: [command], properties: { command: { type: string }, args: { type: array, items: { type: string } } } }")

	assert.Empty(t, documentcontroller.CheckValue(read, "File", map[string]any{"command": "go", "args": []string{"a"}}))

	findings := documentcontroller.CheckValue(read, "File", map[string]any{"args": []any{"a", 5}})
	require.Len(t, findings, 2)
	assert.ElementsMatch(t, []string{"args[1]", "command"}, []string{findings[0].Field, findings[1].Field})
	assert.Len(t, documentcontroller.CheckValue(read, "File", nil), 1)
}
