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
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestARefusedForgeYAMLOfAStartedProgramNamesItsRepositoryAndItsVersion(t *testing.T) {
	repository := plantRepository(t, "name: planted\nartifactStorePath: s.yaml\nbuild:\n  - name: a\n    src: .\n    engine: forge://go-build\n    planted: x\n")

	for _, args := range [][]string{
		{"init", "-q"},
		{"remote", "add", "origin", "https://user:secret@example.com/team/tools.git"},
		{"add", "forge.yaml"},
		{"-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "-m", "planted"},
		{"tag", "v1.2.3"},
	} {
		git := exec.Command("git", append([]string{"-C", repository.dir}, args...)...)
		git.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull)
		output, err := git.CombinedOutput()
		require.NoError(t, err, string(output))
	}

	started := repository.command("run", "a")
	started.Env = append(started.Env, materializedEnvVar+"=true")
	output, err := started.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(output), "reading the forge.yaml of example.com/team/tools v1.2.3 in "+repository.dir+": forge.yaml:7:5: ")
	assert.NotContains(t, string(output), "secret")

	output, err = repository.command("build").CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(output), "forge.yaml:7:5: ")
	assert.NotContains(t, string(output), "reading the forge.yaml of")

	t.Chdir(repository.dir)
	t.Setenv(materializedEnvVar, "")

	err = runLocalTarget("a", nil)
	require.ErrorContains(t, err, "forge.yaml:7:5: ")
	assert.NotContains(t, err.Error(), "reading the forge.yaml of")
}
