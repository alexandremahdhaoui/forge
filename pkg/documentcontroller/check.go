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
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

const engineSchema = "Spec"

type Documents func(address string) (*documenttypes.Document, error)

type nameUse struct {
	set, name string
	finding   documenttypes.Finding
}

type answers struct {
	findings []documenttypes.Finding
	names    map[string]map[string]bool
	uses     []nameUse
}

type visit struct {
	value  *yaml.Node
	schema *documenttypes.Schema
	owners string
}

type schemaPair struct {
	left, right *documenttypes.Schema
}

type checker struct {
	text
	documents Documents
	answers   *answers
	visited   map[visit]bool
	pairs     map[schemaPair]*documenttypes.Schema
}

type position struct {
	keyAbove place
	hasKey   bool
	parent   *yaml.Node
	owners   map[string]string
	field    string
}

var topOfFile = position{keyAbove: place{line: 1, column: 1, end: 1}}

func Check(sources []documenttypes.Source, documents Documents) []documenttypes.Finding {
	all := &answers{names: map[string]map[string]bool{}}

	for _, source := range sources {
		all.findings = append(all.findings, source.Document.Findings...)
	}

	if len(all.findings) > 0 {
		return sorted(all.findings)
	}

	for _, source := range sources {
		written, roots, broken := readYAML(source.Path, source.Text)
		all.findings = append(all.findings, broken...)

		c := &checker{
			text: written, documents: documents, answers: all,
			visited: map[visit]bool{}, pairs: map[schemaPair]*documenttypes.Schema{},
		}

		for _, root := range roots {
			c.checkRoot(root, source)
			c.checkForms(root, topOfFile)
		}
	}

	for _, use := range all.uses {
		if !all.names[use.set][use.name] {
			use.finding.Message = unknownNameMessage(use.set, use.name, slices.Sorted(maps.Keys(all.names[use.set])))
			all.findings = append(all.findings, use.finding)
		}
	}

	return sorted(all.findings)
}

func CheckValue(document *documenttypes.Document, schema string, value any) []documenttypes.Finding {
	written, err := json.Marshal(value)
	if err != nil {
		return []documenttypes.Finding{{Rule: documenttypes.RuleSyntax, Message: fmt.Sprintf("writing the value as JSON: %v", err)}}
	}

	return Check([]documenttypes.Source{{Text: string(written), Document: document, Schema: schema}}, nil)
}

func sorted(findings []documenttypes.Finding) []documenttypes.Finding {
	slices.SortStableFunc(findings, func(a, b documenttypes.Finding) int {
		return cmp.Or(
			cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Message, b.Message),
		)
	})

	return slices.CompactFunc(findings, func(a, b documenttypes.Finding) bool {
		a.Field, b.Field = "", ""
		return a == b
	})
}

func (c *checker) checkRoot(root *yaml.Node, source documenttypes.Source) {
	at := topOfFile

	schema, ok := source.Document.Schemas[source.Schema]
	if !ok {
		names := slices.Sorted(maps.Keys(source.Document.Schemas))
		c.report(at.keyAbove, documenttypes.RuleDocument, "", unknownMessage("schema", source.Schema, names))

		return
	}

	c.check(root, schema, at)
}

func (c *checker) report(at place, rule documenttypes.Rule, field, message string) {
	c.answers.findings = append(c.answers.findings, c.finding(at, rule, field, message))
}

func (c *checker) reportValue(value *yaml.Node, at position, rule documenttypes.Rule, message string) {
	c.report(c.markOf(value, at), rule, at.field, message)
}

func (c *checker) markOf(value *yaml.Node, at position) place {
	if own, ok := c.placeOf(value); ok {
		return own
	}

	if first, ok := c.firstPlaceIn(value); ok && !at.hasKey {
		return first
	}

	return at.keyAbove
}

