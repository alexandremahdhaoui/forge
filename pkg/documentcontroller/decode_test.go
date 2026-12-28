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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func TestDecodeReadsEveryValueWithTheTypeThatTheCheckSees(t *testing.T) {
	var got map[string]any
	require.NoError(t, documentcontroller.Decode("f.yaml", `
texts:
  - "yes"
  - yEs
  - 2026-12-24
  - "1_000"
  - "1"
  - ''
  - !!str 5
numbers:
  - 007
  - 0o17
  - 0x1F
  - .5
  - 1e3
  - -2
  - !!int "5"
  - !!float 0x10
others:
  - true
  - FALSE
  - ~
  - null
again: &a
  1: b
alias: *a
`, &got))

	require.Equal(t, map[string]any{
		"texts":   []any{"yes", "yEs", "2026-12-24", "1_000", "1", "", "5"},
		"numbers": []any{7.0, 15.0, 31.0, 0.5, 1000.0, -2.0, 5.0, 16.0},
		"others":  []any{true, false, nil, nil},
		"again":   map[string]any{"1": "b"},
		"alias":   map[string]any{"1": "b"},
	}, got)
}

func TestDecodeNamesTheTargetThatDoesNotFit(t *testing.T) {
	var got struct{ A int }

	for name, decode := range map[string]func(path, text string, into any) error{
		"Decode": documentcontroller.Decode, "DecodeStrict": documentcontroller.DecodeStrict,
	} {
		require.ErrorContains(t, decode("f.yaml", "A: x\n", &got), "reading the text into *struct { A int }", name)
		require.ErrorContains(t, decode("f.yaml", "A: [\n", &got), "did not find expected node content", name)
		require.NoError(t, decode("f.yaml", "", &got), name)
	}
}

func TestDecodeStrictRefusesAKeyThatTheTargetDoesNotName(t *testing.T) {
	type entry struct {
		Path string `json:"path"`
	}

	for name, tc := range map[string]struct{ text, want string }{
		"a capital letter":           {"name: x\nName: b\n", `f.yaml:2:1: unknown key "Name"`},
		"only a capital letter":      {"NAME: x\n", `f.yaml:1:1: unknown key "NAME"`},
		"a foreign key":              {"name: x\nother: b\n", `f.yaml:2:1: unknown key "other"`},
		"a key in a list":            {"list:\n  - path: a\n  - Path: b\n", `f.yaml:3:5: unknown key "Path"`},
		"a key in a map":             {"map:\n  1:\n    pathh: a\n", `f.yaml:3:5: unknown key "pathh"`},
		"a key with a slash":         {"map:\n  a/b~c:\n    x/y: a\n", `f.yaml:3:5: unknown key "x/y"`},
		"a second document":          {"name: x\n---\nname: b\n", "f.yaml:3:1: the file holds 2 documents, keep only one"},
		"a second document of a map": {"name: x\n---\nlist:\n  - path: b\n", "f.yaml:3:1: the file holds 2 documents, keep only one"},
	} {
		t.Run(name, func(t *testing.T) {
			var got struct {
				Name string           `json:"name"`
				List []entry          `json:"list"`
				Map  map[string]entry `json:"map"`
			}

			require.EqualError(t, documentcontroller.DecodeStrict("f.yaml", tc.text, &got), tc.want)
		})
	}
}

func TestDecodeStrictReadsAFileWithOneDocumentAndItsMarks(t *testing.T) {
	var got struct {
		Name string `json:"name"`
	}

	require.NoError(t, documentcontroller.DecodeStrict("f.yaml", "---\nname: x\n...\n---\n# nothing\n", &got))
	require.Equal(t, "x", got.Name)
}

func TestRefuseFileAddsTheRepairOfAKeyThatTheFileLost(t *testing.T) {
	file := documenttypes.Source{
		Path: "dir/f.yaml", Schema: "File", Text: "a:\n  - { old: 1, new: 1 }\n",
		Document: document("File: { type: object, properties: { a: { type: array, items: { type: object, properties: { new: { type: integer } } } } } }"),
	}

	require.EqualError(t, documentcontroller.RefuseFile(file, map[string]string{"a[].old": "write new"}, nil),
		`dir/f.yaml:2:7: the key "old" was removed from f.yaml, write new`)

	file.Text = "a: [{ new: 1 }]\n"
	require.NoError(t, documentcontroller.RefuseFile(file, nil, nil))

	file.Text = "a: [{ new: 1 }]\n---\na: [{ new: 2 }]\n"
	require.EqualError(t, documentcontroller.RefuseFile(file, nil, nil), "dir/f.yaml:3:1: the file holds 2 documents, keep only one")
}
