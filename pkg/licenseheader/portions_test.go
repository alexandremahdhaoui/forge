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

package licenseheader

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	someNotice    = "Portions Copyright (c) 2020 Someone, MIT, see NOTICE"
	anotherNotice = "Portions Copyright (c) 2021 Another, BSD"
)

func addPortions(t *testing.T, root string, portions ...Portion) (AddResult, error) {
	t.Helper()
	return AddToRepository(t.Context(), root, testHolder, nil, portions, testYear)
}

func lintPortions(t *testing.T, root string, portions ...Portion) LintResult {
	t.Helper()

	result, err := LintRepository(t.Context(), root, nil, portions)
	require.NoError(t, err)

	return result
}

func TestAListedFileGetsTheHeaderAndTheLineAndASecondRunChangesNothing(t *testing.T) {
	spdx := "// SPDX-License-Identifier: Apache-2.0\n// Copyright 2024 " + testHolder + "\n"
	root := newLicensedRepository(t, map[string]string{
		"a.go":        "package a\n",
		"b.css":       "a {}\n",
		"c.sh":        "#!/bin/sh\r\nset -eu\r\n",
		"licensed.go": slashNotice + "\npackage a\n",
		"spdx.go":     spdx + "\npackage a\n",
		"line.go":     "// " + someNotice + "\n\npackage a\n",
		"other.go":    "package a\n",
	})
	portion := Portion{Notice: someNotice, Files: []string{"*.css", "a.go", "c.sh", "licensed.go", "line.go", "spdx.go"}}

	before := lintPortions(t, root, portion).Problems
	assert.Contains(t, before, "licensed.go stands in portions, but its header has no line \""+someNotice+"\". Run: "+RepairCommand)

	result, err := addPortions(t, root, portion)
	require.NoError(t, err)
	assert.Len(t, result.Added, 7)

	files := readTree(t, root)
	line := "//\n// " + someNotice + "\n"
	assert.Equal(t, slashNotice+line+"\npackage a\n", files["a.go"])
	assert.Equal(t, slashNotice+line+"\npackage a\n", files["licensed.go"])
	assert.Equal(t, spdx+line+"\npackage a\n", files["spdx.go"])
	assert.Equal(t, slashNotice+"\n// "+someNotice+"\n\npackage a\n", files["line.go"])
	assert.Equal(t, slashNotice+"\npackage a\n", files["other.go"])
	assert.Contains(t, files["b.css"], " * limitations under the License.\n *\n * "+someNotice+"\n */\n\na {}\n")
	assert.Contains(t, files["c.sh"], "# limitations under the License.\r\n#\r\n# "+someNotice+"\r\n\r\nset -eu\r\n")

	linted := lintPortions(t, root, portion)
	assert.Empty(t, linted.Problems)
	assert.Empty(t, linted.Notes)

	second, err := addPortions(t, root, portion)
	require.NoError(t, err)
	assert.Empty(t, second.Added)
	assert.Equal(t, files, readTree(t, root))
}

func TestAFileCanCarryTheLinesOfTwoHolders(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{"a.go": "package a\n"})
	portions := []Portion{{Notice: someNotice, Files: []string{"a.go"}}, {Notice: anotherNotice, Files: []string{"a.go"}}}

	_, err := addPortions(t, root, portions...)
	require.NoError(t, err)
	assert.Equal(t, slashNotice+"//\n// "+someNotice+"\n// "+anotherNotice+"\n\npackage a\n", readTree(t, root)["a.go"])
	assert.Empty(t, lintPortions(t, root, portions...).Problems)
}

func TestALineInAFileThatIsNotListedIsAProblem(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"a.go": slashNotice + "//\n// " + someNotice + "\n\npackage a\n",
		"b.go": slashNotice + "//\n// Contains work of Someone\n\npackage a\n",
		"c.go": slashNotice + "//\n// Contains work of Someone\n\npackage a\n",
	})

	assert.Equal(t, []string{
		"a.go carries the line \"" + someNotice + "\", but portions does not list the file with this line",
	}, lintPortions(t, root).Problems)

	assert.Equal(t, []string{
		"a.go carries the line \"" + someNotice + "\", but portions does not list the file with this line",
		"b.go carries the line \"Contains work of Someone\", but portions does not list the file with this line",
	}, lintPortions(t, root, Portion{Notice: "Contains work of Someone", Files: []string{"c.go"}}).Problems)
}

func TestAListedFileThatCannotCarryTheLineIsAProblem(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"a.go":              "package a\n",
		"data.json":         "{}\n",
		"zz_generated.a.go": "package a\n",
		"foreign.go":        "// Copyright 2020 Another\npackage a\n",
		"block.css":         "/* Copyright 2026 " + testHolder + "\n * SPDX-License-Identifier: Apache-2.0 */\na {}\n",
	})
	portion := Portion{Notice: someNotice, Files: []string{"*.go", "data.json", "block.css"}}

	result, err := addPortions(t, root, portion)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, result.Added)

	problems := strings.Join(lintPortions(t, root, portion).Problems, "\n")
	assert.Contains(t, problems, "data.json stands in portions, but a file of this kind gets no header: .json")
	assert.Contains(t, problems, "zz_generated.a.go stands in portions, but a file of this kind gets no header: generated files")
	assert.Contains(t, problems, "foreign.go holds the foreign mark \"Copyright 2020 Another\"")
	assert.Contains(t, problems, "block.css stands in portions, but its header has no line \""+someNotice+"\". Run: "+RepairCommand)
	assert.Contains(t, strings.Join(result.Notes, "\n"), "block.css needs the line \""+someNotice+"\" in its header, write the line by hand")
}

func TestAPortionThatCannotApplyIsRefused(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{"a.go": "package a\n", "b.go": "package a\n"})

	first := Portion{Notice: someNotice, Files: []string{"a.go"}}
	spaced := strings.ReplaceAll(someNotice, " ", "  ")

	for message, portions := range map[string][]Portion{
		`portions[0].files: the entry "c.go" matches no file of the repository`:                  {{Notice: someNotice, Files: []string{"a.go", "c.go"}}},
		`portions[1].files is empty: list the files that carry the line "` + anotherNotice + `"`: {first, {Notice: anotherNotice}},
		`portions[1].notice is empty: write the line that names the author`:                      {first, {Files: []string{"a.go"}}},
		`portions[0].notice "a */ b" cannot stand in a comment`:                                  {{Notice: "a */ b", Files: []string{"a.go"}}},
		`portions[0].files: b.go stands in exclude too`:                                          {{Notice: someNotice, Files: []string{"b.go"}}},
		`portions[1].files: the entry "*a.go" gives a.go the line "` + someNotice + `" again`:    {first, {Notice: spaced, Files: []string{"*a.go"}}},
		`portions[0].files: the entry "a.*" gives a.go the line "` + someNotice + `" again`:      {{Notice: someNotice, Files: []string{"a.go", "a.*"}}},
	} {
		_, err := LintRepository(t.Context(), root, []string{"b.go"}, portions)
		require.ErrorContains(t, err, message)

		_, err = AddToRepository(t.Context(), root, testHolder, []string{"b.go"}, portions, testYear)
		require.ErrorContains(t, err, message)
	}
}
