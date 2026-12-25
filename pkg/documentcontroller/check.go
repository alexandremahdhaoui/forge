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
	value, parent *yaml.Node
	parts, owners string
}

type checker struct {
	text
	documents Documents
	answers   *answers
	visited   map[visit]bool
	forJSON   bool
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

		c := &checker{text: written, documents: documents, answers: all, visited: map[visit]bool{}}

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

	c.check(root, []*documenttypes.Schema{schema}, at)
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

func (c *checker) check(value *yaml.Node, schemas []*documenttypes.Schema, at position) {
	value = followed(value)
	parts := partsOf(schemas...)

	if value.Anchor != "" {
		key := visit{value: value, parent: at.parent, parts: fmt.Sprint(parts), owners: fmt.Sprint(at.owners)}
		if c.visited[key] {
			return
		}

		c.visited[key] = true
	}

	c.checkParts(value, parts, 0, at)
}

func partsOf(schemas ...*documenttypes.Schema) []*documenttypes.Schema {
	var parts []*documenttypes.Schema

	for _, schema := range schemas {
		parts = append(parts, schema)

		if schema.Target != nil {
			parts = append(parts, partsOf(schema.Target)...)
		}

		parts = append(parts, partsOf(schema.AllOf...)...)
	}

	return parts
}

func (c *checker) checkParts(value *yaml.Node, parts []*documenttypes.Schema, next int, at position) {
	for ; next < len(parts) && !mayBeEmpty(value, parts); next++ {
		part := parts[next]

		switch {
		case part.Discriminator != nil && len(part.Discriminator.Kinds) > 0:
			chosen := c.chosenKind(value, part.Discriminator, at)
			if chosen == nil {
				return
			}

			parts = slices.Concat(parts, partsOf(chosen))
		case len(part.OneOf) > 0:
			c.checkNearest(value, parts, next, at)
			return
		}
	}

	c.checkJoined(value, parts, at)
}

func mayBeEmpty(value *yaml.Node, parts []*documenttypes.Schema) bool {
	return scalarOf(value).Kind == documenttypes.Null &&
		slices.ContainsFunc(parts, func(part *documenttypes.Schema) bool { return part.Nullable })
}

func (c *checker) checkJoined(value *yaml.Node, parts []*documenttypes.Schema, at position) {
	kinds := kindsOf(parts)
	isFree := len(kinds) == 0 && !slices.ContainsFunc(parts, func(part *documenttypes.Schema) bool { return len(part.Enum) > 0 })

	if mayBeEmpty(value, parts) || isFree && scalarOf(value).Kind == documenttypes.Null {
		return
	}

	wrong := slices.DeleteFunc(kinds, func(kind string) bool { return fits(value, kind) })
	for _, kind := range wrong {
		c.reportValue(value, at, documenttypes.RuleWrongType, c.wrongTypeMessage(value, kind))
	}

	if len(wrong) > 0 {
		return
	}

	switch value.Kind {
	case yaml.ScalarNode:
		for _, part := range parts {
			c.checkScalar(value, part, at)
		}
	case yaml.SequenceNode:
		c.checkList(value, parts, at)
	case yaml.MappingNode:
		c.checkObject(value, parts, at)
	}
}

func kindsOf(parts []*documenttypes.Schema) []string {
	var kinds []string

	for _, part := range parts {
		if kind := kindOf(part); kind != "" && !slices.Contains(kinds, kind) {
			kinds = append(kinds, kind)
		}
	}

	return kinds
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
		c.reportValue(value, at, documenttypes.RulePattern, c.patternMessage(value, schema.Pattern))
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

func compareNumbers(left, right string) (int, bool) {
	a, aok := numberOf(left)
	b, bok := numberOf(right)

	return a.compare(b), aok && bok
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

func (c *checker) checkList(value *yaml.Node, parts []*documenttypes.Schema, at position) {
	var items []*documenttypes.Schema

	for _, part := range parts {
		c.checkLength(value, "list", "entry", "entries", len(value.Content), part.MinItems, part.MaxItems, at)

		if part.Items != nil {
			items = append(items, part.Items)
		}
	}

	for i, entry := range value.Content {
		c.check(entry, items, position{
			keyAbove: at.keyAbove, owners: at.owners, field: fmt.Sprintf("%s[%d]", at.field, i),
		})
	}
}

type objectRules struct {
	properties map[string][]*documenttypes.Schema
	free       []*documenttypes.Schema
	required   []string
	specOf     string
	isClosed   bool
}

func rulesOf(parts []*documenttypes.Schema) objectRules {
	rules := objectRules{properties: map[string][]*documenttypes.Schema{}}

	for _, part := range parts {
		for _, property := range part.Properties {
			rules.properties[property.Name] = append(rules.properties[property.Name], property.Schema)
		}

		if part.AdditionalProperties != nil {
			rules.free = append(rules.free, part.AdditionalProperties)
		}

		rules.required = append(rules.required, part.Required...)
		rules.specOf = cmp.Or(rules.specOf, part.SpecOf)
	}

	rules.isClosed = len(kindsOf(parts)) > 0 && len(rules.free) == 0 && rules.specOf == ""

	return rules
}

func (c *checker) checkObject(value *yaml.Node, parts []*documenttypes.Schema, at position) {
	rules := rulesOf(parts)
	present := map[string]bool{}

	for i := 0; i+1 < len(value.Content); i += 2 {
		key := followed(value.Content[i])

		if key.Kind != yaml.ScalarNode {
			c.reportValue(key, position{keyAbove: at.keyAbove, field: at.field}, documenttypes.RuleWrongType, c.wrongTypeMessage(key, "string"))
			continue
		}

		inner := position{hasKey: true, parent: value, owners: at.owners, field: joined(at.field, key.Value)}
		inner.keyAbove = c.markOf(key, at)

		if present[key.Value] {
			c.report(inner.keyAbove, documenttypes.RuleDuplicateKey, inner.field, duplicateKeyMessage(key.Value))
		}

		present[key.Value] = true

		if known := rules.properties[key.Value]; known != nil {
			c.check(value.Content[i+1], known, inner)
			continue
		}

		if rules.isClosed {
			c.report(inner.keyAbove, documenttypes.RuleUnknownKey, inner.field, unknownKeyMessage(key.Value, slices.Sorted(maps.Keys(rules.properties))))
			continue
		}

		inner.owners = c.nameFreeKey(key.Value, parts, inner)
		c.check(value.Content[i+1], rules.free, inner)
	}

	for _, key := range rules.required {
		if !present[key] {
			c.report(c.markOf(value, at), documenttypes.RuleMissingKey, joined(at.field, key), missingKeyMessage(key))
		}
	}

	if rules.specOf != "" {
		c.checkSettings(value, rules.specOf, at)
	}
}

func (c *checker) nameFreeKey(key string, parts []*documenttypes.Schema, at position) map[string]string {
	owners := maps.Clone(at.owners)

	for _, part := range parts {
		c.name(key, part, at, at.keyAbove)

		if part.Defines != "" {
			if owners == nil {
				owners = map[string]string{}
			}

			owners[part.Defines] = fullName(key, part.Defines, at.owners)
		}
	}

	return owners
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

	c.check(value, []*documenttypes.Schema{document.Schemas[engineSchema]}, at)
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

func (c *checker) checkNearest(value *yaml.Node, parts []*documenttypes.Schema, next int, at position) {
	all, visited := c.answers, c.visited

	var (
		best        *answers
		isOtherKind bool
	)

	for _, choice := range parts[next].OneOf {
		chosen := partsOf(choice)
		hasOtherKind := slices.ContainsFunc(kindsOf(chosen), func(kind string) bool { return !fits(value, kind) })

		c.answers = &answers{names: map[string]map[string]bool{}}
		c.visited = maps.Clone(visited)
		c.checkParts(value, slices.Concat(parts, chosen), next+1, at)
		c.answers.findings = sorted(c.answers.findings)

		if best == nil || cmp.Or(compareFlags(hasOtherKind, isOtherKind), cmp.Compare(len(c.answers.findings), len(best.findings))) < 0 {
			best, isOtherKind = c.answers, hasOtherKind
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

func (c *checker) chosenKind(value *yaml.Node, discriminator *documenttypes.Discriminator, at position) *documenttypes.Schema {
	if !fits(value, "object") {
		c.reportValue(value, at, documenttypes.RuleWrongType, c.wrongTypeMessage(value, "object"))
		return nil
	}

	field := joined(at.field, discriminator.PropertyName)

	kind := valueOf(value, discriminator.PropertyName)
	if kind == nil {
		c.report(c.markOf(value, at), documenttypes.RuleMissingKey, field, missingKeyMessage(discriminator.PropertyName))
		return nil
	}

	inner := position{hasKey: true, field: field, keyAbove: c.markOf(keyOf(value, discriminator.PropertyName), at)}

	if !fits(kind, "string") {
		c.reportValue(kind, inner, documenttypes.RuleWrongType, c.wrongTypeMessage(kind, "string"))
		return nil
	}

	names := make([]string, len(discriminator.Kinds))

	for i, choice := range discriminator.Kinds {
		if choice.Name == kind.Value {
			return choice.Schema
		}

		names[i] = choice.Name
	}

	c.reportValue(kind, inner, documenttypes.RuleUnknownValue, unknownMessage(discriminator.PropertyName, kind.Value, names))

	return nil
}

func joined(field, key string) string {
	if field == "" {
		return key
	}

	return field + "." + key
}
