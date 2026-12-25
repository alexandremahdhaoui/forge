//go:build unit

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
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func writeSpec(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "spec.openapi.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	return path
}

func loadSchemas(t *testing.T, schemas string) *documenttypes.Document {
	t.Helper()

	document, err := LoadOpenAPISpec(newCellFiles(nil), writeSpec(t, "openapi: 3.0.3\ncomponents:\n  schemas:\n"+schemas))
	require.NoError(t, err)

	return document
}

func TestLoadOpenAPISpec(t *testing.T) {
	document := loadSchemas(t, `
    Spec:
      type: object
      properties:
        name:
          type: string
`)
	assert.Contains(t, document.Schemas, "Spec")

	_, err := LoadOpenAPISpec(newCellFiles(nil), "/nonexistent/path/spec.yaml")
	assert.ErrorContains(t, err, "/nonexistent/path/spec.yaml")

	for name, test := range map[string]struct{ content, want string }{
		"a broken file":              {"invalid: yaml: content: [", "yaml"},
		"a file without a version":   {"components:\n  schemas:\n    Spec:\n      type: object\n", `:1:1: the key "openapi" is missing, add openapi`},
		"a word that nobody checks":  {"openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      not: {}\n", `:5:7: no reader checks the word "not", remove not`},
		"a reference without target": {"openapi: 3.0.3\ncomponents:\n  schemas:\n    Spec:\n      $ref: '#/components/schemas/Spce'\n", `the schema "Spce" is unknown, the schemas are Spec, write Spec`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := LoadOpenAPISpec(newCellFiles(nil), writeSpec(t, test.content))
			assert.ErrorContains(t, err, test.want)
		})
	}
}

func TestConvertSchemaProperty(t *testing.T) {
	for _, test := range []struct {
		name, schema string
		required     bool
		want         ForgeProperty
	}{
		{"a text", "type: string\ndescription: A field", true, ForgeProperty{GoType: "string", Description: "A field", Required: true}},
		{"an integer", "type: integer", false, ForgeProperty{GoType: "int"}},
		{"an integer with 32 bits", "type: integer\nformat: int32", false, ForgeProperty{GoType: "int32"}},
		{"an integer with 64 bits", "type: integer\nformat: int64", false, ForgeProperty{GoType: "int64"}},
		{"a switch", "type: boolean", false, ForgeProperty{GoType: "bool"}},
		{"a number", "type: number", false, ForgeProperty{GoType: "float64"}},
		{"a number with 32 bits", "type: number\nformat: float", false, ForgeProperty{GoType: "float32"}},
		{"a list of texts", "type: array\nitems:\n  type: string", false, ForgeProperty{GoType: "[]string", IsArray: true, ArrayItemType: "string"}},
		{"a list without items", "type: array", false, ForgeProperty{GoType: "[]interface{}", IsArray: true, ArrayItemType: "interface{}"}},
		{"a list of a named schema", "type: array\nitems:\n  $ref: '#/components/schemas/VMResource'", false, ForgeProperty{GoType: "[]VMResource", IsArray: true, IsArrayOfRef: true, ArrayItemType: "VMResource"}},
		{"a map of texts", "type: object\nadditionalProperties:\n  type: string", false, ForgeProperty{GoType: "map[string]string", IsMap: true, MapValueType: "string"}},
		{"a map of lists", "type: object\nadditionalProperties:\n  type: array\n  items:\n    type: string", false, ForgeProperty{GoType: "map[string][]string", IsMap: true, MapValueType: "[]string"}},
		{"a map of a named schema", "type: object\nadditionalProperties:\n  $ref: '#/components/schemas/VMResource'", false, ForgeProperty{GoType: "map[string]VMResource", IsMap: true, MapValueType: "VMResource"}},
		{"a map of every value", "type: object\nadditionalProperties: true", false, ForgeProperty{GoType: "map[string]interface{}", IsMap: true, MapValueType: "interface{}"}},
		{"an object with keys", "type: object\nproperties:\n  a:\n    type: string", false, ForgeProperty{GoType: "interface{}"}},
		{"a value without a type", "{}", false, ForgeProperty{GoType: "interface{}"}},
		{"a named schema", "$ref: '#/components/schemas/VMResource'", true, ForgeProperty{GoType: "VMResource", IsRef: true, RefType: "VMResource", Required: true}},
		{"an optional named schema that is nullable", "$ref: '#/components/schemas/DHCPSpec'", false, ForgeProperty{GoType: "*DHCPSpec", IsRef: true, RefType: "DHCPSpec", Nullable: true, IsPointer: true}},
		{"a required named schema that is nullable", "$ref: '#/components/schemas/DHCPSpec'", true, ForgeProperty{GoType: "DHCPSpec", IsRef: true, RefType: "DHCPSpec", Required: true}},
		{"a list of values in the order of the alphabet", "type: string\nenum:\n  - pending\n  - running\n  - completed", false, ForgeProperty{GoType: "string", IsEnum: true, EnumValues: []string{"completed", "pending", "running"}}},
		{"an optional text that is nullable", "type: string\nnullable: true", false, ForgeProperty{GoType: "*string", Nullable: true, IsPointer: true}},
		{"a required text that is nullable", "type: string\nnullable: true", true, ForgeProperty{GoType: "string", Nullable: true, Required: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			document := loadSchemas(t, `
    VMResource:
      type: object
    DHCPSpec:
      type: object
      nullable: true
    Spec:
      type: object
      properties:
        some_field:
          `+strings.ReplaceAll(test.schema, "\n", "\n          ")+"\n")

			test.want.Name, test.want.JsonName = "SomeField", "some_field"
			assert.Equal(t, test.want, ConvertSchemaProperty("some_field", document.Schemas["Spec"].Properties[0].Schema, test.required))
		})
	}
}

