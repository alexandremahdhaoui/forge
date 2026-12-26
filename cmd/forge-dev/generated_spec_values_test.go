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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
)

const documentWithEveryFreeMapAndList = `openapi: 3.0.3
info:
  title: engine
  version: v1
components:
  schemas:
    Spec:
      type: object
      properties:
        free:
          type: object
          additionalProperties: true
        ports:
          type: object
          additionalProperties:
            type: integer
        flags:
          type: array
          items:
            type: boolean
`

const programThatReadsASpec = `package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	var written map[string]interface{}
	_ = json.Unmarshal([]byte(os.Args[1]), &written)

	spec, err := SpecFromMap(written)
	if err != nil {
		fmt.Print(err)
		return
	}

	answer, _ := json.Marshal(spec)
	fmt.Print(string(answer))
}
`

func TestAGeneratedSpecReadsEveryJSONValueWithoutAPanic(t *testing.T) {
	document := documentcontroller.ReadDocument("spec.openapi.yaml", documentWithEveryFreeMapAndList)
	require.Empty(t, document.Findings)

	generated, err := GenerateSpecFileFromTypes(
		[]ForgeTypeDefinition{ConvertSchemaToTypeDefinition("Spec", document.Schemas["Spec"])},
		&Config{Name: "engine", Generate: GenerateConfig{PackageName: "main"}}, "sha256:a", nil)
	require.NoError(t, err)

	directory := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":  "module example.com/engine\n\ngo 1.26\n",
		"main.go": programThatReadsASpec,
		"spec.go": string(generated),
	} {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), []byte(content), 0o600))
	}

	build := exec.Command("go", "build", "-o", "engine", ".")
	build.Dir = directory
	build.Env = append(os.Environ(), "GOWORK=off")
	output, err := build.CombinedOutput()
	require.NoError(t, err, string(output))

	for written, want := range map[string]string{
		`{"free":{"empty":null,"size":3}}`: `{"free":{"empty":null,"size":3}}`,
		`{"ports":{"http":80}}`:            `{"ports":{"http":80}}`,
		`{"flags":[true,false]}`:           `{"flags":[true,false]}`,
		`{"ports":{"http":"x"}}`:           "field ports: json: cannot unmarshal string into ",
		`{"flags":["x"]}`:                  "field flags: json: cannot unmarshal string into ",
	} {
		output, err := exec.Command(filepath.Join(directory, "engine"), written).CombinedOutput()
		require.NoError(t, err, string(output))
		assert.True(t, strings.HasPrefix(string(output), want), "%s answers %s", written, output)
	}
}
