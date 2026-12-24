// Copyright 2025 Alexandre Mahdhaoui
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
	"slices"
	"sort"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

type ForgeTypeDefinition struct {
	Name               string
	JsonName           string
	Description        string
	Properties         []ForgeProperty
	IsUnion            bool
	UnionVariants      []string
	DiscriminatorField string
	IsEnum             bool
	EnumValues         []string
	IsMap              bool
	MapValueType       string
}

type ForgeProperty struct {
	Name          string
	JsonName      string
	GoType        string
	Description   string
	Required      bool
	Nullable      bool
	IsRef         bool
	RefType       string
	IsArray       bool
	ArrayItemType string
	IsArrayOfRef  bool
	IsMap         bool
	MapValueType  string
	IsEnum        bool
	IsEnumRef     bool
	EnumValues    []string
	IsPointer     bool
}

func LoadOpenAPISpec(path string) (*documenttypes.Document, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("loading OpenAPI spec from %s: %w", path, err)
	}

	document := documentcontroller.ReadDocument(path, string(content))

	refusals := make([]error, len(document.Findings))
	for i, finding := range document.Findings {
		refusals[i] = fmt.Errorf("%s:%d:%d: %s", finding.Path, finding.Line, finding.Column, finding.Message)
	}

	if len(refusals) > 0 {
		return nil, errors.Join(refusals...)
	}

	return document, nil
}

func targetOf(schema *documenttypes.Schema) *documenttypes.Schema {
	for schema != nil && schema.Target != nil {
		schema = schema.Target
	}

	return schema
}

func schemaToGoType(schema *documenttypes.Schema) string {
	schema = targetOf(schema)
	if schema == nil {
		return "interface{}"
	}

	switch schema.Type {
	case "array":
		return "[]" + schemaToGoType(schema.Items)
	case "object":
		if schema.AdditionalProperties != nil {
			return "map[string]" + schemaToGoType(schema.AdditionalProperties)
		}

		return "interface{}"
	case "string":
		return "string"
	case "integer":
		if schema.Format == "int32" || schema.Format == "int64" {
			return schema.Format
		}

		return "int"
	case "number":
		if schema.Format == "float" {
			return "float32"
		}

		return "float64"
	case "boolean":
		return "bool"
	default:
		return "interface{}"
	}
}

func namedGoType(schema *documenttypes.Schema) string {
	if schema != nil && schema.Ref != "" {
		return extractSchemaName(schema.Ref)
	}

	return schemaToGoType(schema)
}

func enumTexts(schema *documenttypes.Schema) []string {
	var texts []string

	for _, value := range schema.Enum {
		if value.Kind == documenttypes.String {
			texts = append(texts, value.Text)
		}
	}

	sort.Strings(texts)

	return texts
}

func ConvertSchemaProperty(name string, schema *documenttypes.Schema, required bool) ForgeProperty {
	prop := ForgeProperty{Name: toCamelCase(name), JsonName: name, Required: required}

	if schema.Ref != "" {
		prop.IsRef = true
		prop.RefType = extractSchemaName(schema.Ref)
		prop.GoType = prop.RefType

		if targetOf(schema).Nullable && !required {
			prop.Nullable = true
			prop.IsPointer = true
			prop.GoType = "*" + prop.GoType
		}

		return prop
	}

	prop.Description = schema.Description
	prop.Nullable = schema.Nullable
	prop.IsEnum = len(schema.Enum) > 0
	prop.EnumValues = enumTexts(schema)

	switch {
	case schema.Type == "array":
		prop.IsArray = true
		prop.IsArrayOfRef = schema.Items != nil && schema.Items.Ref != ""
		prop.ArrayItemType = namedGoType(schema.Items)
		prop.GoType = "[]" + prop.ArrayItemType
	case schema.Type == "object" && schema.AdditionalProperties != nil:
		prop.IsMap = true
		prop.MapValueType = namedGoType(schema.AdditionalProperties)
		prop.GoType = "map[string]" + prop.MapValueType
	default:
		prop.GoType = schemaToGoType(schema)

		if prop.Nullable && !required {
			prop.IsPointer = true
			prop.GoType = "*" + prop.GoType
		}
	}

	return prop
}

func ConvertSchemaToTypeDefinition(name string, schema *documenttypes.Schema) ForgeTypeDefinition {
	schema = targetOf(schema)
	td := ForgeTypeDefinition{Name: name, JsonName: name, Description: schema.Description}

	switch {
	case schema.Type == "object" && len(schema.Properties) == 0 && schema.AdditionalProperties != nil:
		td.IsMap = true
		td.MapValueType = namedGoType(schema.AdditionalProperties)
	case len(schema.OneOf) > 0:
		describeUnion(&td, schema)
	case len(schema.Enum) > 0:
		td.IsEnum = true
		td.EnumValues = enumTexts(schema)
	default:
		for _, property := range schema.Properties {
			td.Properties = append(td.Properties,
				ConvertSchemaProperty(property.Name, property.Schema, slices.Contains(schema.Required, property.Name)))
		}
	}

	return td
}

