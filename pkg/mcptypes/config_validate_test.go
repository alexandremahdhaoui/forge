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

package mcptypes

import (
	"encoding/json"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestConfigValidateInput_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		input ConfigValidateInput
	}{
		{
			name:  "Empty struct",
			input: ConfigValidateInput{},
		},
		{
			name: "Spec only",
			input: ConfigValidateInput{
				Spec: map[string]interface{}{
					"command": "go test",
					"args":    []interface{}{"-v", "-race"},
				},
			},
		},
		{
			name: "All fields populated",
			input: ConfigValidateInput{
				Spec: map[string]interface{}{
					"command": "go test",
				},
				ForgeSpec: &forge.Spec{
					Name: "test-project",
				},
				ConfigPath: "/path/to/forge.yaml",
				DirectoryParams: &DirectoryParams{
					TmpDir:   "/tmp/test",
					BuildDir: "/build",
					RootDir:  "/root",
				},
				SpecType: "build",
				SpecName: "my-app",
			},
		},
		{
			name: "Nil ForgeSpec and DirectoryParams",
			input: ConfigValidateInput{
				Spec:       map[string]interface{}{"key": "value"},
				ConfigPath: "/path/to/config",
				SpecType:   "test",
				SpecName:   "unit",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.input)
			if err != nil {
				t.Fatalf("Failed to marshal: %v", err)
			}

			var unmarshaled ConfigValidateInput
			if err := json.Unmarshal(data, &unmarshaled); err != nil {
				t.Fatalf("Failed to unmarshal: %v", err)
			}

			if unmarshaled.ConfigPath != tt.input.ConfigPath {
				t.Errorf("ConfigPath mismatch: got %s, want %s", unmarshaled.ConfigPath, tt.input.ConfigPath)
			}
			if unmarshaled.SpecType != tt.input.SpecType {
				t.Errorf("SpecType mismatch: got %s, want %s", unmarshaled.SpecType, tt.input.SpecType)
			}
			if unmarshaled.SpecName != tt.input.SpecName {
				t.Errorf("SpecName mismatch: got %s, want %s", unmarshaled.SpecName, tt.input.SpecName)
			}

			if tt.input.Spec != nil && unmarshaled.Spec == nil {
				t.Error("Spec was nil after unmarshal, expected non-nil")
			}

			if tt.input.ForgeSpec != nil {
				if unmarshaled.ForgeSpec == nil {
					t.Error("ForgeSpec was nil after unmarshal, expected non-nil")
				} else if unmarshaled.ForgeSpec.Name != tt.input.ForgeSpec.Name {
					t.Errorf("ForgeSpec.Name mismatch: got %s, want %s", unmarshaled.ForgeSpec.Name, tt.input.ForgeSpec.Name)
				}
			}

			if tt.input.DirectoryParams != nil {
				if unmarshaled.DirectoryParams == nil {
					t.Error("DirectoryParams was nil after unmarshal, expected non-nil")
				} else if unmarshaled.DirectoryParams.TmpDir != tt.input.DirectoryParams.TmpDir {
					t.Errorf("DirectoryParams.TmpDir mismatch: got %s, want %s",
						unmarshaled.DirectoryParams.TmpDir, tt.input.DirectoryParams.TmpDir)
				}
			}
		})
	}
}

