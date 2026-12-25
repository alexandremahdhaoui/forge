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

func TestAnEngineReadsItsSpecOnlyThroughTheTypesOfItsSchema(t *testing.T) {
	schemas, err := filepath.Glob(filepath.Join("..", "*", "spec.openapi.yaml"))
	require.NoError(t, err)
	require.NotEmpty(t, schemas)

	for _, schema := range schemas {
		sources, err := filepath.Glob(filepath.Join(filepath.Dir(schema), "*.go"))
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
}

func TestARawReadOfASpecIsFoundAndATypedOneIsNot(t *testing.T) {
	const head = "package main\n\nfunc Build(input mcptypes.BuildInput, spec *Spec) {\n"

	for body, want := range map[string]int{
		"\t_ = input.Spec[\"dependsOn\"]\n":                             1,
		"\tread(input.Spec)\n":                                          1,
		"\t_ = forge.BuildSpec{Spec: input.Spec}\n":                     1,
		"\traw := input.Spec\n\t_ = raw\n":                              1,
		"\t_ = spec.DependsOn\n":                                        0,
		"\t_ = forge.BuildSpec{Name: input.Name, Spec: spec.ToMap()}\n": 0,
	} {
		assert.Len(t, rawSpecReads(t, "build.go", head+body+"}\n"), want, body)
	}
}

func rawSpecReads(t *testing.T, path, text string) []token.Position {
	t.Helper()

	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, text, parser.SkipObjectResolution)
	require.NoError(t, err)

	var places []token.Position

	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Body == nil {
			continue
		}

		var inputs []string

		for _, parameter := range function.Type.Params.List {
			if written, ok := parameter.Type.(*ast.SelectorExpr); ok && strings.HasSuffix(written.Sel.Name, "Input") {
				for _, name := range parameter.Names {
					inputs = append(inputs, name.Name)
				}
			}
		}

		ast.Inspect(function.Body, func(node ast.Node) bool {
			if read, ok := node.(*ast.SelectorExpr); ok && read.Sel.Name == "Spec" {
				if input, ok := read.X.(*ast.Ident); ok && slices.Contains(inputs, input.Name) {
					places = append(places, files.Position(read.Pos()))
				}
			}

			return true
		})
	}

	return places
}
