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
	"testing"

	"github.com/stretchr/testify/require"
)

const programWithATool = `name: my-program
kind: mcp-server
version: 0.1.0
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
layout:
  tools:
    - name: get
`

func TestAToolNeedsADescriptionAndNamesSchemas(t *testing.T) {
	for name, test := range map[string]struct{ tool, refusal string }{
		"no description":                      {"      input: In\n", `the key "description" is missing, add description`},
		"an empty description":                {"      input: In\n      description: \"\"\n", "the text has 0 characters, write at least 1 character"},
		"an input that is no schema name":     {"      description: Read\n      input: in\n", `the value "in" does not match the pattern ^[A-Z][A-Za-z0-9]*$`},
		"an output that is no schema name":    {"      description: Read\n      input: In\n      output: out\n", `the value "out" does not match the pattern ^[A-Z][A-Za-z0-9]*$`},
		"an output with a path to the schema": {"      description: Read\n      input: In\n      output: \"#/components/schemas/Out\"\n", `does not match the pattern ^[A-Z][A-Za-z0-9]*$`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := readConfigText(t, programWithATool+test.tool)
			require.ErrorContains(t, err, test.refusal)
		})
	}

	_, err := readConfigText(t, programWithATool+"      description: Read\n      input: In\n      output: Out\n")
	require.NoError(t, err)
}

func TestThePackageForTheTypesOfTheSpecHasAGoName(t *testing.T) {
	_, err := readConfigText(t, `name: my-program
kind: builder
version: 0.1.0
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
  specTypes:
    enabled: true
    outputPath: pkg/api
    packageName: My-Api
`)
	require.ErrorContains(t, err, `the value "My-Api" does not match the pattern ^[a-z][a-z0-9_]*$`)
}
