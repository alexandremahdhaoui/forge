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

package documentcontroller

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

const schemaAddress = "#/components/schemas/"

var schemaTypes = []string{"array", "boolean", "integer", "number", "object", "string"}

var wordsWithoutCheck = map[string]bool{
	"title": true, "default": true, "example": true, "examples": true,
	"deprecated": true, "readOnly": true, "writeOnly": true, "externalDocs": true,
}

var discriminatorWords = []string{"mapping", "propertyName"}

var operationMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type reference struct {
	from   *documenttypes.Schema
	target **documenttypes.Schema
	name   string
	owner  string
	field  string
	node   *yaml.Node
}

type documentReader struct {
	text
	document   *documenttypes.Document
	owner      string
	references []reference
	read       map[*yaml.Node]*documenttypes.Schema
	keys       map[*yaml.Node]*yaml.Node
}

func ReadDocument(address, content string) *documenttypes.Document {
	written, roots, broken := readYAML(address, content)
	reader := &documentReader{
		text:     written,
		document: &documenttypes.Document{Address: address, Schemas: map[string]*documenttypes.Schema{}, Findings: broken},
		read:     map[*yaml.Node]*documenttypes.Schema{},
		keys:     map[*yaml.Node]*yaml.Node{},
	}

	if broken == nil {
		reader.readRoot(followed(roots[0]))
		reader.connect()
		reader.refuseCircles()
		reader.document.Findings = sorted(reader.document.Findings)
	}

	return reader.document
}

func (r *documentReader) readRoot(root *yaml.Node) {
	parts := r.object(root, "")

	if _, ok := parts["openapi"]; !ok {
		r.refuse(root, "openapi", missingKeyMessage("openapi"))
	}

	schemas := r.object(r.object(parts["components"], "components")["schemas"], "components.schemas")
	for _, name := range slices.Sorted(maps.Keys(schemas)) {
		r.owner = name
		r.document.Schemas[name] = r.schema(schemas[name], "components.schemas."+name)
	}

	paths := r.object(parts["paths"], "paths")
	for _, path := range slices.Sorted(maps.Keys(paths)) {
		r.readOperations(path, r.object(paths[path], "paths."+path))
	}
}

func (r *documentReader) readOperations(path string, item map[string]*yaml.Node) {
	for _, method := range slices.Sorted(slices.Values(operationMethods)) {
		if node, ok := item[method]; ok {
			field := "paths." + path + "." + method
			r.document.Operations = append(r.document.Operations, documenttypes.Operation{
				Method: strings.ToUpper(method),
				Path:   path,
				ID:     r.word(r.object(node, field)["operationId"], field+".operationId"),
			})
		}
	}
}

func (r *documentReader) refuse(node *yaml.Node, field, message string) {
	at, ok := r.placeOf(node)
	if key := r.keys[node]; !ok && key != nil {
		at, ok = r.placeOf(key)
	}

	if !ok {
		at, ok = r.firstPlaceIn(node)
	}

	if !ok {
		at = place{line: max(node.Line, 1), column: max(node.Column, 1), end: max(node.Column, 1)}
	}

	r.document.Findings = append(r.document.Findings, r.finding(at, documenttypes.RuleDocument, field, message))
}

func (r *documentReader) hasType(node *yaml.Node, field, kind string) bool {
	if fits(node, kind) {
		return true
	}

	r.refuse(node, field, r.wrongTypeMessage(node, kind))

	return false
}

func (r *documentReader) object(node *yaml.Node, field string) map[string]*yaml.Node {
	parts := map[string]*yaml.Node{}
	if node == nil {
		return parts
	}

	node = followed(node)
	if !r.hasType(node, field, "object") {
		return parts
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := followed(node.Content[i])
		if _, twice := parts[key.Value]; twice {
			r.refuse(key, joined(field, key.Value), duplicateKeyMessage(key.Value))
		}

		value := followed(node.Content[i+1])
		parts[key.Value] = value
		r.keys[value] = key
	}

	return parts
}

func (r *documentReader) list(node *yaml.Node, field string) []*yaml.Node {
	if !r.hasType(node, field, "array") {
		return nil
	}

	entries := make([]*yaml.Node, len(node.Content))
	for i, entry := range node.Content {
		entries[i] = followed(entry)
	}

	return entries
}

func (r *documentReader) word(node *yaml.Node, field string) string {
	if node == nil || !r.hasType(node, field, "string") {
		return ""
	}

	return node.Value
}

func (r *documentReader) name(node *yaml.Node, field string) string {
	if node != nil && fits(node, "string") && node.Value == "" {
		r.refuse(node, field, lengthMessage("character", "characters", 0, "least", 1))
	}

	return r.word(node, field)
}