func (c *checker) check(value *yaml.Node, schema *documenttypes.Schema, at position) {
	value = followed(value)

	if value.Anchor != "" {
		key := visit{value: value, schema: schema, owners: fmt.Sprint(at.owners)}
		if c.visited[key] {
			return
		}

		c.visited[key] = true
	}

	schema = c.effective(schema)

	if len(schema.OneOf) > 0 && (scalarOf(value).Kind != documenttypes.Null || !schema.Nullable) {
		c.checkChoice(value, schema, at)
		return
	}

	kind := kindOf(schema)

	if scalarOf(value).Kind == documenttypes.Null && (schema.Nullable || kind == "" && len(schema.Enum) == 0) {
		return
	}

	if kind != "" && !fits(value, kind) {
		c.reportValue(value, at, documenttypes.RuleWrongType, wrongTypeMessage(value, kind))
		return
	}

	switch {
	case value.Kind == yaml.ScalarNode:
		c.checkScalar(value, schema, at)
	case value.Kind == yaml.SequenceNode && kind == "array":
		c.checkList(value, schema, at)
	case value.Kind == yaml.MappingNode && kind == "object":
		c.checkObject(value, schema, at)
	}
}

func kindOf(schema *documenttypes.Schema) string {
	switch {
	case schema.Type != "":
		return schema.Type
	case len(schema.Properties) > 0 || schema.AdditionalProperties != nil:
		return "object"
	case schema.Items != nil:
		return "array"
	default:
		return ""
	}
}

func fits(value *yaml.Node, kind string) bool {
	switch kind {
	case "object":
		return value.Kind == yaml.MappingNode
	case "array":
		return value.Kind == yaml.SequenceNode
	case "number":
		return scalarOf(value).Kind == documenttypes.Number || scalarOf(value).Kind == documenttypes.Integer
	default:
		return string(scalarOf(value).Kind) == kind
	}
}

func (c *checker) checkScalar(value *yaml.Node, schema *documenttypes.Schema, at position) {
	scalar := scalarOf(value)

	if len(schema.Enum) > 0 && !slices.ContainsFunc(schema.Enum, func(allowed documenttypes.Scalar) bool { return sameScalar(scalar, allowed) }) {
		allowed := make([]string, len(schema.Enum))
		for i, entry := range schema.Enum {
			allowed[i] = entry.Text
		}

		c.reportValue(value, at, documenttypes.RuleUnknownValue, unknownMessage("value", scalar.Text, allowed))
	}

	if scalar.Kind != documenttypes.String {
		c.checkNumber(value, scalar, schema, at)
		return
	}

	length := utf8.RuneCountInString(scalar.Text)
	c.checkLength(value, "text", "character", "characters", length, schema.MinLength, schema.MaxLength, at)

	if schema.Pattern != "" && !regexp.MustCompile(schema.Pattern).MatchString(scalar.Text) {
		c.reportValue(value, at, documenttypes.RulePattern, patternMessage(value, schema.Pattern))
	}

	mark := c.markOf(value, at)
	c.name(scalar.Text, schema, at, mark)

	if schema.Format == "engine" && c.documents != nil {
		if _, err := c.engine(scalar.Text); err != nil {
			c.report(mark, documenttypes.RuleUnknownEngine, at.field, err.Error())
		}
	}
}

func sameScalar(left, right documenttypes.Scalar) bool {
	if order, ok := compareNumbers(left.Text, right.Text); ok && isNumeric(left) && isNumeric(right) {
		return order == 0
	}

	return left == right
}

func isNumeric(scalar documenttypes.Scalar) bool {
	return scalar.Kind == documenttypes.Integer || scalar.Kind == documenttypes.Number
}

func (c *checker) checkNumber(value *yaml.Node, scalar documenttypes.Scalar, schema *documenttypes.Schema, at position) {
	if !isNumeric(scalar) {
		return
	}

	if schema.Minimum != nil {
		order, ok := compareNumbers(scalar.Text, schema.Minimum.Text)
		if ok && (order < 0 || order == 0 && schema.Minimum.Exclusive) {
			c.reportValue(value, at, documenttypes.RuleBounds, boundMessage(scalar.Text, *schema.Minimum, "small", "smallest", "more", "more"))
		}
	}

	if schema.Maximum != nil {
		order, ok := compareNumbers(scalar.Text, schema.Maximum.Text)
		if ok && (order > 0 || order == 0 && schema.Maximum.Exclusive) {
			c.reportValue(value, at, documenttypes.RuleBounds, boundMessage(scalar.Text, *schema.Maximum, "large", "largest", "less", "less"))
		}
	}
}

