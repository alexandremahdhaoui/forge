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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigValidate_ValidSpec(t *testing.T) {
	spec := map[string]interface{}{
		"args": []interface{}{"-tags=netgo", "-ldflags=-w -s"},
		"env": map[string]interface{}{
			"CGO_ENABLED": "0",
			"GOFLAGS":     "-mod=vendor",
		},
	}

	output := ValidateMap(spec)

	assert.True(t, output.Valid)
	assert.Empty(t, output.Errors)
}

func TestConfigValidate_EmptySpec(t *testing.T) {
	tests := []struct {
		name string
		spec map[string]interface{}
	}{
		{
			name: "nil spec",
			spec: nil,
		},
		{
			name: "empty spec",
			spec: map[string]interface{}{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			output := ValidateMap(tt.spec)

			assert.True(t, output.Valid)
			assert.Empty(t, output.Errors)
		})
	}
}

func TestConfigValidate_InvalidArgsType(t *testing.T) {
	spec := map[string]interface{}{
		"args": "invalid-not-an-array",
	}

	output := ValidateMap(spec)

	assert.False(t, output.Valid)
	require.Len(t, output.Errors, 1)
	assert.Contains(t, output.Errors[0].Field, "spec.")
	assert.Contains(t, output.Errors[0].Message, "expected a list but found")
}

func TestConfigValidate_InvalidEnvType(t *testing.T) {
	spec := map[string]interface{}{
		"env": "invalid-not-a-map",
	}

	output := ValidateMap(spec)

	assert.False(t, output.Valid)
	require.Len(t, output.Errors, 1)
	assert.Contains(t, output.Errors[0].Field, "spec.")
	assert.Contains(t, output.Errors[0].Message, "expected an object but found")
}

func TestConfigValidate_InvalidArgsElement(t *testing.T) {
	spec := map[string]interface{}{
		"args": []interface{}{"-tags=netgo", 123, "-ldflags=-w"},
	}

	output := ValidateMap(spec)

	assert.False(t, output.Valid)
	require.Len(t, output.Errors, 1)
	assert.Contains(t, output.Errors[0].Field, "spec.")
	assert.Contains(t, output.Errors[0].Message, "expected a string but found")
}

func TestConfigValidate_InvalidEnvValue(t *testing.T) {
	spec := map[string]interface{}{
		"env": map[string]interface{}{
			"CGO_ENABLED": 0,
		},
	}

	output := ValidateMap(spec)

	assert.False(t, output.Valid)
	require.Len(t, output.Errors, 1)
	assert.Contains(t, output.Errors[0].Field, "spec.")
	assert.Contains(t, output.Errors[0].Message, "expected a string but found")
}

func TestConfigValidate_ValidArgsOnly(t *testing.T) {
	spec := map[string]interface{}{
		"args": []interface{}{"-tags=netgo"},
	}

	output := ValidateMap(spec)

	assert.True(t, output.Valid)
	assert.Empty(t, output.Errors)
}

func TestConfigValidate_ValidEnvOnly(t *testing.T) {
	spec := map[string]interface{}{
		"env": map[string]interface{}{
			"CGO_ENABLED": "0",
		},
	}

	output := ValidateMap(spec)

	assert.True(t, output.Valid)
	assert.Empty(t, output.Errors)
}

func TestFromMap_Valid(t *testing.T) {
	spec := map[string]interface{}{
		"args": []interface{}{"-tags=netgo"},
		"env": map[string]interface{}{
			"GOOS": "linux",
		},
	}

	s, err := FromMap(spec)
	require.NoError(t, err)

	assert.Equal(t, []string{"-tags=netgo"}, s.Args)
	assert.Equal(t, map[string]string{"GOOS": "linux"}, s.Env)
}

func TestToMap(t *testing.T) {
	s := &Spec{
		Args: []string{"-tags=netgo"},
		Env:  map[string]string{"GOOS": "linux"},
	}

	m := s.ToMap()

	assert.Equal(t, []string{"-tags=netgo"}, m["args"])
	assert.Equal(t, map[string]string{"GOOS": "linux"}, m["env"])
}

func TestThePlatformInTheEnvironmentIsRefusedBeforeTheBuild(t *testing.T) {
	for _, key := range []string{"GOOS", "GOARCH"} {
		for _, value := range []string{"linux", ""} {
			output := ValidateMap(map[string]any{"env": map[string]any{key: value}})

			assert.False(t, output.Valid)
			require.Len(t, output.Errors, 1)
			assert.Equal(t, "spec.env."+key, output.Errors[0].Field)
			assert.Contains(t, output.Errors[0].Message, "expected no value here, set the platform in platforms of the build entry")
		}
	}
}