func (r *documentReader) count(node *yaml.Node, field string) *int {
	number, err := strconv.Atoi(node.Value)
	if !fits(node, "integer") || err != nil || strings.HasPrefix(node.Value, "-") {
		found := r.found(node, readsAsText(node))
		r.refuse(node, field, fmt.Sprintf("expected an integer from 0 to %d but found %s", math.MaxInt64, found))

		return nil
	}

	return &number
}

func (r *documentReader) flag(node *yaml.Node, field string) bool {
	return r.hasType(node, field, "boolean") && strings.EqualFold(node.Value, "true")
}

func (r *documentReader) schemas(node *yaml.Node, field string) []*documenttypes.Schema {
	entries := r.list(node, field)
	parts := make([]*documenttypes.Schema, len(entries))

	for i, entry := range entries {
		parts[i] = r.schema(entry, fmt.Sprintf("%s[%d]", field, i))
	}

	return parts
}

func (r *documentReader) schema(node *yaml.Node, field string) *documenttypes.Schema {
	if known, ok := r.read[node]; ok {
		return known
	}

	schema := &documenttypes.Schema{}
	r.read[node] = schema

	words := r.object(node, field)
	for _, word := range slices.Sorted(maps.Keys(words)) {
		r.readWord(schema, node, word, words, joined(field, word))
	}

	return schema
}

func (r *documentReader) readWord(schema *documenttypes.Schema, node *yaml.Node, word string, words map[string]*yaml.Node, field string) {
	value := words[word]

	switch word {
	case "$ref":
		schema.Ref = r.word(value, field)
		r.refer(schema, &schema.Target, value, field)
	case "type":
		if one := typeBesideNull(value); one != nil {
			value = one
			schema.Nullable = true
		}

		schema.Type = r.word(value, field)
		if fits(value, "string") && !slices.Contains(schemaTypes, schema.Type) {
			r.refuse(value, field, unknownMessage("type", schema.Type, schemaTypes))
		}
	case "description":
		schema.Description = r.word(value, field)
	case "format":
		schema.Format = r.word(value, field)
	case "nullable":
		schema.Nullable = r.flag(value, field)
	case "properties":
		schema.Properties = r.properties(value, field)
	case "required":
		for i, entry := range r.list(value, field) {
			schema.Required = append(schema.Required, r.word(entry, fmt.Sprintf("%s[%d]", field, i)))
		}
	case "additionalProperties":
		schema.AdditionalProperties = r.freeKeys(value, field)
	case "items":
		schema.Items = r.schema(value, field)
	case "enum":
		for _, entry := range r.list(value, field) {
			schema.Enum = append(schema.Enum, scalarOf(entry))
		}
	case "allOf":
		schema.AllOf = r.schemas(value, field)
	case "oneOf":
		schema.OneOf = r.schemas(value, field)
	case "discriminator":
		schema.Discriminator = r.discriminator(schema, value, words["oneOf"], field)
	case "pattern":
		schema.Pattern = r.pattern(value, field)
	case "minimum":
		schema.Minimum = r.bound(value, words["exclusiveMinimum"], field)
	case "maximum":
		schema.Maximum = r.bound(value, words["exclusiveMaximum"], field)
	case "exclusiveMinimum", "exclusiveMaximum":
		r.flag(value, field)
	case "minLength":
		schema.MinLength = r.count(value, field)
	case "maxLength":
		schema.MaxLength = r.count(value, field)
	case "minItems":
		schema.MinItems = r.count(value, field)
	case "maxItems":
		schema.MaxItems = r.count(value, field)
	case "x-defines":
		schema.Defines = r.name(value, field)
	case "x-refers":
		schema.Refers = r.name(value, field)
	case "x-spec-of":
		schema.SpecOf = r.name(value, field)
	default:
		if !wordsWithoutCheck[word] && !strings.HasPrefix(word, "x-") {
			r.refuse(keyOf(node, word), field, "unsupported keyword "+quoted(word))
		}
	}
}

func typeBesideNull(value *yaml.Node) *yaml.Node {
	if value.Kind != yaml.SequenceNode || len(value.Content) != 2 {
		return nil
	}

	null := documenttypes.Scalar{Kind: documenttypes.String, Text: "null"}
	left, right := followed(value.Content[0]), followed(value.Content[1])

	switch {
	case scalarOf(left) == null:
		return right
	case scalarOf(right) == null:
		return left
	default:
		return nil
	}
}

func keyOf(node *yaml.Node, name string) *yaml.Node {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if key := followed(node.Content[i]); key.Value == name {
			return key
		}
	}

	return node
}

func (r *documentReader) properties(node *yaml.Node, field string) []documenttypes.Property {
	parts := r.object(node, field)
	properties := make([]documenttypes.Property, 0, len(parts))

	for _, name := range slices.Sorted(maps.Keys(parts)) {
		properties = append(properties, documenttypes.Property{Name: name, Schema: r.schema(parts[name], joined(field, name))})
	}

	return properties
}

