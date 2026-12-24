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
	"fmt"
	"os"
	"path/filepath"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

func validateForgeDevConfig(input mcptypes.ConfigValidateInput) *mcptypes.ConfigValidateOutput {
	var errors []mcptypes.ValidationError
	var warnings []mcptypes.ValidationWarning

	if input.DirectoryParams == nil || input.DirectoryParams.RootDir == "" {
		return &mcptypes.ConfigValidateOutput{Errors: []mcptypes.ValidationError{{
			Field:   "src",
			Message: "a build entry of forge-dev needs src, the directory of forge-dev.yaml",
		}}}
	}

	configPath := input.DirectoryParams.RootDir

	config, err := ReadConfig(configPath)
	if err != nil {
		return &mcptypes.ConfigValidateOutput{Valid: false, Errors: mcputil.MistakesOf(err, "forge-dev.yaml")}
	}

	// Step 2: Validate forge-dev.yaml schema
	configErrors := ValidateConfig(config)
	for _, configErr := range configErrors {
		errors = append(errors, mcptypes.ValidationError{
			Field:   configErr.Field,
			Message: configErr.Message,
		})
	}

	// If forge-dev.yaml has errors, don't proceed with spec validation
	if len(errors) > 0 {
		return &mcptypes.ConfigValidateOutput{
			Valid:  false,
			Errors: errors,
		}
	}

	if !config.declaresOpenAPI() {
		return validateCellWithNoOpenAPI(config, configPath, warnings)
	}

	specPath := filepath.Join(configPath, config.OpenAPI.SpecPath)
	if _, statErr := os.Stat(specPath); os.IsNotExist(statErr) {
		warnings = append(warnings, mcptypes.ValidationWarning{
			Field: "spec.openapi.yaml",
			Message: fmt.Sprintf(
				"%s does not exist yet; the build's spec resolution materializes it, so its content is validated at build time",
				config.OpenAPI.SpecPath),
		})

		warnings = warnMissingWiring(config, configPath, warnings)

		return &mcptypes.ConfigValidateOutput{Valid: true, Errors: errors, Warnings: warnings}
	}

	spec, err := LoadOpenAPISpec(specPath)
	if err != nil {
		errors = append(errors, mcptypes.ValidationError{
			Field:   "spec.openapi.yaml",
			Message: fmt.Sprintf("failed to parse OpenAPI spec: %v", err),
		})
		return &mcptypes.ConfigValidateOutput{
			Valid:    false,
			Errors:   errors,
			Warnings: warnings,
		}
	}

	types, err := GenerateForgeTypes(spec, config.Generate.PackageName)
	if err != nil {
		errors = append(errors, mcptypes.ValidationError{
			Field:   "spec.openapi.yaml",
			Message: fmt.Sprintf("failed to generate types from OpenAPI spec: %v", err),
		})

		return &mcptypes.ConfigValidateOutput{
			Valid:    false,
			Errors:   errors,
			Warnings: warnings,
		}
	}

	// A generic engine names its inputs and outputs by schema. Those names can
	// only be checked once the spec has produced its types.
	for _, e := range ValidateGenericTools(config, types) {
		errors = append(errors, mcptypes.ValidationError{
			Field:   e.Field,
			Message: e.Message,
		})
	}

	// Find the Spec type
	var specType *ForgeTypeDefinition
	for i := range types {
		if types[i].Name == "Spec" {
			specType = &types[i]
			break
		}
	}

	// Step 4: Validate Spec schema
	if specType == nil {
		errors = append(errors, mcptypes.ValidationError{
			Field:   "Spec",
			Message: "Spec schema is required but not found in OpenAPI spec",
		})
		return &mcptypes.ConfigValidateOutput{
			Valid:    false,
			Errors:   errors,
			Warnings: warnings,
		}
	}

	if len(specType.Properties) == 0 {
		warnings = append(warnings, mcptypes.ValidationWarning{
			Field:   "Spec",
			Message: "Spec schema has no properties defined (empty spec)",
		})
	}

	warnings = warnMissingProto(config, configPath, warnings)
	warnings = warnMissingWiring(config, configPath, warnings)

	if len(errors) > 0 {
		return &mcptypes.ConfigValidateOutput{
			Valid:    false,
			Errors:   errors,
			Warnings: warnings,
		}
	}

	return &mcptypes.ConfigValidateOutput{
		Valid:    true,
		Warnings: warnings,
	}
}
