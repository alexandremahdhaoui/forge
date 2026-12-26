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
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

type ProtoConfig struct {
	SpecPath string `yaml:"specPath"`
}

func (c *Config) declaresOpenAPI() bool {
	return c.OpenAPI.SpecPath != ""
}

func (c *Config) declaresProto() bool {
	return c.Proto.SpecPath != ""
}

func (c *Config) openAPISpecPath(srcDir string) string {
	return filepath.Join(srcDir, c.OpenAPI.SpecPath)
}

func (c *Config) protoSpecPath(srcDir string) string {
	return filepath.Join(srcDir, c.Proto.SpecPath)
}

func (c *Config) specPaths(srcDir string) []string {
	paths := []string{}
	if c.declaresOpenAPI() {
		paths = append(paths, c.openAPISpecPath(srcDir))
	}
	if c.declaresProto() {
		paths = append(paths, c.protoSpecPath(srcDir))
	}
	if c.declaresWiring() {
		paths = append(paths, c.wiringSpecPath(srcDir))
	}

	return paths
}

func (c *Config) validateSpecSources() []ValidationError {
	if c.declaresOpenAPI() || c.Generator != "" {
		return nil
	}

	if !c.declaresProto() && !c.declaresWiring() {
		return []ValidationError{{
			Field:   "openapi.specPath",
			Message: "required field is missing",
		}}
	}

	return []ValidationError{{
		Field:   "generator",
		Message: "a cell that declares proto.specPath or wiring.specPath and no openapi.specPath needs a generator that reads it",
	}}
}

func (c *Config) keyOfAbsentSpec(document string) (string, bool) {
	declared, isSpec := map[string]bool{
		"openapi": c.declaresOpenAPI(),
		"proto":   c.declaresProto(),
		"wiring":  c.declaresWiring(),
	}[document]

	return document + ".specPath", isSpec && !declared
}

func (c *Config) absentSpecsIn(refusedCall string) []GeneratorRefusal {
	_, missing, _ := strings.Cut(refusedCall, "required: missing properties: ")

	var refusals []GeneratorRefusal

	for _, document := range []string{"openapi", "proto", "wiring"} {
		_, isAbsent := c.keyOfAbsentSpec(document)
		if isAbsent && strings.Contains(missing, `"`+document+`Spec"`) {
			refusals = append(refusals, GeneratorRefusal{Document: document})
		}
	}

	return refusals
}

func validateCellWithNoOpenAPI(config *Config, configPath string, warnings []mcptypes.ValidationWarning) *mcptypes.ConfigValidateOutput {
	warnings = warnMissingProto(config, configPath, warnings)
	warnings = warnMissingWiring(config, configPath, warnings)

	return &mcptypes.ConfigValidateOutput{Valid: true, Warnings: warnings}
}

func warnMissingProto(config *Config, configPath string, warnings []mcptypes.ValidationWarning) []mcptypes.ValidationWarning {
	if !config.declaresProto() {
		return warnings
	}

	if _, statErr := os.Stat(config.protoSpecPath(configPath)); !os.IsNotExist(statErr) {
		return warnings
	}

	return append(warnings, mcptypes.ValidationWarning{
		Field: "proto.specPath",
		Message: fmt.Sprintf(
			"%s does not exist yet; the build's spec resolution materializes it, so its content is validated at build time",
			config.Proto.SpecPath),
	})
}

func (c *Config) refuseAbsentSpecs(files *cellFiles, srcDir string) error {
	var absent []ValidationError

	for _, spec := range []struct{ field, path string }{
		{"openapi.specPath", c.OpenAPI.SpecPath},
		{"proto.specPath", c.Proto.SpecPath},
		{"wiring.specPath", c.Wiring.SpecPath},
	} {
		if spec.path == "" {
			continue
		}

		path := filepath.Join(srcDir, spec.path)

		found, err := files.exists(path)
		if err != nil {
			return fmt.Errorf("looking for the spec file %s: %w", path, err)
		}

		if !found {
			absent = append(absent, ValidationError{Field: spec.field, Message: fmt.Sprintf("the spec file %s does not exist", path)})
		}
	}

	if absent == nil {
		return nil
	}

	return refuseConfig(files, srcDir, documenttypes.RuleRefused, absent...)
}

func loadCellTypes(files *cellFiles, config *Config, srcDir string) (*documenttypes.Document, []ForgeTypeDefinition, error) {
	if !config.declaresOpenAPI() {
		return nil, nil, nil
	}

	document, err := config.openAPIDocument(files, srcDir)
	if err != nil {
		return nil, nil, err
	}

	spec, err := LoadOpenAPISpec(files, document.path)
	if err != nil {
		return nil, nil, fmt.Errorf("loading OpenAPI spec: %w", err)
	}

	types, err := GenerateForgeTypes(spec, config.Generate.PackageName)
	if err != nil {
		finding := document.finding(documenttypes.RuleDocument, err.Error(), "components", "schemas")

		return nil, nil, fmt.Errorf("generating types: %w", &documentcontroller.Refusal{Findings: []documenttypes.Finding{finding}})
	}

	return spec, types, nil
}

func readSpecText(files *cellFiles, path string) (string, error) {
	raw, err := files.read(path)
	if err != nil {
		return "", fmt.Errorf("reading spec %s for the generator: %w", path, err)
	}

	return string(raw), nil
}

func (c *Config) openAPIDocument(files *cellFiles, srcDir string) (cellDocument, error) {
	if !c.declaresOpenAPI() {
		return cellDocument{}, nil
	}

	path := c.openAPISpecPath(srcDir)
	content, err := readSpecText(files, path)

	return cellDocument{"openapi", path, content}, err
}

func (c *Config) protoSpecText(files *cellFiles, srcDir string) (string, error) {
	if !c.declaresProto() {
		return "", nil
	}

	return readSpecText(files, c.protoSpecPath(srcDir))
}