func (r *documentReader) freeKeys(node *yaml.Node, field string) *documenttypes.Schema {
	if scalarOf(node).Kind != documenttypes.Boolean {
		return r.schema(node, field)
	}

	if !r.flag(node, field) {
		return nil
	}

	return &documenttypes.Schema{}
}

func (r *documentReader) bound(value, exclusive *yaml.Node, field string) *documenttypes.Bound {
	if !r.hasType(value, field, "number") {
		return nil
	}

	return &documenttypes.Bound{Text: value.Value, Exclusive: exclusive != nil && strings.EqualFold(exclusive.Value, "true")}
}

func (r *documentReader) pattern(node *yaml.Node, field string) string {
	pattern := r.word(node, field)

	if err := readPattern(pattern); err != nil {
		r.refuse(node, field, fmt.Sprintf("invalid pattern %s %v", quoted(pattern), err))
	}

	return pattern
}

func (r *documentReader) discriminator(schema *documenttypes.Schema, node, oneOf *yaml.Node, field string) *documenttypes.Discriminator {
	parts := r.object(node, field)
	discriminator := &documenttypes.Discriminator{PropertyName: r.name(parts["propertyName"], field+".propertyName")}

	if fits(node, "object") && parts["propertyName"] == nil {
		r.refuse(node, field+".propertyName", missingKeyMessage("propertyName"))
	}

	for word := range parts {
		if !slices.Contains(discriminatorWords, word) {
			r.refuse(keyOf(node, word), joined(field, word), unknownMessage("key", word, discriminatorWords))
		}
	}

	if mapping, ok := parts["mapping"]; ok {
		targets := r.object(mapping, field+".mapping")
		discriminator.Kinds = make([]documenttypes.Kind, 0, len(targets))

		for _, name := range writtenKeys(mapping) {
			discriminator.Kinds = append(discriminator.Kinds, documenttypes.Kind{Name: name})
			r.refer(schema, &discriminator.Kinds[len(discriminator.Kinds)-1].Schema, targets[name], joined(field+".mapping", name))
		}

		return discriminator
	}

	if oneOf == nil {
		return discriminator
	}

	choices := strings.TrimSuffix(field, "discriminator") + "oneOf"
	for i, choice := range r.list(oneOf, choices) {
		choiceField := fmt.Sprintf("%s[%d]", choices, i)
		name := strings.TrimPrefix(r.word(r.object(choice, choiceField)["$ref"], choiceField), schemaAddress)

		if name == "" {
			r.refuse(choice, choiceField, "a choice with a discriminator needs a name, write its schema below components.schemas and refer to it")
			continue
		}

		discriminator.Kinds = append(discriminator.Kinds, documenttypes.Kind{Name: name, Schema: r.schema(choice, choiceField)})
	}

	return discriminator
}

func writtenKeys(node *yaml.Node) []string {
	var keys []string

	for i := 0; i+1 < len(node.Content); i += 2 {
		if key := followed(node.Content[i]).Value; !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	return keys
}

func (r *documentReader) refer(from *documenttypes.Schema, target **documenttypes.Schema, node *yaml.Node, field string) {
	if name := r.word(node, field); fits(node, "string") {
		r.references = append(r.references, reference{
			from: from, target: target, name: strings.TrimPrefix(name, schemaAddress), owner: r.owner, field: field, node: node,
		})
	}
}

func (r *documentReader) connect() {
	names := slices.Sorted(maps.Keys(r.document.Schemas))

	for _, ref := range r.references {
		schema, ok := r.document.Schemas[ref.name]
		if !ok {
			r.refuse(ref.node, ref.field, unknownMessage("schema", ref.name, names))
			continue
		}

		*ref.target = schema
	}
}

func (r *documentReader) refuseCircles() {
	for _, ref := range r.references {
		if *ref.target != nil && reaches(*ref.target, ref.from, map[*documenttypes.Schema]bool{}) {
			r.refuse(ref.node, ref.field, fmt.Sprintf("schema %s only refers to itself, add a type", quoted(ref.owner)))
		}
	}
}

func reaches(from, wanted *documenttypes.Schema, seen map[*documenttypes.Schema]bool) bool {
	if from == wanted {
		return true
	}

	if from == nil || seen[from] {
		return false
	}

	seen[from] = true
	next := slices.Concat([]*documenttypes.Schema{from.Target}, from.AllOf, from.OneOf)

	if from.Discriminator != nil {
		for _, kind := range from.Discriminator.Kinds {
			next = append(next, kind.Schema)
		}
	}

	return slices.ContainsFunc(next, func(schema *documenttypes.Schema) bool { return reaches(schema, wanted, seen) })
}
