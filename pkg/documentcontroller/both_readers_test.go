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

package documentcontroller_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
)

func messagesOf(schema string) []string {
	var messages []string
	for _, finding := range document("A:\n  " + schema).Findings {
		messages = append(messages, finding.Message)
	}

	return messages
}

func TestAPatternWithAnotherMeaningInRustIsRefused(t *testing.T) {
	for _, pattern := range []string{
		`{name}`, `a{`, `a{,3}`, `a{2 }`, `^a{02}$`, `^a{2,02}$`, `\Q.*\E`, `\101`, `[\0]`, `\b{start}`, `a\B`, `\<a`,
		`\p{^L}`, `[\p{^L}]`, `[+--]`, `a(?i)+`, `^(?i)*`, `(?P<a>b)(?P<a>c)`, `(?P<1>a)`, `(?=a)`, `a**`, `a{1001}`,
	} {
		assert.Equal(t, []string{
			`Go and Rust cannot both read the pattern "` + pattern + `", write \{ for a plain brace and use no look ahead, look behind and back reference`,
		}, messagesOf("pattern: '"+pattern+"'"), pattern)
	}
}

func TestAPatternThatMeansTheSameInRustIsAccepted(t *testing.T) {
	for _, pattern := range []string{
		`}`, `\{name\}`, `[{}]`, `[[:alpha:]{]`, `a{2}?`, `a{0,2}`, `a{10,}`, `\p{L}{2}`, `\x{41}{2}`, `\(?i\){2}`, `[(?i)]+`,
		`(?i:a)+`, `(?i)a+`, `\\{2}`, `\\Q`, `(?P<a_1>b)(?P<A>c)`, `[a-]`, `[a\--]`, `\bA{3}`,
	} {
		assert.Empty(t, messagesOf("pattern: '"+pattern+"'"), pattern)
	}
}

func TestACountBelowZeroIsRefused(t *testing.T) {
	for _, word := range []string{"minLength", "maxLength", "minItems", "maxItems"} {
		for _, count := range []string{"-1", "-0"} {
			assert.Equal(t, []string{"the value " + count + " is no integer, write a number without quotes, such as 1"},
				messagesOf(word+": "+count))
		}

		assert.Empty(t, messagesOf(word+": 0"))
	}
}

func TestAnEmptyReferenceIsRefused(t *testing.T) {
	want := []string{`the schema "" is unknown, the schemas are A`}

	assert.Equal(t, want, messagesOf(`$ref: ""`))
	assert.Equal(t, want, messagesOf("properties:\n    a:\n      $ref: \"\""))
}

func TestAValueDeeperThan128LevelsIsRefused(t *testing.T) {
	nested := func(levels int) string {
		return fmt.Sprintf("openapi: 3.0.3\nx-a: %s%s\n", strings.Repeat("[", levels-1), strings.Repeat("]", levels-1))
	}

	assert.Empty(t, documentcontroller.ReadDocument("api.yaml", nested(128)).Findings)

	refused := documentcontroller.ReadDocument("api.yaml", nested(129)).Findings
	assert.Equal(t, []string{"api.yaml:2:1-1 syntax : yaml: line 2: the value stands deeper than 128 levels"}, written(refused))
}
