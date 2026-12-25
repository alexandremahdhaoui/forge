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

package forge

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAMissingKeyOfARunOrOfAGroupOfEnginesIsNamed(t *testing.T) {
	for name, test := range map[string]struct{ text, refusal string }{
		"a run without its factory": {`run:
  - name: a
    src: .
`, `the key "factory" is missing, add factory`},
		"an engine of a builder without its address": {`engines:
  - alias: a
    type: builder
    builder:
      - spec:
          size: 1
`, `the key "engine" is missing, add engine`},
		"an engine of a test environment without its address": {`engines:
  - alias: a
    type: testenv
    testenv:
      - spec:
          size: 1
`, `the key "engine" is missing, add engine`},
	} {
		t.Run(name, func(t *testing.T) {
			require.Contains(t, refusalOf(t, head+test.text), test.refusal)
		})
	}
}
