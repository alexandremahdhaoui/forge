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
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}

	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

func ValidateConfig(c *Config) []ValidationError {
	var mistakes []ValidationError

	mistakes = append(mistakes, validateKind(c)...)
	mistakes = append(mistakes, validateConfigGenerator(c)...)
	mistakes = append(mistakes, validateLayout(c)...)
	mistakes = append(mistakes, validateTools(c)...)
	mistakes = append(mistakes, validateLanguage(c)...)
	mistakes = append(mistakes, validateCapabilities(c)...)
	mistakes = append(mistakes, c.validateSpecSources()...)
	mistakes = append(mistakes, validateSpecTypes(c.Generate.SpecTypes)...)
	mistakes = append(mistakes, validateCheckFunc(c)...)

	return mistakes
}

func validateCheckFunc(c *Config) []ValidationError {
	generatesGoEngine := isEngineKind(c.Kind) && c.Generator == "" && (c.Language == "" || c.Language == "go")
	if c.Generate.CheckFunc == "" || generatesGoEngine {
		return nil
	}

	return []ValidationError{{
		Field:   "generate.checkFunc",
		Message: "only an engine that forge-dev generates in go calls this function, remove the key",
	}}
}

func validateKind(c *Config) []ValidationError {
	var mistakes []ValidationError

	if !isBuiltinKind(c.Kind) && c.Generator == "" {
		mistakes = append(mistakes, ValidationError{
			Field:   "kind",
			Message: fmt.Sprintf("%q is not a builtin kind, so a generator: URI must own it", c.Kind),
		})
	}

	if c.Profile != "" && c.Kind != KindMCPServer {
		mistakes = append(mistakes, ValidationError{
			Field:   "profile",
			Message: "profile was folded into kind; write kind: " + c.Profile + " and drop this key",
		})
	}

	return mistakes
}

func validateConfigGenerator(c *Config) []ValidationError {
	directory := c.ConfigGenerator.OutputDir
	if directory == "" || !escapesEngineDir(filepath.Clean(directory)) {
		return nil
	}

	return []ValidationError{{
		Field:   "configGenerator.outputDir",
		Message: "must stay inside the engine directory, and " + directory + " is absolute or escapes it",
	}}
}

func validateLayout(c *Config) []ValidationError {
	var mistakes []ValidationError

	if c.Kind == KindBinary && c.Layout != nil {
		mistakes = append(mistakes, ValidationError{Field: "layout", Message: "the binary kind has no layout"})
	}

	if c.Kind == KindRestAPI && c.Generator == "" && c.Layout != nil {
		mistakes = append(mistakes, ValidationError{
			Field:   "layout",
			Message: "the rest-api kind's layout is the OpenAPI paths; declare operations in the spec",
		})
	}

	if c.Kind == KindCLI && c.Generator == "" && len(c.commands()) == 0 {
		mistakes = append(mistakes, ValidationError{
			Field: "layout.commands", Message: "at least one command is required for the cli kind",
		})
	}

	if c.Kind != KindCLI && len(c.commands()) > 0 {
		mistakes = append(mistakes, ValidationError{
			Field: "layout.commands", Message: "only the cli kind declares commands",
		})
	}

	seen := map[string]bool{}

	for i, command := range c.commands() {
		if seen[command.Name] {
			mistakes = append(mistakes, ValidationError{
				Field:   fmt.Sprintf("layout.commands[%d].name", i),
				Message: fmt.Sprintf("duplicate command name %q", command.Name),
			})
		}

		seen[command.Name] = true
	}

	return mistakes
}

var reservedToolNames = map[string]bool{
	"config-validate": true,
	"openapi":         true,
	"docs-list":       true,
	"docs-get":        true,
}

var toolsOfTheContract = map[EngineType][]string{
	EngineTypeBuilder:    {"build", "buildBatch"},
	EngineTypeTestRunner: {"run"},
}