func (c *checker) checkLength(value *yaml.Node, holder, one, many string, length int, least, most *int, at position) {
	if least != nil && length < *least {
		c.reportValue(value, at, documenttypes.RuleBounds, lengthMessage(holder, one, many, length, "least", *least))
	}

	if most != nil && length > *most {
		c.reportValue(value, at, documenttypes.RuleBounds, lengthMessage(holder, one, many, length, "most", *most))
	}
}

func (c *checker) name(name string, schema *documenttypes.Schema, at position, mark place) {
	if schema.Defines != "" {
		if c.answers.names[schema.Defines] == nil {
			c.answers.names[schema.Defines] = map[string]bool{}
		}

		c.answers.names[schema.Defines][fullName(name, schema.Defines, at.owners)] = true
	}

	if schema.Refers != "" {
		c.answers.uses = append(c.answers.uses, nameUse{
			set: schema.Refers, name: name,
			finding: c.finding(mark, documenttypes.RuleUnknownName, at.field, ""),
		})
	}
}

func fullName(name, set string, owners map[string]string) string {
	if dot := strings.LastIndex(set, "."); dot >= 0 && owners[set[:dot]] != "" {
		return owners[set[:dot]] + "." + name
	}

	return name
}

func (c *checker) checkList(value *yaml.Node, schema *documenttypes.Schema, at position) {
	c.checkLength(value, "list", "entry", "entries", len(value.Content), schema.MinItems, schema.MaxItems, at)

	if schema.Items == nil {
		return
	}

	for i, entry := range value.Content {
		c.check(entry, schema.Items, position{
			keyAbove: at.keyAbove, owners: at.owners, field: fmt.Sprintf("%s[%d]", at.field, i),
		})
	}
}

func (c *checker) checkObject(value *yaml.Node, schema *documenttypes.Schema, at position) {
	known := make([]string, len(schema.Properties))
	for i, property := range schema.Properties {
		known[i] = property.Name
	}

	slices.Sort(known)

	present := map[string]bool{}

	for i := 0; i+1 < len(value.Content); i += 2 {
		key := followed(value.Content[i])

		if key.Kind != yaml.ScalarNode {
			c.reportValue(key, position{keyAbove: at.keyAbove, field: at.field}, documenttypes.RuleWrongType, wrongTypeMessage(key, "string"))
			continue
		}

		inner := position{hasKey: true, parent: value, owners: at.owners, field: joined(at.field, key.Value)}
		inner.keyAbove = c.markOf(key, at)

		if present[key.Value] {
			c.report(inner.keyAbove, documenttypes.RuleDuplicateKey, inner.field, duplicateKeyMessage(key.Value))
		}

		present[key.Value] = true

		if index := slices.IndexFunc(schema.Properties, func(property documenttypes.Property) bool { return property.Name == key.Value }); index >= 0 {
			c.check(value.Content[i+1], schema.Properties[index].Schema, inner)
			continue
		}

		if schema.AdditionalProperties == nil && schema.SpecOf == "" {
			c.report(inner.keyAbove, documenttypes.RuleUnknownKey, inner.field, unknownKeyMessage(key.Value, known))
			continue
		}

		c.name(key.Value, schema, inner, inner.keyAbove)

		if schema.Defines != "" {
			inner.owners = maps.Clone(at.owners)
			if inner.owners == nil {
				inner.owners = map[string]string{}
			}

			inner.owners[schema.Defines] = fullName(key.Value, schema.Defines, at.owners)
		}

		if schema.AdditionalProperties != nil {
			c.check(value.Content[i+1], schema.AdditionalProperties, inner)
		}
	}

	for _, key := range schema.Required {
		if !present[key] {
			c.report(c.markOf(value, at), documenttypes.RuleMissingKey, joined(at.field, key), missingKeyMessage(key))
		}
	}

	if schema.SpecOf != "" {
		c.checkSettings(value, schema.SpecOf, at)
	}
}

