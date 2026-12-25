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

package enginetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestForgeAcceptsEveryKeyThatAGuideShows(t *testing.T) {
	assert.Greater(t, TestEveryGuide(t, "../.."), 50)
}

var enginesOfForge = []engineHome{{module: "github.com/alexandremahdhaoui/forge", directory: "../.."}}

func TestTheGuidesOfOneRepositoryKeepTheEnginesOfAnotherOneUnchecked(t *testing.T) {
	block := "- name: a\n  src: .\n  engine: forge://github.com/a/b/cmd/go-build\n  spec:\n    planted: x\n"

	forgeYAML, isForgeYAML := completed(block)
	require.True(t, isForgeYAML)
	assert.Empty(t, mistakesOfAnExample(block, forgeYAML, enginesOfForge))
}

func TestTheCheckOfTheGuidesFindsEachMistake(t *testing.T) {
	for block, want := range map[string]string{
		"- name: a\n  src: .\n  engine: forge://go-build\n  spec:\n    planted: x\n":                                                 `the key "planted" is unknown`,
		"- name: a\n  src: .\n  engine: forge://github.com/alexandremahdhaoui/forge/cmd/go-build@v0.60.0\n  spec:\n    planted: x\n": `the key "planted" is unknown`,
		"- name: a\n  src: .\n  engine: forge://github.com/a/b/cmd/go-build\n  planted: x\n":                                         `the key "planted" is unknown`,
		"engines:\n  - alias: a\n    type: testenv\n    testenv:\n      - engine: forge://testenv-kind\n":                            "forge://testenv-kind: forge no longer has the engine testenv-kind",
	} {
		forgeYAML, isForgeYAML := completed(block)
		require.True(t, isForgeYAML)

		mistakes := mistakesOfAnExample(block, forgeYAML, enginesOfForge)
		require.Len(t, mistakes, 1, block)
		assert.Contains(t, mistakes[0], want)
	}
}
