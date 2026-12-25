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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
)

const fileWithFreeSettings = `
File:
  type: object
  properties:
    frozen:
      type: boolean
    count:
      type: integer
    spec:
      type: object
      additionalProperties: true
`

func TestAFormThatLosesItsMeaningIsRefusedInTypedAndInFreePlaces(t *testing.T) {
	for _, test := range expectations(t, "refused_forms.yaml") {
		t.Run(test.Name, func(t *testing.T) {
			assert.Equal(t, test.Want, check(t, fileWithFreeSettings, test.Text))

			var got any
			refusal := documentcontroller.Decode("f.yaml", test.Text, &got)

			for _, want := range test.Want {
				_, message, _ := strings.Cut(want, ": ")
				assert.ErrorContains(t, refusal, message)
			}
		})
	}
}

func TestARepairOfABooleanInQuotesNamesTheQuotes(t *testing.T) {
	assert.Equal(t,
		[]string{"f.yaml:1:9-15 wrong-type frozen: the value true is no boolean, write true or false without quotes"},
		check(t, fileWithFreeSettings, "frozen: \"true\"\n"))
}

func TestAValueWithOneMeaningStaysAllowed(t *testing.T) {
	assert.Empty(t, check(t, fileWithFreeSettings, `spec:
  a: "<<"
  b: "yes"
  c: !!str yes
  d: 007
  e: 0o17
  f: _1
  g: 1_a
  h: 2026-12-24
  i: !!bool True
  j: !!float 1
  k: 1:30
  l: yEs
  "<<": 1
  m: 08
  n: !!seq []
  o: !!map {}
  p: !<tag:yaml.org,2002:int> 5
  yes: 1
  !!str 0755: 1
  q: "\u2028"
`))
}

func TestDecodeRefusesANumberThatJSONCannotHold(t *testing.T) {
	for _, number := range []string{".nan", ".inf", "-.INF", "1e400"} {
		var got any
		assert.EqualError(t, documentcontroller.Decode("f.yaml", "a:\n  - "+number+"\n", &got),
			"f.yaml:2:5: the number "+number+" does not fit into JSON, write a smaller number, or write a text in quotes")
		assert.NoError(t, documentcontroller.Decode("f.yaml", "a: \""+number+"\"\n", &got))
	}
}
