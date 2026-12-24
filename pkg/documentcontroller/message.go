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
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

var endOfWrongType = map[string]string{
	"string":  "write a text, in quotes when it looks like a number",
	"integer": "write a number without quotes, such as 1",
	"number":  "write a number without quotes, such as 1.5",
	"boolean": "write true or false without quotes",
	"array":   "write a list, each entry starts with a dash",
	"object":  "write keys with values",
}

const mergeKeyMessage = `the key "<<" is unknown, no reader merges keys, write the keys of the other object here`

func wrongTypeMessage(value *yaml.Node, kind string) string {
	return fmt.Sprintf("the value %sis no %s, %s", withSpace(shownText(value)), kind, endOfWrongType[kind])
}

func shownText(value *yaml.Node) string {
	if value.Kind != yaml.ScalarNode || strings.Contains(value.Value, "\n") {
		return ""
	}

	return value.Value
}

func withSpace(word string) string {
	if word == "" {
		return ""
	}

	return word + " "
}

func unknownKeyMessage(key string, keys []string) string {
	if len(keys) == 0 {
		return fmt.Sprintf("the key %s is unknown, no key is allowed here, remove %s", quoted(key), key)
	}

	return unknownMessage("key", key, keys)
}

func unknownNameMessage(set, name string, names []string) string {
	if len(names) == 0 {
		return fmt.Sprintf("the %s %s is unknown, no %s is defined", set, quoted(name), set)
	}

	return unknownMessage(set, name, names)
}

func unknownMessage(noun, word string, allowed []string) string {
	message := fmt.Sprintf("the %s %s is unknown, the %s are %s", noun, quoted(word), plural(noun), strings.Join(allowed, ", "))

	if near := nearest(word, allowed); near != "" {
		message += ", write " + near
	}

	return message
}

func quoted(word string) string {
	return `"` + strings.ReplaceAll(word, "\n", `\n`) + `"`
}

func missingKeyMessage(key string) string {
	return fmt.Sprintf("the key %s is missing, add %s", quoted(key), key)
}

func duplicateKeyMessage(key string) string {
	return fmt.Sprintf("the key %s stands twice, remove one of them", quoted(key))
}

func patternMessage(value *yaml.Node, pattern string) string {
	shown := shownText(value)
	if shown != "" {
		shown = quoted(shown)
	}

	return fmt.Sprintf("the value %sdoes not match the pattern %s, write a text that matches the pattern", withSpace(shown), pattern)
}

func boundMessage(value string, bound documenttypes.Bound, size, extreme, more, than string) string {
	limit := shortest(bound.Text)

	if bound.Exclusive {
		return fmt.Sprintf("the value %s is too %s, write %s than %s", value, size, than, limit)
	}

	return fmt.Sprintf("the value %s is too %s, the %s value is %s, write %s or %s", value, size, extreme, limit, limit, more)
}

func shortest(number string) string {
	parsed, ok := numberOf(number)
	if !ok {
		return number
	}

	float, _ := parsed.Float64()

	return strconv.FormatFloat(float, 'f', -1, 64)
}

func lengthMessage(holder, one, many string, count int, side string, bound int) string {
	return fmt.Sprintf("the %s has %s, write at %s %s", holder, counted(count, one, many), side, counted(bound, one, many))
}

func counted(count int, one, many string) string {
	if count == 1 {
		return "1 " + one
	}

	return fmt.Sprintf("%d %s", count, many)
}

func plural(noun string) string {
	for _, end := range []string{"s", "x", "ch", "sh"} {
		if strings.HasSuffix(noun, end) {
			return noun + "es"
		}
	}

	if before, ok := strings.CutSuffix(noun, "y"); ok && before != "" && !strings.ContainsAny(before[len(before)-1:], "aeiou") {
		return before + "ies"
	}

	return noun + "s"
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
