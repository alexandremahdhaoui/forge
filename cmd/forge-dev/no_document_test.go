//go:build unit

// Copyright 2024 Alexandre Mahdhaoui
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
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/internal/mcpcaller"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/require"
)

const languageServerWithoutCommands = `name: menu
kind: cli
generator: forge://example.com/org/codegen/cmd/cli-rust
version: 0.1.0
language: rust
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
`

func writeCellWithoutADocument(t *testing.T, config string) string {
	t.Helper()

	dir := t.TempDir()
	createRequiredDocs(t, dir)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge-dev.yaml"), []byte(config), 0o600))

	return dir
}

func TestACellOfAProgramWithOnlyALanguageServerNeedsNoDocument(t *testing.T) {
	dir := writeCellWithoutADocument(t, languageServerWithoutCommands)
	stub := &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_program.rs"))}
	withStubGenerator(t, stub)

	output := validateForgeDevConfig(mcptypes.ConfigValidateInput{DirectoryParams: &mcptypes.DirectoryParams{RootDir: dir}})
	require.True(t, output.Valid, "%+v", output.Errors)
	require.Empty(t, output.Warnings)
	require.Empty(t, lintCell(t, LintInput{Src: dir}))

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "menu", Src: dir, Engine: "forge://forge-dev"})
	require.NoError(t, err)
	require.FileExists(t, filepath.Join(dir, "zz_generated_program.rs"))
	require.FileExists(t, filepath.Join(dir, "docs", "schema.md"))

	wire, err := json.Marshal(stub.model)
	require.NoError(t, err)

	var keys map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(wire, &keys))
	require.Empty(t, stub.model.OpenAPISpec)
	require.NotContains(t, keys, "protoSpec")
	require.NotContains(t, keys, "wiringSpec")
}

func TestAGeneratorWhoseInputSchemaRequiresADocumentRefusesACellWithoutTheDocument(t *testing.T) {
	start := `validating "arguments": validating root: required: missing properties: `

	for missing, want := range map[string][]string{
		`["openapiSpec"]`: {"forge-dev.yaml:1:1: openapi.specPath: the generator needs this file"},
		`["wiringSpec"]`:  {"forge-dev.yaml:1:1: wiring.specPath: the generator needs this file"},
		`["openapiSpec" "protoSpec"]`: {
			"forge-dev.yaml:1:1: openapi.specPath: the generator needs this file",
			"forge-dev.yaml:1:1: proto.specPath: the generator needs this file",
		},
		`["packageName"]`: {`forge-dev.yaml:1:1: ` + start + `["packageName"]`},
	} {
		t.Run(missing, func(t *testing.T) {
			dir := writeCellWithoutADocument(t, languageServerWithoutCommands)
			withStubGenerator(t, &stubGeneratorCaller{err: &mcpcaller.RefusedCall{Message: start + missing}})

			requireTheSameRefusals(t, dir, want...)
		})
	}
}

func TestAGeneratorRefusesTheAbsentDocumentThatItNeeds(t *testing.T) {
	for document, want := range map[string]string{
		"openapi": "forge-dev.yaml:1:1: openapi.specPath: the generator needs this file: no operation",
		"proto":   "forge-dev.yaml:1:1: proto.specPath: the generator needs this file: no operation",
		"wiring":  "forge-dev.yaml:1:1: wiring.specPath: the generator needs this file: no operation",
	} {
		t.Run(document, func(t *testing.T) {
			dir := writeCellWithoutADocument(t, languageServerWithoutCommands)
			withStubGenerator(t, &stubGeneratorCaller{answer: answerRefusals(refusal(document, "no operation"))})

			requireTheSameRefusals(t, dir, want)
		})
	}
}
