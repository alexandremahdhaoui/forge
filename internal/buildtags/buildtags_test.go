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

package buildtags_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/buildtags"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestEveryStageOfGoTestNamesItsBuildTagsOnce(t *testing.T) {
	tags, err := buildtags.OfEveryStage([]forge.TestSpec{
		{Name: "lint", Runner: "forge://go-lint"},
		{Name: "unit", Runner: "forge://go-test"},
		{Name: "slow", Runner: "forge://go-test@v0.58.1", Spec: map[string]any{"tags": []any{"integration", "slow"}}},
		{Name: "again", Runner: "forge://github.com/alexandremahdhaoui/forge/cmd/go-test", Spec: map[string]any{"tags": []any{"unit"}}},
		{Name: "script", Runner: "forge://generic-test-runner", Spec: map[string]any{"command": "sh"}},
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"unit", "integration,slow"}, tags)
}

func TestABuildTagThatIsNoTextIsRefusedWithItsStage(t *testing.T) {
	_, err := buildtags.OfEveryStage([]forge.TestSpec{
		{Name: "unit", Runner: "forge://go-test", Spec: map[string]any{"tags": []any{5}}},
	})
	require.ErrorContains(t, err, "reading spec.tags of the test stage unit")
}