func describeUnion(td *ForgeTypeDefinition, schema *documenttypes.Schema) {
	td.IsUnion = true

	for _, variant := range schema.OneOf {
		if variant.Ref != "" {
			td.UnionVariants = append(td.UnionVariants, extractSchemaName(variant.Ref))
		}
	}

	sort.Strings(td.UnionVariants)

	if schema.Discriminator != nil {
		td.DiscriminatorField = schema.Discriminator.PropertyName
	}
}

func GenerateForgeTypes(document *documenttypes.Document, _ string) ([]ForgeTypeDefinition, error) {
	if len(document.Schemas) == 0 {
		return nil, fmt.Errorf("spec has no components/schemas")
	}

	if _, ok := document.Schemas["Spec"]; !ok {
		return nil, fmt.Errorf("spec must have a 'Spec' schema as the main entry point")
	}

	registry := NewSchemaRegistry()
	typeMap := make(map[string]ForgeTypeDefinition)

	for name, schema := range document.Schemas {
		td := ConvertSchemaToTypeDefinition(name, schema)
		typeMap[name] = td
		registry.Register(name, &NamedSchema{
			Name:       name,
			Properties: convertForgePropertiesToPropertySchemas(td.Properties),
		})
	}

	if err := registry.ComputeOrder(); err != nil {
		return nil, fmt.Errorf("computing generation order: %w", err)
	}

	types := make([]ForgeTypeDefinition, 0, len(typeMap))

	for _, name := range registry.GetGenerationOrder() {
		td := typeMap[name]
		updatePointerFlags(&td, registry.Get(name))

		for i := range td.Properties {
			td.Properties[i].IsEnumRef = td.Properties[i].IsRef && typeMap[td.Properties[i].RefType].IsEnum
		}

		types = append(types, td)
	}

	return types, nil
}

func convertForgePropertiesToPropertySchemas(props []ForgeProperty) []PropertySchema {
	result := make([]PropertySchema, 0, len(props))

	for _, fp := range props {
		ps := PropertySchema{Name: fp.JsonName, Type: "string", Required: fp.Required}

		if fp.IsRef {
			ps.Ref = "#/components/schemas/" + fp.RefType
		}

		if fp.IsArrayOfRef {
			ps.Type = "array"
			ps.Items = &PropertySchema{Ref: "#/components/schemas/" + fp.ArrayItemType}
		}

		result = append(result, ps)
	}

	return result
}

func updatePointerFlags(td *ForgeTypeDefinition, ns *NamedSchema) {
	for _, ps := range ns.Properties {
		index := slices.IndexFunc(td.Properties, func(prop ForgeProperty) bool { return prop.JsonName == ps.Name })
		prop := &td.Properties[index]

		if ps.UsePointer && prop.IsRef {
			prop.IsPointer = true
			prop.GoType = "*" + prop.RefType
		}

		if ps.Items != nil && ps.Items.UsePointer && prop.IsArrayOfRef {
			prop.GoType = "[]*" + prop.ArrayItemType
		}
	}
}

func ForgeTypesToSpecSchema(types []ForgeTypeDefinition) *SpecSchema {
	for _, t := range types {
		if t.Name == "Spec" {
			return &SpecSchema{
				Properties: forgePropertiesToPropertySchemas(t.Properties),
			}
		}
	}
	return &SpecSchema{}
}

func forgePropertiesToPropertySchemas(props []ForgeProperty) []PropertySchema {
	result := make([]PropertySchema, 0, len(props))
	for _, fp := range props {
		ps := PropertySchema{
			Name:        fp.JsonName,
			Description: fp.Description,
			Required:    fp.Required,
		}

		switch {
		case fp.IsRef:
			ps.Ref = "#/components/schemas/" + fp.RefType
		case fp.IsArray:
			ps.Type = "array"
			if fp.IsArrayOfRef {
				ps.Items = &PropertySchema{
					Ref: "#/components/schemas/" + fp.ArrayItemType,
				}
			} else {
				ps.Items = &PropertySchema{
					Type: fp.ArrayItemType,
				}
			}
		case fp.IsMap:
			ps.Type = "object"
			ps.AdditionalProperties = &PropertySchema{
				Type: fp.MapValueType,
			}
		case fp.IsEnum:
			ps.Type = "string"
			ps.Enum = fp.EnumValues
		default:
			switch fp.GoType {
			case "string", "*string":
				ps.Type = "string"
			case "int", "int32", "int64", "*int", "*int32", "*int64":
				ps.Type = "integer"
			case "float32", "float64", "*float32", "*float64":
				ps.Type = "number"
			case "bool", "*bool":
				ps.Type = "boolean"
			default:
				ps.Type = "string" // fallback
			}
		}

		result = append(result, ps)
	}
	return result
}
