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

package allowlist

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	functionsThatPrint = []string{"Errorf", "AddErrorf", "Printf", "Println", "Print", "Sprintf", "Fprintf", "Fprintln"}
	namesOfAddresses   = []string{"Url", "repoURL", "chartRef", "remote", "address", "target", "source", "engineURI", "detectorURI", "URI", "uri", "Engine"}
)

func TestEveryPrintedAddressIsShortenedOrWasCheckedBefore(t *testing.T) {
	printed := map[string]bool{}

	for _, root := range []string{"cmd", "internal", "pkg"} {
		require.NoError(t, filepath.WalkDir(filepath.Join("..", "..", root), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") ||
				strings.HasSuffix(path, "_test.go") || strings.HasPrefix(entry.Name(), "zz_generated") {
				return err
			}

			parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
			if err != nil {
				return err
			}

			for _, declaration := range parsed.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if isFunction && printsAnAddress(function) {
					printed[filepath.ToSlash(strings.TrimPrefix(path, "../../"))+" "+function.Name.Name] = true
				}
			}

			return nil
		}))
	}

	for place := range printed {
		assert.Contains(t, placesBehindACheck, place, "shorten the address with WithoutLogin")
	}

	for place := range placesBehindACheck {
		assert.True(t, printed[place], "%s prints no address any more, remove the entry", place)
	}
}

func printsAnAddress(function *ast.FuncDecl) bool {
	found := false

	ast.Inspect(function, func(node ast.Node) bool {
		call, isCall := node.(*ast.CallExpr)
		if !isCall {
			return true
		}

		called, isSelector := call.Fun.(*ast.SelectorExpr)
		if !isSelector || !slices.Contains(functionsThatPrint, called.Sel.Name) {
			return true
		}

		for _, argument := range call.Args {
			name := ""

			switch written := argument.(type) {
			case *ast.Ident:
				name = written.Name
			case *ast.SelectorExpr:
				name = written.Sel.Name
			}

			found = found || slices.Contains(namesOfAddresses, name)
		}

		return true
	})

	return found
}

const (
	validated   = "Spec.Validate refused every address of forge.yaml with a login"
	located     = "Locate refused the address with a login"
	refused     = "the caller refused the target with a login"
	noAddress   = "the value is a directory, a name of an engine, an image of the own registry or a port of this machine"
	ofTheEditor = "the tools documents and check of the editor belong to another change"
)

var placesBehindACheck = map[string]string{
	"cmd/forge/build_logic.go buildAll":                                    validated,
	"cmd/forge/config.go runConfigValidate":                                validated,
	"cmd/forge/config_validate_helpers.go validateEngineSpec":              validated,
	"cmd/forge/docs.go docsListCommand":                                    noAddress,
	"cmd/forge/docs.go formatDocsOutput":                                   noAddress,
	"cmd/forge/documents.go absentSpecs":                                   ofTheEditor,
	"cmd/forge/documents.go documentOf":                                    ofTheEditor,
	"cmd/forge/documents.go handleDocumentsTool":                           ofTheEditor,
	"cmd/forge/documents.go mistakesBelowAliases":                          ofTheEditor,
	"cmd/forge/documents.go of":                                            ofTheEditor,
	"cmd/forge/forge_mcp.go handleDocsListTool":                            noAddress,
	"cmd/forge/run.go resolveTarget":                                       refused,
	"cmd/forge/run.go runRun":                                              refused,
	"cmd/testenv/create.go createInOrder":                                  validated,
	"cmd/testenv/create.go createRecorded":                                 validated,
	"cmd/testenv/delete.go deleteRecordedSubengines":                       validated,
	"cmd/testenv/mcp_client.go invokeEngineTool":                           validated,
	"cmd/testenv/mcp_client.go resolveEngineURI":                           validated,
	"cmd/testenv/promises.go namesFollowAValue":                            validated,
	"cmd/testenv/promises.go promiseOf":                                    validated,
	"cmd/testenv/promises.go propagationOf":                                validated,
	"internal/adapter/enginedocumentadapter/enginedocumentadapter.go Read": located,
	"internal/engineresolver/registry.go locateRegistered":                 noAddress,
	"internal/engineresolver/registry.go member":                           located,
	"internal/engineresolver/registry.go refuseUnknownOwnEngine":           located,
	"internal/engineresolver/resolver.go locateBuiltin":                    located,
	"internal/engineresolver/resolver.go locateForeignEngine":              located,
	"internal/engineresolver/resolver.go locateInRegistry":                 located,
	"internal/engineresolver/resolver.go locateMember":                     located,
	"internal/engineresolver/resolver.go locateShortName":                  located,
	"internal/engineresolver/resolver.go releasedEngine":                   located,
	"internal/engineresolver/resolver.go split":                            located,
	"internal/engineresolver/tool.go LocateForTool":                        located,
	"internal/engineresolver/resolver.go locateThroughForgeFactory":        located,
	"internal/forgepath/forgepath.go forgeCheckoutNamedBy":                 noAddress,
	"internal/orchestrate/builder.go Orchestrate":                          validated,
	"internal/testenvstack/ready.go awaitTCP":                              noAddress,
	"pkg/enginedocs/validate.go Validate":                                  noAddress,
	"pkg/engineframework/detector.go ResolveDetector":                      located,
	"pkg/mcptypes/config_validate.go Location":                             validated,
}
