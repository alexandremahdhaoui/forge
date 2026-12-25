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
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

type engineReference struct {
	URI       string
	SpecType  string
	SpecName  string
	Platforms []string
	Spec      map[string]any
	Src       string
	Steps     []any
}

func extractEngineURIs(spec forge.Spec) []engineReference {
	return withoutRepetition(everyEngineOf(&spec))
}

func everyEngineOf(spec *forge.Spec) []engineReference {
	var all []engineReference

	for i, bs := range spec.Build {
		entry := engineReference{
			URI: bs.Engine, SpecType: "build", SpecName: bs.Name, Spec: bs.Spec, Src: bs.Src, Platforms: bs.Platforms,
			Steps: []any{"build", i},
		}
		all = append(all, enginesOfBuild(entry, aliasOf(bs.Engine, spec))...)
	}

	for i, ts := range spec.Test {
		all = append(all,
			engineReference{URI: ts.Runner, SpecType: "test", SpecName: ts.Name, Spec: ts.Spec, Steps: []any{"test", i}},
			engineReference{URI: ts.Testenv, SpecType: "testenv", SpecName: ts.Name, Steps: []any{"test", i}})
	}

	for i, alias := range spec.Engines {
		for j, item := range alias.Testenv {
			all = append(all, engineReference{
				URI: item.Engine, SpecType: "testenv-subengine", SpecName: fmt.Sprintf("%s[%d]", alias.Alias, j), Spec: specOfTheEngine(item.Spec),
				Steps: []any{"engines", i, "testenv", j},
			})
		}
	}

	return all
}

const keyOfTestenv = "envPropagation"

func specOfTheEngine(spec map[string]any) map[string]any {
	own := maps.Clone(spec)
	delete(own, keyOfTestenv)

	return own
}

func aliasOf(address string, spec *forge.Spec) *forge.EngineConfig {
	alias, isAlias := strings.CutPrefix(address, "alias://")
	if !isAlias {
		return nil
	}

	return getEngineConfig(alias, spec)
}

func enginesOfBuild(entry engineReference, alias *forge.EngineConfig) []engineReference {
	if alias == nil || len(alias.Builder) == 0 {
		return []engineReference{entry}
	}

	started := make([]engineReference, len(alias.Builder))
	for i, item := range alias.Builder {
		started[i] = entry
		started[i].URI = item.Engine

		if len(item.Spec) > 0 {
			started[i].Spec = item.Spec
		}
	}

	return started
}

func withoutRepetition(all []engineReference) []engineReference {
	seen := map[string]bool{}

	return slices.DeleteFunc(all, func(ref engineReference) bool {
		ref.SpecName, ref.Steps = "", nil
		question := fmt.Sprintf("%#v", ref)
		repeated := ref.URI == "" || seen[question]
		seen[question] = true

		return repeated
	})
}

type startOfEngine struct {
	command string
	args    []string
	err     error
}

func startOf(address string, spec *forge.Spec) startOfEngine {
	command, args, err := resolveEngine(address, spec)

	return startOfEngine{command: command, args: args, err: err}
}

func validateEngineSpec(engine startOfEngine, ref engineReference, forgeSpec *forge.Spec, configPath string) *mcptypes.ConfigValidateOutput {
	if engine.err != nil {
		return &mcptypes.ConfigValidateOutput{
			InfraError: fmt.Sprintf("failed to resolve engine %s: %v. %s", ref.URI, engine.err, envFileDidNotRun(forgeSpec)),
		}
	}

	input := mcptypes.ConfigValidateInput{
		Spec:       ref.Spec,
		ForgeSpec:  forgeSpec,
		ConfigPath: configPath,
		SpecType:   ref.SpecType,
		SpecName:   ref.SpecName,
		Platforms:  ref.Platforms,
	}

	if ref.Src != "" {
		input.DirectoryParams = &mcptypes.DirectoryParams{RootDir: ref.Src}
	}

	result, err := callMCPEngine(engine.command, engine.args, "config-validate", input)
	if err != nil {
		return &mcptypes.ConfigValidateOutput{
			InfraError: fmt.Sprintf("failed to call config-validate on engine %s: %v. %s", ref.URI, err, envFileDidNotRun(forgeSpec)),
		}
	}

	output, err := parseConfigValidateOutput(result)
	if err != nil {
		return &mcptypes.ConfigValidateOutput{
			InfraError: fmt.Sprintf("failed to parse config-validate output from engine %s: %v", ref.URI, err),
		}
	}

	return output
}

func envFileDidNotRun(spec *forge.Spec) string {
	return fmt.Sprintf("forge did not run %s here. Set a variable that the engine needs in your shell", cmp.Or(spec.EnvFile, ".envrc"))
}

func parseConfigValidateOutput(result interface{}) (*mcptypes.ConfigValidateOutput, error) {
	if result == nil {
		return &mcptypes.ConfigValidateOutput{
			Valid: true,
		}, nil
	}

	resultBytes, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal result: %w", err)
	}

	var output mcptypes.ConfigValidateOutput
	if err := json.Unmarshal(resultBytes, &output); err != nil {
		return nil, fmt.Errorf("failed to unmarshal result: %w", err)
	}

	return &output, nil
}

type validationResult struct {
	Ref    engineReference
	Output *mcptypes.ConfigValidateOutput
}

func aggregateResults(results []validationResult) *mcptypes.ConfigValidateOutput {
	combined := &mcptypes.ConfigValidateOutput{
		Valid:    true,
		Errors:   []mcptypes.ValidationError{},
		Warnings: []mcptypes.ValidationWarning{},
	}

	for _, r := range results {
		if r.Output == nil {
			continue
		}

		basePath := buildPathContext(r.Ref)

		if r.Output.InfraError != "" {
			combined.Valid = false
			combined.Errors = append(combined.Errors, mcptypes.ValidationError{
				Field:    "",
				Message:  r.Output.InfraError,
				Engine:   r.Ref.URI,
				SpecType: r.Ref.SpecType,
				SpecName: r.Ref.SpecName,
				Path:     basePath,
			})
		}

		if !r.Output.Valid {
			combined.Valid = false
			for _, err := range r.Output.Errors {
				if err.Engine == "" {
					err.Engine = r.Ref.URI
				}
				err.SpecType = r.Ref.SpecType
				err.SpecName = r.Ref.SpecName
				if len(err.Path) == 0 {
					err.Path = basePath
				}
				combined.Errors = append(combined.Errors, err)
			}
		}

		combined.Warnings = append(combined.Warnings, r.Output.Warnings...)
	}

	return combined
}

func buildPathContext(ref engineReference) []string {
	switch ref.SpecType {
	case "build":
		return []string{"build", ref.SpecName}
	case "test":
		return []string{"test", ref.SpecName}
	case "testenv":
		return []string{"test", ref.SpecName, "testenv"}
	case "testenv-subengine":
		return []string{"testenv", ref.SpecName}
	default:
		if ref.SpecName != "" {
			return []string{ref.SpecType, ref.SpecName}
		}
		return nil
	}
}
