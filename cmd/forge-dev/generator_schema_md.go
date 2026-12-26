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
	"fmt"
	"path"
)

type SchemaMDTemplateData struct {
	EngineName  string
	Description string
	Properties  []PropertyDoc
	SpecName    string
	SpecURL     string
}

type PropertyDoc struct {
	Name        string
	Type        string
	Required    bool
	Description string
	Default     string
}

func GenerateSchemaMD(schema *SpecSchema, config *Config) ([]byte, error) {
	properties := make([]PropertyDoc, 0, len(schema.Properties))
	for _, prop := range schema.Properties {
		properties = append(properties, PropertyDoc{
			Name:        prop.Name,
			Type:        propertyTypeToString(prop),
			Required:    prop.Required,
			Description: prop.Description,
			Default:     defaultValueToString(prop.Default),
		})
	}

	data := SchemaMDTemplateData{
		EngineName:  config.Name,
		Description: config.Description,
		Properties:  properties,
	}

	if config.declaresOpenAPI() {
		data.SpecName = path.Base(config.OpenAPI.SpecPath)
		data.SpecURL = path.Join("..", config.OpenAPI.SpecPath)
	}

	tmpl, err := parseTemplate("schema.md.tmpl")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

func propertyTypeToString(prop PropertySchema) string {
	switch prop.Type {
	case "string":
		if len(prop.Enum) > 0 {
			return "string (enum)"
		}
		return "string"
	case "boolean":
		return "boolean"
	case "integer":
		return "integer"
	case "number":
		return "number"
	case "array":
		if prop.Items != nil {
			return fmt.Sprintf("array of %s", propertyTypeToString(*prop.Items))
		}
		return "array"
	case "object":
		if prop.AdditionalProperties != nil {
			return fmt.Sprintf("map[string]%s", propertyTypeToString(*prop.AdditionalProperties))
		}
		return "object"
	default:
		return prop.Type
	}
}

func defaultValueToString(value interface{}) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%v", value)
}
