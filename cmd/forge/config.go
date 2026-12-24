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
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

// loadConfig loads the forge configuration from forge.yaml or custom path.
func loadConfig() (forge.Spec, error) {
	if configPath != "" {
		return forge.ReadSpecFromPath(configPath)
	}
	return forge.ReadSpec()
}

// runConfig handles the config command
func runConfig(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("config subcommand required (validate)")
	}

	subcommand := args[0]

	switch subcommand {
	case "validate":
		return runConfigValidate(args[1:])
	default:
		return fmt.Errorf("unknown config subcommand: %s (available: validate)", subcommand)
	}
}

// runConfigValidate validates the forge.yaml configuration
func runConfigValidate(args []string) error {
	// Determine config path (default: forge.yaml)
	cfgPath := "forge.yaml"
	if len(args) > 0 {
		cfgPath = args[0]
	}

	spec, combined, err := checkConfig(cfgPath, func(ref engineReference) {
		fmt.Printf("  Validating %s (%s: %s)...\n", ref.URI, ref.SpecType, ref.SpecName)
	})
	if err != nil {
		return fmt.Errorf("validation failed:\n%v", err)
	}

	if combined.InfraError != "" {
		return errors.New(combined.InfraError)
	}

	fmt.Println()

	if combined.Valid {
		fmt.Printf("Configuration is valid: %s\n", cfgPath)
		fmt.Printf("Project: %s\n", spec.Name)
		fmt.Printf("Build specs: %d\n", len(spec.Build))
		fmt.Printf("Test stages: %d\n", len(spec.Test))
		fmt.Printf("Engine configs: %d\n", len(spec.Engines))

		// Print warnings if any
		if len(combined.Warnings) > 0 {
			fmt.Printf("\nWarnings (%d):\n", len(combined.Warnings))
			for _, w := range combined.Warnings {
				if w.Field != "" {
					fmt.Printf("  - [%s] %s\n", w.Field, w.Message)
				} else {
					fmt.Printf("  - %s\n", w.Message)
				}
			}
		}

		return nil
	}

	// Validation failed - print errors
	fmt.Fprintf(os.Stderr, "Configuration is invalid\n\n")
	fmt.Fprintf(os.Stderr, "Errors (%d):\n", len(combined.Errors))
	for _, e := range combined.Errors {
		// Use the String() method which formats with full path context
		fmt.Fprintf(os.Stderr, "  - %s\n", e.String())
	}

	// Print warnings if any
	if len(combined.Warnings) > 0 {
		fmt.Fprintf(os.Stderr, "\nWarnings (%d):\n", len(combined.Warnings))
		for _, w := range combined.Warnings {
			if w.Field != "" {
				fmt.Fprintf(os.Stderr, "  - [%s] %s\n", w.Field, w.Message)
			} else {
				fmt.Fprintf(os.Stderr, "  - %s\n", w.Message)
			}
		}
	}

	return fmt.Errorf("configuration validation failed with %d error(s)", len(combined.Errors))
}

func validateConfig(cfgPath string) *mcptypes.ConfigValidateOutput {
	_, output, err := checkConfig(cfgPath, func(engineReference) {})
	if err != nil {
		return &mcptypes.ConfigValidateOutput{Valid: false, Errors: mcputil.MistakesOf(err, "configPath")}
	}

	return output
}

func askEveryEngine(refs []engineReference, spec *forge.Spec, cfgPath string, starting func(engineReference)) []validationResult {
	engines := map[string]func() startOfEngine{}
	results := make([]validationResult, len(refs))
	places := make(chan struct{}, runtime.NumCPU())

	var asking sync.WaitGroup
	for i, ref := range refs {
		if engines[ref.URI] == nil {
			engines[ref.URI] = sync.OnceValue(func() startOfEngine { return startOf(ref.URI, spec) })
		}

		engine := engines[ref.URI]
		places <- struct{}{}

		starting(ref)
		asking.Go(func() {
			defer func() { <-places }()

			results[i] = validationResult{Ref: ref, Output: validateEngineSpec(engine(), ref, spec, cfgPath)}
		})
	}

	asking.Wait()

	return results
}

func checkConfig(cfgPath string, starting func(engineReference)) (forge.Spec, *mcptypes.ConfigValidateOutput, error) {
	spec, err := forge.ReadSpecFromPath(cfgPath)
	if err != nil {
		return spec, nil, err
	}

	refs := extractEngineURIs(spec)
	if len(refs)+len(spec.Engines) == 0 {
		return spec, aggregateResults(nil), nil
	}

	if err := checkEnginesMayStart(cfgPath); err != nil {
		reason := fmt.Sprintf("the structure of %s is valid, but forge starts no engine to check the rest: %v", cfgPath, err)

		return spec, &mcptypes.ConfigValidateOutput{InfraError: reason}, nil
	}

	content, err := os.ReadFile(cfgPath)
	if err != nil {
		return spec, nil, fmt.Errorf("reading %s: %w", cfgPath, err)
	}

	documents := readEngineDocuments(&spec)
	if err := forge.RefuseText(cfgPath, string(content), documents.of); err != nil {
		return spec, nil, err
	}

	combined := aggregateResults(askEveryEngine(refs, &spec, cfgPath, starting))
	for _, warning := range documents.warnings {
		combined.Warnings = append(combined.Warnings, mcptypes.ValidationWarning{Message: warning})
	}

	return spec, combined, nil
}
