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
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
)

const fileWithFreeSettings = "File: { type: object, properties: { frozen: { type: boolean }, count: { type: integer }, spec: { type: object, additionalProperties: true } } }"

func TestAFormThatLosesItsMeaningIsRefusedInTypedAndInFreePlaces(t *testing.T) {
	for _, test := range []struct{ name, text, place, message string }{
		{
			"an empty text with the tag of a boolean", "frozen: !!bool \"\"\n",
			"f.yaml:1:16-18 wrong-type frozen", "the value is no boolean, write true or false without quotes",
		},
		{
			"another word with the tag of a boolean", "spec: { a: !!bool \"yes\" }\n",
			"f.yaml:1:19-24 wrong-type spec.a", "the value yes is no boolean, write true or false without quotes",
		},
		{
			"a word with the tag of an integer", "spec: { a: [!!int x] }\n",
			"f.yaml:1:19-20 wrong-type spec.a[0]", "the value x is no integer, write a number without quotes, such as 1",
		},
		{
			"a text with the tag of an empty value", "spec: { a: !!null x }\n",
			"f.yaml:1:19-20 wrong-type spec.a", "the value x is not empty, remove !!null",
		},
		{
			"a merge key inside free settings", "spec:\n  base: &x { a: 1 }\n  b:\n    <<: *x\n",
			"f.yaml:4:5-7 unknown-key spec.b.<<", "the key \"<<\" is unknown, no reader merges keys, write the keys of the other object here",
		},
		{
			"a list as a key", "spec: { x: { ? [a, b] : c } }\n",
			"f.yaml:1:17-18 wrong-type spec.x", "the value is no string, write a text, in quotes when it looks like a number",
		},
		{
			"an octal number of YAML 1.1", "count: 0755\n",
			"f.yaml:1:8-12 wrong-type count", "the value 0755 is 493 in YAML 1.1 and 755 in YAML 1.2, write 493 or \"0755\"",
		},
		{
			"a boolean of YAML 1.1", "spec: { a: { b: Yes } }\n",
			"f.yaml:1:17-20 wrong-type spec.a.b", "the value Yes is true in YAML 1.1 and a text in YAML 1.2, write true or \"Yes\"",
		},
		{
			"a number with a low line", "spec: { a: 1_000 }\n",
			"f.yaml:1:12-17 wrong-type spec.a", "the value 1_000 is 1000 in YAML 1.1 and a text in YAML 1.2, write 1000 or \"1_000\"",
		},
		{
			"a binary number of YAML 1.1", "spec: { a: -0b11 }\n",
			"f.yaml:1:12-17 wrong-type spec.a", "the value -0b11 is -3 in YAML 1.1 and a text in YAML 1.2, write -3 or \"-0b11\"",
		},
		{
			"a decimal number with a low line", "spec: { a: 1_0.5 }\n",
			"f.yaml:1:12-17 wrong-type spec.a", "the value 1_0.5 is 10.5 in YAML 1.1 and a text in YAML 1.2, write 10.5 or \"1_0.5\"",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, []string{test.place + ": " + test.message}, check(t, fileWithFreeSettings, test.text))

			var got any
			assert.ErrorContains(t, documentcontroller.Decode(test.text, &got), test.message)
		})
	}
}

func TestARepairOfABooleanInQuotesNamesTheQuotes(t *testing.T) {
	assert.Equal(t,
		[]string{"f.yaml:1:9-15 wrong-type frozen: the value true is no boolean, write true or false without quotes"},
		check(t, fileWithFreeSettings, "frozen: \"true\"\n"))
}

func TestAValueWithOneMeaningStaysAllowed(t *testing.T) {
	const text = "spec: { a: \"<<\", b: \"yes\", c: !!str yes, d: 007, e: 0o17, f: _1, g: 1_a, h: 2026-12-24, i: !!bool True, j: !!float 1, k: 1:30, l: yEs, \"<<\": 1, m: 08 }\n"

	assert.Empty(t, check(t, fileWithFreeSettings, text))
}

func TestDecodeRefusesANumberThatJSONCannotHold(t *testing.T) {
	for _, number := range []string{".nan", ".inf", "1e400"} {
		var got any
		assert.ErrorContains(t, documentcontroller.Decode("a: "+number+"\n", &got), "unsupported value", number)
	}
}
