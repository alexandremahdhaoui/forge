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
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestTheToolOpenapiReturnsTheDocumentAsWritten(t *testing.T) {
	_, answer, err := Description{Document: engineDocument}.answerOpenAPI(context.Background(), nil, struct{}{})

	require.NoError(t, err)
	assert.Equal(t, mcptypes.OpenAPIOutput{Document: engineDocument}, answer)
}

func TestTheToolConfigValidateAnswersTheKindAndEveryMistakeOfTheSpec(t *testing.T) {
	output := Description{Kind: "test-runner", Document: engineDocument}.validate(
		mcptypes.ConfigValidateInput{Spec: map[string]any{"comand": "go"}})

	assert.False(t, output.Valid)
	assert.Equal(t, "test-runner", output.Kind)
	assert.Nil(t, output.Capabilities)
	assert.Len(t, output.Errors, 2)
}

func TestTheToolConfigValidateRefusesAPlatformThatTheBuilderDoesNotDeclare(t *testing.T) {
	builder := Description{Name: "go-app", Kind: "builder", Document: engineDocument, Capabilities: &Capabilities{Frozen: true}}

	output := builder.validate(mcptypes.ConfigValidateInput{
		Spec: map[string]any{"command": "go"}, Platforms: []string{"plan9/mips"},
	})

	assert.False(t, output.Valid)
	assert.Equal(t, true, output.Capabilities["frozen"])
	require.Len(t, output.Errors, 1)
	assert.Equal(t, "platforms", output.Errors[0].Field)
	assert.Contains(t, output.Errors[0].Message, "plan9/mips")
}

func TestTheToolConfigValidateAddsTheRulesThatNoDocumentDescribes(t *testing.T) {
	seen := mcptypes.ConfigValidateInput{}
	engine := Description{Kind: "builder", Document: engineDocument, Check: func(input mcptypes.ConfigValidateInput) *mcptypes.ConfigValidateOutput {
		seen = input

		return &mcptypes.ConfigValidateOutput{
			Errors:   []mcptypes.ValidationError{{Field: "spec.a", Message: "a excludes b"}},
			Warnings: []mcptypes.ValidationWarning{{Message: "old"}},
		}
	}}

	output := engine.validate(mcptypes.ConfigValidateInput{Spec: map[string]any{"command": "go"}, SpecName: "app"})

	assert.Equal(t, "app", seen.SpecName)
	assert.False(t, output.Valid)
	assert.Equal(t, []mcptypes.ValidationError{{Field: "spec.a", Message: "a excludes b"}}, output.Errors)
	assert.Equal(t, []mcptypes.ValidationWarning{{Message: "old"}}, output.Warnings)
}

func TestAWarningAloneKeepsTheConfigurationValid(t *testing.T) {
	engine := Description{Document: engineDocument, Check: func(mcptypes.ConfigValidateInput) *mcptypes.ConfigValidateOutput {
		return &mcptypes.ConfigValidateOutput{Valid: true, Warnings: []mcptypes.ValidationWarning{{Message: "old"}}}
	}}

	assert.True(t, engine.validate(mcptypes.ConfigValidateInput{Spec: map[string]any{"command": "go"}}).Valid)
}

func TestTheToolConfigValidateNamesTheVariablesOfAValidSpec(t *testing.T) {
	valid := mcptypes.ConfigValidateInput{Spec: map[string]any{"command": "go"}, DirectoryParams: &mcptypes.DirectoryParams{RootDir: "/project"}}
	names := []forge.ProvidedName{{Name: "SHOP_ADDR", Kind: forge.ProvidedAddress}}

	answering := func(names []forge.ProvidedName, err error) Description {
		return Description{Document: engineDocument, Provides: func(mcptypes.ConfigValidateInput) ([]forge.ProvidedName, error) {
			return names, err
		}}
	}

	assert.Equal(t, names, answering(names, nil).validate(valid).Provides)
	assert.Empty(t, answering(names, nil).validate(mcptypes.ConfigValidateInput{}).Provides)

	refused := answering(nil, errors.New("reading stores.yaml")).validate(valid)
	assert.False(t, refused.Valid)
	assert.Equal(t, []mcptypes.ValidationError{{Field: "spec", Message: "reading stores.yaml"}}, refused.Errors)

	wrong := valid
	wrong.Spec = map[string]any{"command": 3}
	assert.Nil(t, answering(names, nil).validate(wrong).Provides)

	none, err := json.Marshal(answering(nil, nil).validate(valid))
	require.NoError(t, err)
	assert.Contains(t, string(none), `"provides":[]`)

	silent, err := json.Marshal(Description{Document: engineDocument}.validate(valid))
	require.NoError(t, err)
	assert.NotContains(t, string(silent), "provides")

	valid.DirectoryParams = nil
	withoutProject := answering(nil, errors.New("reading stores.yaml")).validate(valid)
	assert.True(t, withoutProject.Valid)
	assert.Nil(t, withoutProject.Provides)
}