func (c *checker) checkSettings(value *yaml.Node, addressKey string, at position) {
	address := valueOf(at.parent, addressKey)
	if address == nil || c.documents == nil || scalarOf(address).Kind != documenttypes.String {
		return
	}

	document, err := c.engine(address.Value)
	if err != nil {
		mark, _ := c.placeOf(address)
		field := strings.TrimSuffix(at.field, lastKey(at.field)) + addressKey
		c.report(mark, documenttypes.RuleUnknownEngine, field, err.Error())

		return
	}

	if len(document.Findings) > 0 {
		c.answers.findings = append(c.answers.findings, document.Findings...)
		return
	}

	c.check(value, document.Schemas[engineSchema], at)
}

func (c *checker) engine(address string) (*documenttypes.Document, error) {
	document, err := c.documents(address)
	if err != nil {
		return nil, err
	}

	if _, ok := document.Schemas[engineSchema]; !ok && len(document.Findings) == 0 {
		return nil, fmt.Errorf("the document of the engine %s has no schema %s", quoted(address), engineSchema)
	}

	return document, nil
}

func lastKey(field string) string {
	return field[strings.LastIndex(field, ".")+1:]
}

func valueOf(object *yaml.Node, key string) *yaml.Node {
	if object == nil {
		return nil
	}

	for i := 0; i+1 < len(object.Content); i += 2 {
		if followed(object.Content[i]).Value == key {
			return followed(object.Content[i+1])
		}
	}

	return nil
}

func (c *checker) checkChoice(value *yaml.Node, schema *documenttypes.Schema, at position) {
	common := *schema
	common.OneOf, common.Discriminator = nil, nil

	if schema.Discriminator != nil {
		c.checkKind(value, &common, schema.Discriminator, at)
		return
	}

	all, visited := c.answers, c.visited
	choices := slices.DeleteFunc(slices.Clone(schema.OneOf), func(choice *documenttypes.Schema) bool {
		kind := kindOf(c.effective(choice))
		return kind != "" && !fits(value, kind)
	})

	if len(choices) == 0 {
		choices = schema.OneOf
	}

	var best *answers

	for _, choice := range choices {
		c.answers = &answers{names: map[string]map[string]bool{}}
		c.visited = maps.Clone(visited)
		c.check(value, c.both(&common, choice), at)

		if best == nil || len(c.answers.findings) < len(best.findings) {
			best = c.answers
		}
	}

	c.answers, c.visited = all, visited
	all.findings = append(all.findings, best.findings...)
	all.uses = append(all.uses, best.uses...)

	for set, names := range best.names {
		if all.names[set] == nil {
			all.names[set] = map[string]bool{}
		}

		maps.Copy(all.names[set], names)
	}
}

func (c *checker) checkKind(value *yaml.Node, common *documenttypes.Schema, discriminator *documenttypes.Discriminator, at position) {
	if !fits(value, "object") {
		c.reportValue(value, at, documenttypes.RuleWrongType, wrongTypeMessage(value, "object"))
		return
	}

	field := joined(at.field, discriminator.PropertyName)

	kind := valueOf(value, discriminator.PropertyName)
	if kind == nil {
		c.report(c.markOf(value, at), documenttypes.RuleMissingKey, field, missingKeyMessage(discriminator.PropertyName))
		return
	}

	inner := position{hasKey: true, field: field, keyAbove: c.markOf(keyOf(value, discriminator.PropertyName), at)}

	if !fits(kind, "string") {
		c.reportValue(kind, inner, documenttypes.RuleWrongType, wrongTypeMessage(kind, "string"))
		return
	}

	names := make([]string, len(discriminator.Kinds))

	for i, choice := range discriminator.Kinds {
		if choice.Name == kind.Value {
			c.check(value, c.both(common, choice.Schema), at)
			return
		}

		names[i] = choice.Name
	}

	c.reportValue(kind, inner, documenttypes.RuleUnknownValue, unknownMessage(discriminator.PropertyName, kind.Value, names))
}

