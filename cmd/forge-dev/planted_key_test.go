//go:build unit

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
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

const plantedKey = "plantedKey"

type plantedSpec struct {
	place string
	spec  any
}

func sampleOf(schema *documenttypes.Schema) any {
	schema = targetOf(schema)

	switch {
	case len(schema.Enum) > 0:
		return schema.Enum[0].Text
	case schema.Type == "array":
		return []any{sampleOf(schema.Items)}
	case schema.Type == "integer":
		return 1
	case schema.Type == "number":
		return 1.5
	case schema.Type == "boolean":
		return true
	case schema.Type == "object":
		return sampleObject(schema)
	default:
		return "x"
	}
}

func sampleObject(schema *documenttypes.Schema) map[string]any {
	object := map[string]any{}

	for _, property := range schema.Properties {
		if slices.Contains(schema.Required, property.Name) {
			object[property.Name] = sampleOf(property.Schema)
		}
	}

	return object
}

func wrongValue(free *documenttypes.Schema) any {
	if free != nil && free.Type == "integer" {
		return "x"
	}

	return 1
}

func plantedSpecs(schema *documenttypes.Schema, place string, depth int) []plantedSpec {
	schema = targetOf(schema)
	if depth > 6 {
		return nil
	}

	var planted []plantedSpec

	switch schema.Type {
	case "array":
		for _, inner := range plantedSpecs(schema.Items, place+"[0]", depth+1) {
			planted = append(planted, plantedSpec{place: inner.place, spec: []any{inner.spec}})
		}
	case "object":
		if free := targetOf(schema.AdditionalProperties); free == nil || free.Type != "" {
			object := sampleObject(schema)
			object[plantedKey] = wrongValue(free)
			planted = append(planted, plantedSpec{place: place, spec: object})
		}

		for _, property := range schema.Properties {
			for _, inner := range plantedSpecs(property.Schema, place+"."+property.Name, depth+1) {
				object := sampleObject(schema)
				object[property.Name] = inner.spec
				planted = append(planted, plantedSpec{place: inner.place, spec: object})
			}
		}
	}

	return planted
}

func TestEveryObjectOfEveryEngineRefusesAWrongKey(t *testing.T) {
	paths, err := filepath.Glob("../*/spec.openapi.yaml")
	require.NoError(t, err)
	require.NotEmpty(t, paths)

	refused := 0

	for _, path := range paths {
		content, err := os.ReadFile(path)
		require.NoError(t, err)

		document := documentcontroller.ReadDocument(path, string(content))
		require.Empty(t, document.Findings)

		for _, planted := range plantedSpecs(document.Schemas["Spec"], "spec", 0) {
			mistakes := engineframework.ValidateSpec(string(content), planted.spec.(map[string]any)).Errors

			if assert.Len(t, mistakes, 1, "%s %s", path, planted.place) {
				assert.Equal(t, planted.place+"."+plantedKey, mistakes[0].Field)
			}

			refused++
		}
	}

	t.Logf("%d engines refuse a wrong key at %d places", len(paths), refused)
	assert.Greater(t, refused, len(paths))
}
