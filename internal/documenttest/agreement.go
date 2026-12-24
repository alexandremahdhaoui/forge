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

package documenttest

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func RequireAgreement(t *testing.T, documentText, schema string, goType reflect.Type, tag string, keysOfOtherPrograms ...string) {
	t.Helper()

	document := documentcontroller.ReadDocument("document.yaml", documentText)
	require.Empty(t, document.Findings)
	require.Contains(t, document.Schemas, schema)

	disagreements := differences(document.Schemas[schema], goType, tag, "")
	require.Empty(t, slices.DeleteFunc(disagreements, func(one string) bool {
		return slices.Contains(keysOfOtherPrograms, one)
	}))
}

func differences(schema *documenttypes.Schema, goType reflect.Type, tag, field string) []string {
	for schema.Target != nil {
		schema = schema.Target
	}

	for goType.Kind() == reflect.Pointer {
		goType = goType.Elem()
	}

	if len(schema.OneOf) > 0 {
		var fewest []string

		for i, choice := range schema.OneOf {
			if found := differences(choice, goType, tag, field); i == 0 || len(found) < len(fewest) {
				fewest = found
			}
		}

		return fewest
	}

	expected := map[string][]reflect.Kind{
		"string":  {reflect.String},
		"boolean": {reflect.Bool},
		"integer": {reflect.Int},
		"number":  {reflect.Float64},
		"array":   {reflect.Slice},
		"object":  {reflect.Struct, reflect.Map},
	}[schema.Type]

	if !slices.Contains(expected, goType.Kind()) {
		return []string{fmt.Sprintf("%s: %s in the document, %s in Go", field, schema.Type, goType)}
	}

	switch goType.Kind() {
	case reflect.Slice:
		return differences(schema.Items, goType.Elem(), tag, field+"[]")
	case reflect.Map:
		if schema.AdditionalProperties == nil || goType.Elem().Kind() == reflect.Interface {
			return nil
		}

		return differences(schema.AdditionalProperties, goType.Elem(), tag, field+".*")
	case reflect.Struct:
		return differencesOfKeys(schema, goType, tag, field)
	default:
		return nil
	}
}

func differencesOfKeys(schema *documenttypes.Schema, goType reflect.Type, tag, field string) []string {
	var found []string

	inGo := map[string]reflect.Type{}

	for _, goField := range reflect.VisibleFields(goType) {
		name, options, _ := strings.Cut(goField.Tag.Get(tag), ",")

		if options == "inline" {
			if schema.AdditionalProperties == nil {
				found = append(found, field+": free keys only in Go")
			}

			continue
		}

		if name == "" {
			found = append(found, fmt.Sprintf("%s: the Go field %s has no name for %s", field, goField.Name, tag))
			continue
		}

		inGo[name] = goField.Type
	}

	for _, property := range schema.Properties {
		key := strings.TrimPrefix(field+"."+property.Name, ".")

		if goType, ok := inGo[property.Name]; ok {
			found = append(found, differences(property.Schema, goType, tag, key)...)
			delete(inGo, property.Name)
		} else {
			found = append(found, key+": only in the document")
		}
	}

	for name := range inGo {
		found = append(found, strings.TrimPrefix(field+"."+name, ".")+": only in Go")
	}

	slices.Sort(found)

	return found
}
