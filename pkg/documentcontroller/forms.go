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
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func (c *checker) checkForms(node *yaml.Node, at position) {
	switch node.Kind {
	case yaml.ScalarNode:
		if message := formMessage(node); message != "" {
			c.reportForm(node, at, documenttypes.RuleWrongType, message)
		}
	case yaml.SequenceNode:
		for i, entry := range node.Content {
			c.checkForms(entry, position{keyAbove: at.keyAbove, field: fmt.Sprintf("%s[%d]", at.field, i)})
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			c.checkEntryForms(node.Content[i], node.Content[i+1], at)
		}
	}
}

func (c *checker) checkEntryForms(key, value *yaml.Node, at position) {
	key = followed(key)

	if key.Kind != yaml.ScalarNode {
		c.reportForm(key, position{keyAbove: at.keyAbove, field: at.field}, documenttypes.RuleWrongType, wrongTypeMessage(key, "string"))
		return
	}

	inner := position{keyAbove: c.markOf(key, at), hasKey: true, field: joined(at.field, key.Value)}

	if key.ShortTag() == "!!merge" {
		c.reportForm(key, inner, documenttypes.RuleUnknownKey, mergeKeyMessage)
		return
	}

	c.checkForms(value, inner)
}

func (c *checker) reportForm(node *yaml.Node, at position, rule documenttypes.Rule, message string) {
	mark := c.markOf(node, at)

	if !slices.ContainsFunc(c.answers.findings, func(known documenttypes.Finding) bool {
		return known.Path == c.path && known.Line == mark.line && known.Column == mark.column
	}) {
		c.report(mark, rule, at.field, message)
	}
}

func formMessage(scalar *yaml.Node) string {
	if scalar.Style&yaml.TaggedStyle != 0 {
		return wrongTagMessage(scalar)
	}

	if scalar.Style != 0 {
		return ""
	}

	old, differs := readByYAML11(scalar.Value)
	if !differs {
		return ""
	}

	now := "a text"
	if plainKind(scalar.Value) == documenttypes.Integer {
		now = decimal(scalar.Value)
	}

	return fmt.Sprintf(`the value %s is %s in YAML 1.1 and %s in YAML 1.2, write %s or "%s"`, scalar.Value, old, now, old, scalar.Value)
}

func wrongTagMessage(scalar *yaml.Node) string {
	kind := taggedKind(scalar.ShortTag())

	switch {
	case tagFits(kind, scalar.Value):
		return ""
	case kind == documenttypes.Null:
		return fmt.Sprintf("the value %s is not empty, remove !!null", scalar.Value)
	default:
		return wrongTypeMessage(scalar, string(kind))
	}
}

func tagFits(kind documenttypes.ScalarKind, value string) bool {
	plain := plainKind(value)
	return kind == documenttypes.String || kind == plain || kind == documenttypes.Number && plain == documenttypes.Integer
}

var (
	booleansOfYAML11 = map[string]string{
		"y": "true", "Y": "true", "yes": "true", "Yes": "true", "YES": "true", "on": "true", "On": "true", "ON": "true",
		"n": "false", "N": "false", "no": "false", "No": "false", "NO": "false", "off": "false", "Off": "false", "OFF": "false",
	}
	startOfNumber = regexp.MustCompile(`^[-+]?[.0-9]`)
)

func readByYAML11(value string) (string, bool) {
	if old, ok := booleansOfYAML11[value]; ok {
		return old, true
	}

	if !startOfNumber.MatchString(value) {
		return "", false
	}

	digits := strings.ReplaceAll(value, "_", "")

	if whole, err := strconv.ParseInt(digits, 0, 64); err == nil {
		old := strconv.FormatInt(whole, 10)
		return old, plainKind(value) != documenttypes.Integer || decimal(value) != old
	}

	return digits, digits != value && plainKind(digits) == documenttypes.Number
}

func decimal(integer string) string {
	number, ok := numberOf(integer)
	if !ok {
		return integer
	}

	whole, _ := number.Int(nil)

	return whole.String()
}
