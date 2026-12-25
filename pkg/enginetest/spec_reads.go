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

package enginetest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testTheReadsOfTheSpec(t *testing.T, engine Engine) {
	t.Helper()

	sources, err := filepath.Glob(filepath.Join(engine.SourcePath, "*.go"))
	require.NoError(t, err)

	for _, source := range sources {
		if name := filepath.Base(source); strings.HasPrefix(name, "zz_generated") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		text, err := os.ReadFile(source)
		require.NoError(t, err)

		for _, place := range rawSpecReads(t, source, string(text)) {
			assert.Fail(t, "an engine reads the raw spec", "%s: read the parameter of the type *Spec, a key that the schema does not name is refused before the engine starts", place)
		}
	}
}

func rawSpecReads(t *testing.T, path, text string) []token.Position {
	t.Helper()

	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, text, parser.SkipObjectResolution)
	require.NoError(t, err)

	var places []token.Position

	for _, declaration := range file.Decls {
		var inputs []string

		harmless := map[ast.Expr]bool{}

		ast.Inspect(declaration, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.FuncType:
				for _, parameter := range node.Params.List {
					for _, name := range parameter.Names {
						harmless[name] = true

						if name.Name != "_" && isInputOfAnEngine(parameter.Type) {
							inputs = append(inputs, name.Name)
						}
					}
				}
			case *ast.CallExpr:
				for _, argument := range node.Args {
					harmless[argument] = true
				}
			case *ast.KeyValueExpr:
				harmless[node.Key] = true
			case *ast.SelectorExpr:
				harmless[node.X] = node.Sel.Name != "Spec"
				harmless[node.Sel] = true
			case *ast.Ident:
				if slices.Contains(inputs, node.Name) && !harmless[node] {
					places = append(places, files.Position(node.Pos()))
				}
			}

			return true
		})
	}

	return places
}

func isInputOfAnEngine(parameter ast.Expr) bool {
	if pointer, ok := parameter.(*ast.StarExpr); ok {
		parameter = pointer.X
	}

	written, ok := parameter.(*ast.SelectorExpr)

	return ok && strings.HasSuffix(written.Sel.Name, "Input")
}