func (c *checker) both(left, right *documenttypes.Schema) *documenttypes.Schema {
	pair := schemaPair{left: left, right: right}
	if known, ok := c.pairs[pair]; ok {
		return known
	}

	joined := &documenttypes.Schema{AllOf: []*documenttypes.Schema{left, right}}
	c.pairs[pair] = joined

	return joined
}

func (c *checker) effective(schema *documenttypes.Schema) *documenttypes.Schema {
	if schema.Target == nil && len(schema.AllOf) == 0 {
		return schema
	}

	parts := slices.Clone(schema.AllOf)
	if schema.Target != nil {
		parts = append(parts, schema.Target)
	}

	own := *schema
	own.Ref, own.Target, own.AllOf = "", nil, nil
	merged := &documenttypes.Schema{}

	for _, part := range append(parts, &own) {
		merged = c.merge(merged, c.effective(part))
	}

	return merged
}

func (c *checker) merge(left, right *documenttypes.Schema) *documenttypes.Schema {
	merged := &documenttypes.Schema{
		Type:                 cmp.Or(right.Type, left.Type),
		Description:          cmp.Or(right.Description, left.Description),
		Format:               cmp.Or(right.Format, left.Format),
		Nullable:             left.Nullable || right.Nullable,
		Properties:           slices.Clone(left.Properties),
		Required:             slices.Concat(left.Required, right.Required),
		AdditionalProperties: c.bothOrOne(left.AdditionalProperties, right.AdditionalProperties),
		Items:                c.bothOrOne(left.Items, right.Items),
		Enum:                 commonValues(left.Enum, right.Enum),
		OneOf:                left.OneOf,
		Discriminator:        cmp.Or(right.Discriminator, left.Discriminator),
		Pattern:              cmp.Or(right.Pattern, left.Pattern),
		Minimum:              cmp.Or(right.Minimum, left.Minimum),
		Maximum:              cmp.Or(right.Maximum, left.Maximum),
		MinLength:            cmp.Or(right.MinLength, left.MinLength),
		MaxLength:            cmp.Or(right.MaxLength, left.MaxLength),
		MinItems:             cmp.Or(right.MinItems, left.MinItems),
		MaxItems:             cmp.Or(right.MaxItems, left.MaxItems),
		Defines:              cmp.Or(right.Defines, left.Defines),
		Refers:               cmp.Or(right.Refers, left.Refers),
		SpecOf:               cmp.Or(right.SpecOf, left.SpecOf),
	}

	if len(right.OneOf) > 0 {
		merged.OneOf = right.OneOf
	}

	for _, property := range right.Properties {
		index := slices.IndexFunc(merged.Properties, func(known documenttypes.Property) bool { return known.Name == property.Name })
		if index < 0 {
			merged.Properties = append(merged.Properties, property)
			continue
		}

		merged.Properties[index].Schema = c.both(merged.Properties[index].Schema, property.Schema)
	}

	return merged
}

func (c *checker) bothOrOne(left, right *documenttypes.Schema) *documenttypes.Schema {
	if left == nil || right == nil {
		return cmp.Or(left, right)
	}

	return c.both(left, right)
}

func commonValues(left, right []documenttypes.Scalar) []documenttypes.Scalar {
	if len(left) == 0 || len(right) == 0 {
		return slices.Concat(left, right)
	}

	return slices.DeleteFunc(slices.Clone(left), func(value documenttypes.Scalar) bool {
		return !slices.ContainsFunc(right, func(other documenttypes.Scalar) bool { return sameScalar(value, other) })
	})
}

func joined(field, key string) string {
	if field == "" {
		return key
	}

	return field + "." + key
}