func TestConfigValidateOutput_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name   string
		output ConfigValidateOutput
	}{
		{
			name: "Valid output",
			output: ConfigValidateOutput{
				Valid: true,
			},
		},
		{
			name: "Invalid with errors",
			output: ConfigValidateOutput{
				Valid: false,
				Errors: []ValidationError{
					{
						Field:    "spec.command",
						Message:  "required field is missing",
						Engine:   "forge://generic-builder",
						SpecType: "build",
						SpecName: "my-app",
					},
				},
			},
		},
		{
			name: "Valid with warnings",
			output: ConfigValidateOutput{
				Valid: true,
				Warnings: []ValidationWarning{
					{
						Field:   "spec.timeout",
						Message: "default timeout of 10m will be used",
					},
				},
			},
		},
		{
			name: "Invalid with infra error",
			output: ConfigValidateOutput{
				Valid:      false,
				InfraError: "engine process failed to spawn: exit code 1",
			},
		},
		{
			name: "Multiple errors and warnings",
			output: ConfigValidateOutput{
				Valid: false,
				Errors: []ValidationError{
					{Field: "spec.args", Message: "expected []string, got int"},
					{Field: "spec.env", Message: "expected map[string]string, got []interface{}"},
				},
				Warnings: []ValidationWarning{
					{Message: "deprecated field 'oldField' is being used"},
				},
			},
		},
		{
			name: "Empty errors and warnings slices",
			output: ConfigValidateOutput{
				Valid:    true,
				Errors:   []ValidationError{},
				Warnings: []ValidationWarning{},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.output)
			if err != nil {
				t.Fatalf("Failed to marshal: %v", err)
			}

			var unmarshaled ConfigValidateOutput
			if err := json.Unmarshal(data, &unmarshaled); err != nil {
				t.Fatalf("Failed to unmarshal: %v", err)
			}

			if unmarshaled.Valid != tt.output.Valid {
				t.Errorf("Valid mismatch: got %v, want %v", unmarshaled.Valid, tt.output.Valid)
			}
			if unmarshaled.InfraError != tt.output.InfraError {
				t.Errorf("InfraError mismatch: got %s, want %s", unmarshaled.InfraError, tt.output.InfraError)
			}
			if len(unmarshaled.Errors) != len(tt.output.Errors) {
				t.Errorf("Errors count mismatch: got %d, want %d", len(unmarshaled.Errors), len(tt.output.Errors))
			}
			if len(unmarshaled.Warnings) != len(tt.output.Warnings) {
				t.Errorf("Warnings count mismatch: got %d, want %d", len(unmarshaled.Warnings), len(tt.output.Warnings))
			}

			if len(tt.output.Errors) > 0 && len(unmarshaled.Errors) > 0 {
				if unmarshaled.Errors[0].Field != tt.output.Errors[0].Field {
					t.Errorf("First error Field mismatch: got %s, want %s",
						unmarshaled.Errors[0].Field, tt.output.Errors[0].Field)
				}
				if unmarshaled.Errors[0].Message != tt.output.Errors[0].Message {
					t.Errorf("First error Message mismatch: got %s, want %s",
						unmarshaled.Errors[0].Message, tt.output.Errors[0].Message)
				}
			}
		})
	}
}

func TestValidationError_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name  string
		error ValidationError
	}{
		{
			name: "All fields populated",
			error: ValidationError{
				Field:    "spec.args[0]",
				Message:  "expected string, got int",
				Engine:   "forge://go-build",
				SpecType: "build",
				SpecName: "my-app",
			},
		},
		{
			name: "Required fields only",
			error: ValidationError{
				Field:   "spec.command",
				Message: "required field is missing",
			},
		},
		{
			name: "Empty field path",
			error: ValidationError{
				Field:   "",
				Message: "infrastructure error: engine failed",
				Engine:  "forge://testenv",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.error)
			if err != nil {
				t.Fatalf("Failed to marshal: %v", err)
			}

			var unmarshaled ValidationError
			if err := json.Unmarshal(data, &unmarshaled); err != nil {
				t.Fatalf("Failed to unmarshal: %v", err)
			}

			if unmarshaled.Field != tt.error.Field {
				t.Errorf("Field mismatch: got %s, want %s", unmarshaled.Field, tt.error.Field)
			}
			if unmarshaled.Message != tt.error.Message {
				t.Errorf("Message mismatch: got %s, want %s", unmarshaled.Message, tt.error.Message)
			}
			if unmarshaled.Engine != tt.error.Engine {
				t.Errorf("Engine mismatch: got %s, want %s", unmarshaled.Engine, tt.error.Engine)
			}
			if unmarshaled.SpecType != tt.error.SpecType {
				t.Errorf("SpecType mismatch: got %s, want %s", unmarshaled.SpecType, tt.error.SpecType)
			}
			if unmarshaled.SpecName != tt.error.SpecName {
				t.Errorf("SpecName mismatch: got %s, want %s", unmarshaled.SpecName, tt.error.SpecName)
			}
		})
	}
}

func TestValidationWarning_JSONRoundTrip(t *testing.T) {
	tests := []struct {
		name    string
		warning ValidationWarning
	}{
		{
			name: "With field",
			warning: ValidationWarning{
				Field:   "spec.timeout",
				Message: "using default timeout of 10m",
			},
		},
		{
			name: "Without field",
			warning: ValidationWarning{
				Message: "deprecated configuration format detected",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.warning)
			if err != nil {
				t.Fatalf("Failed to marshal: %v", err)
			}

			var unmarshaled ValidationWarning
			if err := json.Unmarshal(data, &unmarshaled); err != nil {
				t.Fatalf("Failed to unmarshal: %v", err)
			}

			if unmarshaled.Field != tt.warning.Field {
				t.Errorf("Field mismatch: got %s, want %s", unmarshaled.Field, tt.warning.Field)
			}
			if unmarshaled.Message != tt.warning.Message {
				t.Errorf("Message mismatch: got %s, want %s", unmarshaled.Message, tt.warning.Message)
			}
		})
	}
}