func validateTools(c *Config) []ValidationError {
	if c.Generator != "" {
		return nil
	}

	generic := c.Kind == KindMCPServer && c.engineType() == EngineTypeGeneric
	ofTheContract, takesMoreTools := toolsOfTheContract[c.engineType()]

	switch {
	case !generic && !takesMoreTools && len(c.tools()) > 0:
		return []ValidationError{{
			Field:   "layout.tools",
			Message: "only the kinds mcp-server, builder and test-runner declare tools, the tools of another contract kind belong to its contract",
		}}
	case generic && len(c.tools()) == 0:
		return []ValidationError{{
			Field: "layout.tools", Message: "at least one tool is required for kind: mcp-server",
		}}
	}

	var mistakes []ValidationError

	seen := map[string]bool{}

	for i, tool := range c.tools() {
		field := fmt.Sprintf("layout.tools[%d].name", i)

		if reservedToolNames[tool.Name] || slices.Contains(ofTheContract, tool.Name) {
			mistakes = append(mistakes, ValidationError{
				Field: field, Message: fmt.Sprintf("%q is reserved and registered automatically", tool.Name),
			})
		}

		if seen[tool.Name] {
			mistakes = append(mistakes, ValidationError{
				Field: field, Message: fmt.Sprintf("duplicate tool name %q", tool.Name),
			})
		}

		seen[tool.Name] = true
	}

	return mistakes
}

func validateLanguage(c *Config) []ValidationError {
	if c.Language == "" || c.Language == "go" || c.Generator != "" {
		return nil
	}

	valid := false

	for _, l := range ValidLanguages {
		if c.Language == l {
			valid = true
		}
	}

	switch {
	case !valid:
		return []ValidationError{{
			Field: "language", Message: fmt.Sprintf("must be one of: %s", strings.Join(ValidLanguages, ", ")),
		}}
	case isEngineKind(c.Kind) && c.engineType() != EngineTypeGeneric:
		return []ValidationError{{
			Field:   "language",
			Message: "a contract kind generates go only; declare kind: mcp-server with layout.tools for another language",
		}}
	case c.Kind == KindCLI:
		return []ValidationError{{
			Field:   "language",
			Message: "the builtin cli cell generates go only; name a generator: for another language",
		}}
	case c.Kind == KindRestAPI:
		return []ValidationError{{
			Field:   "language",
			Message: "the builtin rest-api cell generates go only; name a generator: for another language",
		}}
	}

	return nil
}

func validateCapabilities(c *Config) []ValidationError {
	if c.Capabilities == nil {
		return nil
	}

	if c.engineType() != EngineTypeBuilder {
		return []ValidationError{{
			Field:   "capabilities",
			Message: "only a builder declares capabilities; this engine's kind is " + c.Kind,
		}}
	}

	platforms := c.Capabilities.Platforms
	if len(platforms) == 0 && !c.Capabilities.Frozen {
		return []ValidationError{{
			Field:   "capabilities.platforms",
			Message: "declare any, host, or a list of os/arch pairs, frozen: true, or drop the block for host only",
		}}
	}

	var mistakes []ValidationError

	for _, p := range platforms {
		if (p == "any" || p == "host") && len(platforms) > 1 {
			mistakes = append(mistakes, ValidationError{
				Field:   "capabilities.platforms",
				Message: p + " stands alone; it cannot be listed beside a platform",
			})
		}
	}

	return mistakes
}

func validateSpecTypes(types *SpecTypesConfig) []ValidationError {
	if types == nil || !types.Enabled {
		return nil
	}

	var mistakes []ValidationError

	if types.OutputPath == "" {
		mistakes = append(mistakes, ValidationError{
			Field: "generate.specTypes.outputPath", Message: "required when specTypes.enabled is true",
		})
	} else if err := validateOutputPath(types.OutputPath); err != nil {
		mistakes = append(mistakes, ValidationError{Field: "generate.specTypes.outputPath", Message: err.Error()})
	}

	if types.PackageName == "" {
		mistakes = append(mistakes, ValidationError{
			Field: "generate.specTypes.packageName", Message: "required when specTypes.enabled is true",
		})
	}

	return mistakes
}

func validateOutputPath(path string) error {
	cleanPath := filepath.Clean(path)

	switch {
	case filepath.IsAbs(cleanPath):
		return errors.New("output path must be relative, not absolute")
	case cleanPath == ".." || strings.HasPrefix(cleanPath, ".."+string(filepath.Separator)):
		return errors.New("output path must not escape the project root")
	case cleanPath == ".":
		return errors.New("output path must not be the current directory")
	}

	return nil
}
