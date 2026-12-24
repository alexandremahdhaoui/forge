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

package engineframework

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const engineDocument = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
      required:
        - command
      properties:
        command:
          type: string
        args:
          type: array
          items:
            type: string
`

func TestValidateSpecNamesTheFieldAndTheRepair(t *testing.T) {
	output := ValidateSpec(engineDocument, map[string]any{"comand": "go", "args": []any{"a", 5}})

	assert.False(t, output.Valid)
	assert.ElementsMatch(t, []mcptypes.ValidationError{
		{Field: "spec.command", Message: `the key "command" is missing, add command`},
		{Field: "spec.comand", Message: `the key "comand" is unknown, the keys are args, command, write command`},
		{Field: "spec.args[1]", Message: "the value 5 is no string, write a text, in quotes when it looks like a number"},
	}, output.Errors)
}

func TestValidateSpecAcceptsTheValuesOfGoCode(t *testing.T) {
	assert.Equal(t, &mcptypes.ConfigValidateOutput{Valid: true},
		ValidateSpec(engineDocument, map[string]any{"command": "go", "args": []string{"a"}}))
}

func TestValidateSpecChecksAnAbsentSpecLikeAnEmptyOne(t *testing.T) {
	output := ValidateSpec(engineDocument, nil)

	assert.Equal(t, []mcptypes.ValidationError{{Field: "spec.command", Message: `the key "command" is missing, add command`}}, output.Errors)
}

func TestValidateSpecNamesTheDocumentThatNobodyCanRead(t *testing.T) {
	output := ValidateSpec("openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      not: {}\n", nil)

	assert.False(t, output.Valid)
	assert.Equal(t, []mcptypes.ValidationError{{
		Field:   "spec.openapi.yaml:5:7 components.schemas.Spec.not",
		Message: `no reader checks the word "not", remove not`,
	}}, output.Errors)
}

func TestRefuseSpecNamesEveryMistake(t *testing.T) {
	assert.NoError(t, RefuseSpec(engineDocument, map[string]any{"command": "go"}))

	err := RefuseSpec(engineDocument, map[string]any{"args": 5})
	assert.ErrorContains(t, err, `spec.command: the key "command" is missing, add command`)
	assert.ErrorContains(t, err, "spec.args: the value 5 is no array, write a list, each entry starts with a dash")
}
