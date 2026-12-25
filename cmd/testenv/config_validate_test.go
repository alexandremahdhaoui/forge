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
	"path/filepath"
	"reflect"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestExtractSubenginesFromForgeSpec_FromAlias(t *testing.T) {
	forgeSpec := &forge.Spec{
		Test: []forge.TestSpec{
			{
				Name:    "integration",
				Runner:  "forge://go-test",
				Testenv: "alias://k8senv",
			},
		},
		Engines: []forge.EngineConfig{
			{
				Alias: "k8senv",
				Type:  forge.TestenvEngineConfigType,
				Testenv: []forge.TestenvEngineSpec{
					{Engine: "forge://testenv-kind"},
					{Engine: "forge://testenv-lcr", Spec: map[string]interface{}{"enabled": true}},
				},
			},
		},
	}

	result := extractSubenginesFromForgeSpec(forgeSpec, "integration")

	if len(result) != 2 {
		t.Fatalf("Expected 2 subengines, got %d", len(result))
	}
	if result[0].Engine != "forge://testenv-kind" {
		t.Errorf("Expected first engine 'forge://testenv-kind', got %s", result[0].Engine)
	}
	if result[1].Engine != "forge://testenv-lcr" {
		t.Errorf("Expected second engine 'forge://testenv-lcr', got %s", result[1].Engine)
	}
}

func TestExtractSubenginesFromForgeSpec_NoAlias(t *testing.T) {
	forgeSpec := &forge.Spec{
		Test: []forge.TestSpec{
			{
				Name:    "integration",
				Runner:  "forge://go-test",
				Testenv: "forge://testenv",
			},
		},
	}

	result := extractSubenginesFromForgeSpec(forgeSpec, "integration")

	if result != nil {
		t.Errorf("Expected nil for direct forge:// reference, got %+v", result)
	}
}

func TestExtractSubenginesFromForgeSpec_StageNotFound(t *testing.T) {
	forgeSpec := &forge.Spec{
		Test: []forge.TestSpec{
			{
				Name:    "unit",
				Runner:  "forge://go-test",
				Testenv: "alias://k8senv",
			},
		},
	}

	result := extractSubenginesFromForgeSpec(forgeSpec, "integration")

	if result != nil {
		t.Errorf("Expected nil for nonexistent stage, got %+v", result)
	}
}

func TestExtractSubenginesFromForgeSpec_AliasNotFound(t *testing.T) {
	forgeSpec := &forge.Spec{
		Test: []forge.TestSpec{
			{
				Name:    "integration",
				Runner:  "forge://go-test",
				Testenv: "alias://nonexistent",
			},
		},
		Engines: []forge.EngineConfig{
			{
				Alias: "other-alias",
				Type:  forge.TestenvEngineConfigType,
				Testenv: []forge.TestenvEngineSpec{
					{Engine: "forge://testenv-kind"},
				},
			},
		},
	}

	result := extractSubenginesFromForgeSpec(forgeSpec, "integration")

	if result != nil {
		t.Errorf("Expected nil for nonexistent alias, got %+v", result)
	}
}

func TestExtractSubenginesFromForgeSpec_NoTestenv(t *testing.T) {
	forgeSpec := &forge.Spec{
		Test: []forge.TestSpec{
			{
				Name:   "unit",
				Runner: "forge://go-test",
			},
		},
	}

	result := extractSubenginesFromForgeSpec(forgeSpec, "unit")

	if result != nil {
		t.Errorf("Expected nil for empty testenv, got %+v", result)
	}
}

func TestExtractSubenginesFromForgeSpec_NilSpec(t *testing.T) {
	result := extractSubenginesFromForgeSpec(nil, "integration")

	if result != nil {
		t.Errorf("Expected nil for nil forgeSpec, got %+v", result)
	}
}

