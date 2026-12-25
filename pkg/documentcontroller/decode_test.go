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

	require.ErrorContains(t, documentcontroller.Decode("f.yaml", "a: x\n", &got), "reading the text into *struct { A int }")
	require.ErrorContains(t, documentcontroller.Decode("f.yaml", "a: [\n", &got), "did not find expected node content")
	require.NoError(t, documentcontroller.Decode("f.yaml", "", &got))
}

func TestRefuseFileAddsTheRepairOfAKeyThatTheFileLost(t *testing.T) {
	file := documenttypes.Source{
		Path: "dir/f.yaml", Schema: "File", Text: "a:\n  - { old: 1, new: 1 }\n",
		Document: document("File: { type: object, properties: { a: { type: array, items: { type: object, properties: { new: { type: integer } } } } } }"),
	}

	require.EqualError(t, documentcontroller.RefuseFile(file, map[string]string{"a[].old": "write new"}, nil),
		`dir/f.yaml:2:7: the key "old" is unknown, the keys are new. f.yaml lost this key, write new`)

	file.Text = "a: [{ new: 1 }]\n"
	require.NoError(t, documentcontroller.RefuseFile(file, nil, nil))
}