func TestConvertSchemaToTypeDefinition(t *testing.T) {
	document := loadSchemas(t, `
    Simple:
      type: object
      description: A simple object
      required:
        - name
      properties:
        name:
          type: string
        count:
          type: integer
    Union:
      description: A union type
      oneOf:
        - $ref: '#/components/schemas/TypeB'
        - $ref: '#/components/schemas/TypeA'
      discriminator:
        propertyName: kind
        mapping:
          a: '#/components/schemas/TypeA'
          b: '#/components/schemas/TypeB'
    TypeA:
      type: object
    TypeB:
      type: object
    Color:
      type: string
      enum:
        - red
        - green
        - blue
    Labels:
      type: object
      additionalProperties:
        type: string
    Other:
      $ref: '#/components/schemas/Color'
`)

	for name, want := range map[string]ForgeTypeDefinition{
		"Simple": {Description: "A simple object", Properties: []ForgeProperty{
			{Name: "Count", JsonName: "count", GoType: "int"},
			{Name: "Name", JsonName: "name", GoType: "string", Required: true},
		}},
		"Union":  {Description: "A union type", IsUnion: true, UnionVariants: []string{"TypeA", "TypeB"}, DiscriminatorField: "kind"},
		"TypeA":  {},
		"Color":  {IsEnum: true, EnumValues: []string{"blue", "green", "red"}},
		"Labels": {IsMap: true, MapValueType: "string"},
		"Other":  {IsEnum: true, EnumValues: []string{"blue", "green", "red"}},
	} {
		t.Run(name, func(t *testing.T) {
			want.Name, want.JsonName = name, name
			assert.Equal(t, want, ConvertSchemaToTypeDefinition(name, document.Schemas[name]))
		})
	}
}

func generatedTypes(t *testing.T, schemas string) ([]string, map[string]string) {
	t.Helper()

	types, err := GenerateForgeTypes(loadSchemas(t, schemas), "main")
	require.NoError(t, err)

	names := make([]string, len(types))
	goTypes := map[string]string{}

	for i, td := range types {
		names[i] = td.Name

		for _, property := range td.Properties {
			goTypes[td.Name+"."+property.JsonName] = property.GoType
		}
	}

	return names, goTypes
}

func TestGenerateForgeTypesWritesASchemaBeforeItsUsers(t *testing.T) {
	names, _ := generatedTypes(t, `
    Spec:
      type: object
      properties:
        b:
          $ref: '#/components/schemas/B'
        c:
          $ref: '#/components/schemas/C'
    B:
      type: object
      properties:
        d:
          $ref: '#/components/schemas/D'
    C:
      type: object
      properties:
        d:
          $ref: '#/components/schemas/D'
    D:
      type: object
      properties:
        value:
          type: string
`)

	assert.Len(t, names, 4)
	assert.Equal(t, "D", names[0])
	assert.Equal(t, "Spec", names[3])
}

func TestGenerateForgeTypesUsesPointersInsideACircle(t *testing.T) {
	names, goTypes := generatedTypes(t, `
    Spec:
      type: object
      properties:
        root:
          $ref: '#/components/schemas/Node'
        parent:
          $ref: '#/components/schemas/Parent'
    Node:
      type: object
      properties:
        children:
          type: array
          items:
            $ref: '#/components/schemas/Node'
    Parent:
      type: object
      properties:
        child:
          $ref: '#/components/schemas/Child'
    Child:
      type: object
      properties:
        parent:
          $ref: '#/components/schemas/Parent'
`)

	assert.True(t, slices.Contains(names, "Child"))
	assert.Equal(t, map[string]string{
		"Spec.root": "Node", "Spec.parent": "Parent",
		"Node.children": "[]*Node", "Parent.child": "*Child", "Child.parent": "*Parent",
	}, goTypes)
}

func TestGenerateForgeTypesUsesAPointerForANullableSchema(t *testing.T) {
	_, goTypes := generatedTypes(t, `
    Spec:
      type: object
      properties:
        dhcp:
          $ref: '#/components/schemas/DHCPSpec'
    DHCPSpec:
      type: object
      nullable: true
      properties:
        enabled:
          type: boolean
`)

	assert.Equal(t, "*DHCPSpec", goTypes["Spec.dhcp"])
}

func TestGenerateForgeTypesRefusesADocumentWithoutSpec(t *testing.T) {
	_, err := GenerateForgeTypes(loadSchemas(t, "    Config:\n      type: object\n"), "main")
	assert.ErrorContains(t, err, "'Spec'")

	empty, err := LoadOpenAPISpec(newCellFiles(nil), writeSpec(t, "openapi: 3.0.3\n"))
	require.NoError(t, err)

	_, err = GenerateForgeTypes(empty, "main")
	assert.ErrorContains(t, err, "components/schemas")
}
