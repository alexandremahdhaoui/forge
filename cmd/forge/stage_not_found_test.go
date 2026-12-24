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

package main

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestAStageThatLeftForgeYAMLNamesItsLivingEnvironmentsAndHowToDeleteThem(t *testing.T) {
	config := forge.Spec{ArtifactStorePath: filepath.Join(t.TempDir(), "artifact-store.yaml")}
	assert.EqualError(t, errStageNotFound(config, "gone"), "test stage not found: gone")

	store, err := forge.ReadOrCreateArtifactStore(config.ArtifactStorePath)
	require.NoError(t, err)
	forge.AddOrUpdateTestEnvironment(&store, &forge.TestEnvironment{ID: "env-1", Name: "gone"})
	forge.AddOrUpdateTestEnvironment(&store, &forge.TestEnvironment{ID: "env-2", Name: "other"})
	require.NoError(t, forge.WriteArtifactStore(config.ArtifactStorePath, store))

	assert.EqualError(t, errStageNotFound(config, "gone"), "test stage not found: gone\n"+
		`the environment env-1 of this stage still exists, put the stage back into forge.yaml and run "forge test delete-env gone env-1"`)
}
