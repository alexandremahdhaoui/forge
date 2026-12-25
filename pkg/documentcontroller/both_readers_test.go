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

func TestAPatternOutsideOfTheGrammarIsRefusedWithItsPlace(t *testing.T) {
	const (
		brace = `write \{ for the character {, or {2}, {2,} or {2,5} behind a character for a repetition`
		group = `write (, (?: or (?P<name> for a group`
		ends  = `a range starts and ends with one character`
		long  = `the pattern stands for more than 1000 characters`
	)

	for _, refused := range []struct {
		pattern   string
		character int
		reason    string
	}{
		{`{name}`, 1, brace},
		{`a{02}`, 2, brace},
		{`a{5,2}`, 2, `the repetition {5,2} ends before it starts`},
		{`a**`, 3, `the repetition * has nothing to repeat`},
		{`a^*`, 3, `the repetition * has nothing to repeat`},
		{`(a{100}){100}`, 9, long},
		{`a{1001}`, 2, long},
		{`(aa){10000000000000000000000}`, 5, long},
		{`(a{0}a){501}`, 8, long},
		{strings.Repeat("a", 1001), 1001, long},
		{strings.Repeat("^", 1001), 1001, long},
		{`(` + strings.Repeat("^", 501) + `){2}`, 504, long},
		{`(` + strings.Repeat("$", 501) + `){2}`, 504, long},
		{`(` + strings.Repeat("|", 501) + `){2}`, 504, long},
		{`(()){1001}`, 5, long},
		{strings.Repeat("(", 101) + "a" + strings.Repeat(")", 101), 101, `the groups stand deeper than 100 levels`},
		{`[` + strings.Repeat("a", 101) + `]`, 102, `the brackets hold more than 100 entries`},
		{`é+?`, 3, `the repetition ? has nothing to repeat`},
		{`(?=a)`, 1, group},
		{`(?ii)a`, 1, group},
		{`(?P<a>b)(?P<a>c)`, 9, `the group name a stands twice`},
		{`(a`, 1, `the group has no )`},
		{`a)`, 2, `write \) for the character )`},
		{`(a)\1`, 4, `the escape \1 is not allowed`},
		{`\p{L}`, 1, `the escape \p is not allowed`},
		{`a\`, 2, `write \\ for the character \`},
		{`b[a`, 2, `the brackets have no ]`},
		{`[]`, 2, `write \] for the character ]`},
		{`[[:alpha]]`, 2, `write \[ for the character [`},
		{`[a-z-9]`, 5, `write \- for the character -`},
		{`[+--]`, 4, `write \- for the character -`},
		{`[z-a]`, 2, `the range z-a ends before it starts`},
		{`[.-\w]+`, 2, ends},
		{`[\w-.]`, 2, ends},
	} {
		assert.Equal(t, []string{
			fmt.Sprintf(`the pattern "%s" is refused at character %d, %s`, refused.pattern, refused.character, refused.reason),
		}, messagesOf("pattern: '"+refused.pattern+"'"), refused.pattern)
	}
}

func TestAPatternOfTheGrammarIsAccepted(t *testing.T) {
	for _, pattern := range []string{
		`\{name\}`, `a{0,2}`, `a{10,}`, `(?:a|b)+`, `(?P<a_1>b)(?P<A>c)`, `[{}(?i)]+`, `[a-]`, `[-a\-/]`, `[\w.\-\[\]]{1,3}`,
		`^[^/]+/[^/]+$`, `\\Q`, `()a`, `a|`, `[^^]`, `a{1000}`, `(){1000}`, strings.Repeat("a", 1000), `(` + strings.Repeat("^", 500) + `){2}`,
		strings.Repeat("(", 100) + "a" + strings.Repeat(")", 100), `[` + strings.Repeat("a", 100) + `]`,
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

	besideEachOther := "openapi: 3.0.3\nx-a:\n" + strings.Repeat("  - - a\n", 200)
	assert.Empty(t, documentcontroller.ReadDocument("api.yaml", besideEachOther).Findings)

	refused := documentcontroller.ReadDocument("api.yaml", nested(129)).Findings
	assert.Equal(t, []string{"api.yaml:2:1-1 syntax : yaml: line 2: the value stands deeper than 128 levels"}, written(refused))
}
