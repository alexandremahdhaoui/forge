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

package workdir

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func linkedDirectory(t *testing.T) (foreign, own, link string) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	foreign, own = filepath.Join(root, "foreign"), filepath.Join(root, "own")
	link = filepath.Join(foreign, "docs")

	require.NoError(t, os.Mkdir(foreign, 0o755))
	require.NoError(t, os.Mkdir(own, 0o755))
	require.NoError(t, os.Symlink("../own", link))
	require.NoError(t, os.WriteFile(filepath.Join(foreign, "mark"), nil, 0o644))

	return foreign, own, link
}

func TestADirectoryNeverKeepsASymbolicLinkInItsPath(t *testing.T) {
	foreign, own, link := linkedDirectory(t)

	named, err := Resolve(link)
	require.NoError(t, err)
	assert.Equal(t, own, named.Path())

	_, found := named.NearestAbove(Holds("mark"))
	assert.False(t, found, "the search climbs from the target of the link")

	t.Chdir(link)
	t.Setenv("PWD", link)

	current, err := Current()
	require.NoError(t, err)
	assert.Equal(t, own, current.Path())

	above, err := Resolve("..")
	require.NoError(t, err)
	assert.Equal(t, filepath.Dir(own), above.Path())

	other, err := Resolve(foreign)
	require.NoError(t, err)

	nearest, found := other.NearestAbove(Holds("mark"))
	assert.True(t, found)
	assert.Equal(t, foreign, nearest.Path())
}

func TestAChildProgramSeesTheEnteredDirectoryWithoutTheLink(t *testing.T) {
	_, own, link := linkedDirectory(t)
	t.Chdir(link)
	t.Setenv("PWD", link)

	current, err := Current()
	require.NoError(t, err)
	require.NoError(t, current.Enter())

	output, err := exec.Command("/bin/sh", "-c", "pwd -L").Output()
	require.NoError(t, err)
	assert.Equal(t, own+"\n", string(output))
}

func TestADirectoryThatDoesNotExistIsRefusedByName(t *testing.T) {
	_, err := Resolve("/no/such/directory")
	assert.ErrorContains(t, err, `resolving the directory "/no/such/directory"`)
}

func TestOnlyThisPackageAsksForTheWorkingDirectoryOrChangesIt(t *testing.T) {
	asksOnItsOwn := map[string]string{
		"internal/testutil/helpers.go": "a helper of the tests",
	}

	for _, tree := range []string{"../../cmd/forge", "../../cmd/testenv", "../../internal", "../../pkg"} {
		require.NoError(t, filepath.WalkDir(tree, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}

			name := strings.TrimPrefix(filepath.ToSlash(path), "../../")
			if strings.HasPrefix(name, "internal/workdir/") || asksOnItsOwn[name] != "" {
				return nil
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}

			ast.Inspect(file, func(node ast.Node) bool {
				selected, ok := node.(*ast.SelectorExpr)
				if !ok {
					return true
				}

				if from, ok := selected.X.(*ast.Ident); ok && from.Name == "os" && (selected.Sel.Name == "Getwd" || selected.Sel.Name == "Chdir") {
					t.Errorf("%s calls os.%s, and the answer can contain a symbolic link of a stranger, use the package workdir", name, selected.Sel.Name)
				}

				return true
			})

			return nil
		}))
	}
}