func TestAnEngineNeverReceivesTheKeyOfTestenv(t *testing.T) {
	written := map[string]any{"enabled": true, "envPropagation": map[string]any{"disabled": true}}
	config := testenvSpecWithSubengines(filepath.Join(t.TempDir(), "artifact-store.yaml"), "forge://one")
	config.Engines[0].Testenv[0].Spec = written

	received := map[string]any{}
	commands := &testenvCommands{callEngine: func(_ context.Context, _, tool string, params map[string]any) (any, error) {
		received[tool] = params["spec"]
		return map[string]any{"valid": true, "env": map[string]any{"TOKEN": "a"}}, nil
	}}

	promises, err := commands.promisesOf(t.Context(), config, config.Test[0])
	if err != nil {
		t.Errorf("promisesOf() error = %v", err)
	}

	environment := newTestEnvironment(t.TempDir())
	if err := commands.orchestrateCreate(t.Context(), config, "setup", promises, environment); err != nil {
		t.Fatalf("orchestrateCreate() error = %v", err)
	}

	for _, tool := range []string{"config-validate", "create"} {
		if !reflect.DeepEqual(received[tool], map[string]any{"enabled": true}) {
			t.Errorf("%s received %v, want only the keys of the engine", tool, received[tool])
		}
	}

	if len(environment.Env) != 0 {
		t.Errorf("expected no variable, because envPropagation is disabled, got %v", environment.Env)
	}

	if _, kept := written["envPropagation"]; !kept {
		t.Error("expected the configuration of the user to stay unchanged")
	}
}

func TestConfigValidateInputToParams(t *testing.T) {
	input := mcptypes.ConfigValidateInput{
		Spec: map[string]interface{}{
			"command": "go test",
		},
		ConfigPath: "/path/to/forge.yaml",
		SpecType:   "testenv-subengine",
		SpecName:   "integration[0]",
	}

	params := configValidateInputToParams(input)

	if params == nil {
		t.Fatal("Expected non-nil params")
	}
	if params["configPath"] != "/path/to/forge.yaml" {
		t.Errorf("Expected configPath '/path/to/forge.yaml', got %v", params["configPath"])
	}
	if params["specType"] != "testenv-subengine" {
		t.Errorf("Expected specType 'testenv-subengine', got %v", params["specType"])
	}
	if params["specName"] != "integration[0]" {
		t.Errorf("Expected specName 'integration[0]', got %v", params["specName"])
	}
}

func TestParseConfigValidateOutput_ValidOutput(t *testing.T) {
	result := map[string]interface{}{
		"valid": true,
		"errors": []interface{}{
			map[string]interface{}{
				"field":   "spec.command",
				"message": "required field",
			},
		},
	}

	output, err := parseConfigValidateOutput(result)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if output == nil {
		t.Fatal("Expected non-nil output")
	}
	if !output.Valid {
		t.Error("Expected Valid=true")
	}
}

func TestParseConfigValidateOutput_NilResult(t *testing.T) {
	output, err := parseConfigValidateOutput(nil)
	if err != nil {
		t.Fatalf("Expected no error for nil result, got: %v", err)
	}
	if output == nil {
		t.Fatal("Expected non-nil output for nil result")
	}
	if !output.Valid {
		t.Error("Expected Valid=true for nil result (assumes engine didn't implement config-validate)")
	}
}

func TestParseConfigValidateOutput_WithErrors(t *testing.T) {
	result := map[string]interface{}{
		"valid": false,
		"errors": []interface{}{
			map[string]interface{}{
				"field":   "spec.args[0]",
				"message": "expected string",
			},
		},
	}

	output, err := parseConfigValidateOutput(result)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if output.Valid {
		t.Error("Expected Valid=false")
	}
	if len(output.Errors) != 1 {
		t.Errorf("Expected 1 error, got %d", len(output.Errors))
	}
}

func TestParseConfigValidateOutput_WithWarnings(t *testing.T) {
	result := map[string]interface{}{
		"valid": true,
		"warnings": []interface{}{
			map[string]interface{}{
				"field":   "spec.timeout",
				"message": "using default timeout",
			},
		},
	}

	output, err := parseConfigValidateOutput(result)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if len(output.Warnings) != 1 {
		t.Errorf("Expected 1 warning, got %d", len(output.Warnings))
	}
}

func TestParseConfigValidateOutput_InfraError(t *testing.T) {
	result := map[string]interface{}{
		"valid":      false,
		"infraError": "engine process failed",
	}

	output, err := parseConfigValidateOutput(result)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if output.InfraError != "engine process failed" {
		t.Errorf("Expected infraError 'engine process failed', got %s", output.InfraError)
	}
}
