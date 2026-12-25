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
	"bytes"
	"go/format"
	"slices"
)

// SpecTemplateData contains the data passed to the spec.go.tmpl template.
type SpecTemplateData struct {
	// PackageName is the Go package name for the generated file.
	PackageName string
	// ChecksumHeader is the checksum header line (e.g., "SourceChecksum: sha256:...")
	ChecksumHeader string
	// EngineName is the name of the engine.
	EngineName string
	// Properties contains all Spec properties (for backwards compatibility with simple schemas).
	Properties []PropertySchema
	// HasArrayOrMap indicates if any property is an array or map (needs fmt import).
	HasArrayOrMap   bool
	NeedsJSONImport bool
	// Registry provides access to all named schemas for multi-schema generation.
	// When Registry is set, templates can iterate over Registry.GetGenerationOrder()
	// to generate code for multiple schemas in dependency order.
	Registry *SchemaRegistry
	Types    []ForgeTypeDefinition
	// MainType is the name of the main entry point type (always "Spec").
	MainType string
	// SpecTypesContext holds external spec types info (nil when disabled).
	SpecTypesContext *SpecTypesContext
}

func GenerateSpecFileFromTypes(types []ForgeTypeDefinition, config *Config, checksum string, specTypesCtx *SpecTypesContext) ([]byte, error) {
	packageName := config.Generate.PackageName
	if specTypesCtx != nil {
		packageName = specTypesCtx.PackageName
	}

	data := SpecTemplateData{
		PackageName:    packageName,
		ChecksumHeader: ChecksumHeader(checksum),
		EngineName:     config.Name,
		Types:          types,
		MainType:       "Spec",
		NeedsJSONImport: slices.ContainsFunc(types, func(definition ForgeTypeDefinition) bool {
			return slices.ContainsFunc(definition.Properties, readsThroughJSON)
		}),
		SpecTypesContext: specTypesCtx,
	}

	tmpl, err := parseTemplate("spec.go.tmpl")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return buf.Bytes(), err
	}

	return formatted, nil
}

func readsThroughJSON(p ForgeProperty) bool {
	readByTheTemplate := []string{"[]string", "[]int", "map[string]string", "map[string]interface{}"}

	return (p.IsMap || p.IsArray) && !p.IsArrayOfRef && !slices.Contains(readByTheTemplate, p.GoType)
}
