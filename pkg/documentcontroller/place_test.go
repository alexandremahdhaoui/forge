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
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func TestAPathOfKeysAndIndexesFindsItsPlaceOrTheLastKnownKey(t *testing.T) {
	const file = `paths:
  /consent:
    post:
      "x-ports":
        - kind: clock
          instant: 1
        -
      responses:
        200:
          description: fine
    get: &shared
      summary: x
    head: *shared
`

	for name, test := range map[string]struct {
		content string
		steps   []any
		want    string
	}{
		"a key below an index":           {file, []any{"paths", "/consent", "post", "x-ports", 0, "instant"}, "6:11-18 paths./consent.post.x-ports[0].instant"},
		"a key in quotes":                {file, []any{"paths", "/consent", "post", "x-ports"}, "4:7-16 paths./consent.post.x-ports"},
		"an entry of a list":             {file, []any{"paths", "/consent", "post", "x-ports", 0}, "5:11-15 paths./consent.post.x-ports[0]"},
		"an empty entry":                 {file, []any{"paths", "/consent", "post", "x-ports", 1, "kind"}, "4:7-16 paths./consent.post.x-ports[1].kind"},
		"an index after the end":         {file, []any{"paths", "/consent", "post", "x-ports", 2}, "4:7-16 paths./consent.post.x-ports[2]"},
		"a negative index":               {file, []any{"paths", "/consent", "post", "x-ports", -1}, "4:7-16 paths./consent.post.x-ports[-1]"},
		"a key that looks like an index": {file, []any{"paths", "/consent", "post", "responses", 200}, "9:9-12 paths./consent.post.responses[200]"},
		"a key below an alias":           {file, []any{"paths", "/consent", "head", "summary"}, "12:7-14 paths./consent.head.summary"},
		"a key that does not exist":      {file, []any{"paths", "/consent", "put", "summary"}, "2:3-11 paths./consent.put.summary"},
		"a step that is no key":          {file, []any{"paths", 1.5}, "1:1-6 paths.1.5"},
		"no path":                        {file, nil, "1:1-1 "},
		"a text that is no YAML":         {"a: [", []any{"a"}, "1:1-1 a"},
		"a proto file":                   {"syntax = \"proto3\";\n\nmessage A {}\n", []any{"A"}, "1:1-1 A"},
		"an empty file":                  {"", []any{"a"}, "1:1-1 a"},
	} {
		t.Run(name, func(t *testing.T) {
			found := documentcontroller.FindingAt("a.yaml", test.content, documenttypes.RuleRefused, "no", test.steps...)

			require.Equal(t, test.want, fmt.Sprintf("%d:%d-%d %s", found.Line, found.Column, found.EndColumn, found.Field))
			require.Equal(t, "a.yaml refused no", fmt.Sprintf("%s %s %s", found.Path, found.Rule, found.Message))
		})
	}
}
