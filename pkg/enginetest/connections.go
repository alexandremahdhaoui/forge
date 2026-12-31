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
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	libraryOfMCP         = "github.com/modelcontextprotocol/go-sdk/mcp"
	homeOfTheConnections = "pkg/mcputil/transport.go"
)

var connectionsWithALimit = []string{"CommandTransport", "IOTransport", "StdioTransport"}

func TestEveryConnection(t *testing.T, repoRoot string) (files int) {
	t.Helper()

	require.NoError(t, filepath.WalkDir(repoRoot, func(source string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && slices.Contains(withoutGuides, entry.Name()):
			return filepath.SkipDir
		case entry.IsDir() || filepath.Ext(source) != ".go" || strings.HasSuffix(source, "_test.go"):
			return nil
		case strings.HasSuffix(filepath.ToSlash(source), homeOfTheConnections):
			return nil
		}

		files++

		for _, place := range ownConnections(t, source, nil) {
			assert.Fail(t, "a program opens a connection itself", "%s: open the connection with the package pkg/mcputil of forge, because the MCP library ends a connection at a line of 16777216 bytes", place)
		}

		return nil
	}))

	return files
}

func ownConnections(t *testing.T, path string, text any) []token.Position {
	t.Helper()

	files := token.NewFileSet()
	file, err := parser.ParseFile(files, path, text, parser.SkipObjectResolution)
	require.NoError(t, err)

	library := nameOfTheLibrary(t, file)

	var places []token.Position

	withoutALimit := map[ast.Node]bool{}

	ast.Inspect(file, func(node ast.Node) bool {
		if literal, isLiteral := node.(*ast.CompositeLit); isLiteral && slices.ContainsFunc(literal.Elts, removesTheLimit) {
			withoutALimit[literal.Type] = true
		}

		selected, isSelector := node.(*ast.SelectorExpr)
		if !isSelector || withoutALimit[node] || !slices.Contains(connectionsWithALimit, selected.Sel.Name) {
			return true
		}

		if parent, isName := selected.X.(*ast.Ident); isName && parent.Name == library {
			places = append(places, files.Position(selected.Pos()))
		}

		return true
	})

	return places
}

func removesTheLimit(element ast.Expr) bool {
	field, isField := element.(*ast.KeyValueExpr)
	if !isField {
		return false
	}

	name, isName := field.Key.(*ast.Ident)
	_, isPlainNumber := field.Value.(*ast.BasicLit)

	return isName && name.Name == "MaxLineLength" && !isPlainNumber
}

func nameOfTheLibrary(t *testing.T, file *ast.File) string {
	t.Helper()

	for _, imported := range file.Imports {
		path, err := strconv.Unquote(imported.Path.Value)
		require.NoError(t, err)

		switch {
		case path != libraryOfMCP:
		case imported.Name != nil:
			return imported.Name.Name
		default:
			return "mcp"
		}
	}

	return ""
}
