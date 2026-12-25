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
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

var expectedOf = map[string]string{
	"string":  "a string",
	"integer": "an integer",
	"number":  "a number",
	"boolean": "true or false",
	"array":   "a list",
	"object":  "an object",
}

const mergeKeyMessage = `the merge key "<<" is not supported, copy the keys of the other object here`

func (t text) wrongTypeMessage(value *yaml.Node, kind string) string {
	return t.expectedMessage(value, kind, readsAsText(value))
}

func (t text) expectedMessage(value *yaml.Node, kind string, isQuoted bool) string {
	message := fmt.Sprintf("expected %s but found %s", expectedOf[kind], t.found(value, isQuoted))

	if shown := t.shownText(value); kind == "string" && !isQuoted && !hasTag(value) && shown != "" {
		message += ", add quotes: " + quoted(shown)
	}

	return message
}

func (t text) found(value *yaml.Node, isQuoted bool) string {
	shown := t.shownText(value)

	switch {
	case value.Kind == yaml.MappingNode:
		return "an object"
	case value.Kind == yaml.SequenceNode:
		return "a list"
	case shown != "" && isQuoted:
		return quoted(shown)
	case shown != "":
		return allowlist.TextWithoutLogin(shown, "")
	case value.Value == "" && !isQuoted:
		return "no value"
	default:
		return "a string"
	}
}

func hasQuotes(value *yaml.Node) bool {
	return value.Style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle|yaml.LiteralStyle|yaml.FoldedStyle) != 0
}

func hasTag(value *yaml.Node) bool {
	return value.Style&yaml.TaggedStyle != 0
}

func readsAsText(value *yaml.Node) bool {
	if scalarOf(value).Kind != documenttypes.String {
		return false
	}

	return hasQuotes(value) || hasTag(value) && value.Tag == "!!str" || plainKind(value.Value) != documenttypes.String
}

func (t text) shownText(value *yaml.Node) string {
	if _, inOneLine := t.placeOf(value); !inOneLine || strings.ContainsAny(value.Value, "\r\n") {
		return ""
	}

	return value.Value
}

func unknownKeyMessage(key string, keys []string) string {
	if len(keys) == 0 {
		return fmt.Sprintf("unknown key %s, no keys are allowed here", quoted(key))
	}

	return unknownMessage("key", key, keys)
}

func unknownNameMessage(set, name string, names []string) string {
	if len(names) == 0 {
		return fmt.Sprintf("unknown %s %s, no %s is defined", set, quoted(name), set)
	}

	return unknownMessage(set, name, names)
}

func unknownMessage(noun, word string, allowed []string) string {
	if near := nearest(word, allowed); near != "" && near != word {
		return fmt.Sprintf("unknown %s %s, did you mean %s?", noun, quoted(word), quoted(near))
	}

	return fmt.Sprintf("unknown %s %s, expected %s", noun, quoted(word), alternatives(allowed))
}

func alternatives(allowed []string) string {
	shown := make([]string, len(allowed))
	for i, word := range allowed {
		shown[i] = allowlist.TextWithoutLogin(word, "")
	}

	if len(shown) < 2 {
		return strings.Join(shown, "")
	}

	last := len(shown) - 1

	return strings.Join(shown[:last], ", ") + " or " + shown[last]
}

func quoted(word string) string {
	return `"` + strings.ReplaceAll(allowlist.TextWithoutLogin(word, ""), "\n", `\n`) + `"`
}

func missingKeyMessage(key string) string {
	return "missing required key " + quoted(key)
}

func duplicateKeyMessage(key string) string {
	return "duplicate key " + quoted(key)
}

func (t text) patternMessage(value *yaml.Node, pattern string) string {
	shown := "the value"
	if written := t.shownText(value); written != "" {
		shown = quoted(written)
	}

	return fmt.Sprintf("%s does not match the pattern %s", shown, pattern)
}

func boundMessage(value string, bound documenttypes.Bound, size, extreme, than string) string {
	number, _ := numberOf(bound.Text)

	if bound.Exclusive {
		return fmt.Sprintf("%s is too %s, it must be %s than %s", value, size, than, number.shown())
	}

	return fmt.Sprintf("%s is too %s, the %s is %s", value, size, extreme, number.shown())
}

func lengthMessage(one, many string, count int, side string, bound int) string {
	unit := many
	if bound == 1 {
		unit = one
	}

	return fmt.Sprintf("expected at %s %d %s but found %d", side, bound, unit, count)
}

func nearest(word string, allowed []string) string {
	best, found := min(3, utf8.RuneCountInString(word)), ""

	for _, candidate := range allowed {
		if distance := editDistance([]rune(word), []rune(candidate)); distance < best {
			best, found = distance, candidate
		}
	}

	return found
}

func editDistance(from, to []rune) int {
	previous := make([]int, len(to)+1)
	for i := range previous {
		previous[i] = i
	}

	for i, a := range from {
		current := []int{i + 1}

		for j, b := range to {
			replace := previous[j]
			if a != b {
				replace++
			}

			current = append(current, min(replace, previous[j+1]+1, current[j]+1))
		}

		previous = current
	}

	return previous[len(to)]
}
