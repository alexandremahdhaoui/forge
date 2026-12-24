//go:build unit

// Copyright 2024 Alexandre Mahdhaoui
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

func TestTheEnvFileIsEnvrcUnlessForgeYamlNamesAnother(t *testing.T) {
	for line, want := range map[string]string{"": ".envrc", "envFile: ''\n": ".envrc", "envFile: custom.env\n": "custom.env"} {
		spec, err := readText(t, head+line)
		require.NoError(t, err)
		require.Equal(t, want, spec.EnvFile)
	}
}

func TestABuildEntryBelongsToOneStage(t *testing.T) {
	const fixture = head + `build:
  - name: fixture
    src: .
    engine: forge://container-build
test:
  - name: integration
    runner: forge://go-test
    needs:
      - fixture
`

	spec, err := readText(t, fixture)
	require.NoError(t, err)
	require.Equal(t, map[string]string{"fixture": "integration"}, spec.OwnedBuilds())

	require.Contains(t, refusalOf(t, fixture+"  - name: e2e\n    runner: forge://go-test\n    needs:\n      - fixture\n"),
		`build entry "fixture" is needed by both "integration" and "e2e"`)
}

func TestFrozenIsTrueUnlessTheRepoSaysOtherwise(t *testing.T) {
	var spec Spec
	require.True(t, spec.FrozenBuild())

	off := false
	spec.Frozen = &off
	require.False(t, spec.FrozenBuild())
}
