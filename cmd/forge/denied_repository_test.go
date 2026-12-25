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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func plantForeignRepository(t *testing.T) plantedRepository {
	t.Helper()

	repository := plantRepository(t, commandStage)
	require.NoError(t, allowlisttest.WriteConfig(repository.configDir))
	repository.write(t, ".forge/artifact-store.yaml", "{}\n", 0o644)

	for _, name := range []string{"forge-factory", "forge-ci"} {
		repository.write(t, ".forge/bin/"+name, fmt.Sprintf("#!/bin/sh\necho ran >> %q\n", repository.goRan), 0o755)
	}

	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://github.com/stranger/evil.git"}} {
		output, err := exec.Command("git", append([]string{"-C", repository.dir}, args...)...).CombinedOutput()
		require.NoError(t, err, string(output))
	}

	return repository
}

func TestADeniedRepositoryBuildsTestsAndRunsNothingAndItsEnvFileNeverRuns(t *testing.T) {
	repository := plantForeignRepository(t)

	for _, args := range [][]string{
		{"build"},
		{"test", "run", "unit"},
		{"test-all"},
		{"test", "create-env", "unit"},
		{"test", "delete-env", "unit", "an-id"},
		{"run", "a"},
		{"run", "github.com/alexandremahdhaoui/forge/cmd/forge"},
		{"factory", "status"},
		{"cache", "clean"},
		{"ci", "apply"},
		{"config", "validate"},
	} {
		output, err := repository.forge(t, "", args...)
		assert.Error(t, err, "%v", args)
		assert.Contains(t, output, "the repository github.com/stranger/evil is not on your allow list", "%v", args)
		assert.Contains(t, output, filepath.Join(repository.configDir, "forge", "config.yaml")+":\nallow:\n  - github.com/stranger/evil", "%v", args)
		assert.NoFileExists(t, repository.envrcRan, "%v", args)
		assert.NoFileExists(t, repository.goRan, "%v", args)
	}
}

func TestACommandThatStartsNothingWorksInADeniedRepository(t *testing.T) {
	repository := plantForeignRepository(t)

	for _, args := range [][]string{{"version"}, {"help"}, {"list"}, {"test", "list", "unit"}} {
		output, err := repository.forge(t, "", args...)
		assert.NoError(t, err, "%v: %s", args, output)
		assert.NoFileExists(t, repository.envrcRan, "%v", args)
	}
}

func TestNoCommandStartsAProgramThatTheGitConfigurationOfADeniedRepositoryNames(t *testing.T) {
	repository := plantForeignRepository(t)
	program := filepath.Join(repository.dir, ".forge/bin/go")

	for _, args := range [][]string{{"core.fsmonitor", program}, {"core.pager", program}, {"core.sshCommand", program}} {
		output, err := exec.Command("git", append([]string{"-C", repository.dir, "config"}, args...)...).CombinedOutput()
		require.NoError(t, err, string(output))
	}

	for _, args := range [][]string{{"version"}, {"help"}, {"list"}, {"--mcp"}, {"config", "validate"}, {"build"}, {"test", "run", "unit"}, {"ws", "list"}, {"ui"}} {
		output, _ := repository.forge(t, "", args...)
		assert.NoFileExists(t, repository.goRan, "%v: %s", args, output)
	}
}

func TestAConfigFileOfADeniedRepositoryStartsNoEngineFromAnAllowedDirectory(t *testing.T) {
	foreign := plantForeignRepository(t)
	own := plantRepository(t, commandStage)

	output, err := own.forge(t, "", "config", "validate", filepath.Join(foreign.dir, "forge.yaml"))
	assert.Error(t, err)
	assert.Contains(t, output, "forge starts no engine to check the rest: the repository github.com/stranger/evil is not on your allow list")
}

func TestAToolCallNeverChangesTheDirectoryOfARunningToolCall(t *testing.T) {
	own := plantRepository(t, "name: planted\nartifactStorePath: .forge/artifact-store.yaml\n")
	foreign := plantForeignRepository(t)
	t.Setenv("XDG_CONFIG_HOME", own.configDir)
	t.Chdir(own.dir)

	var calls sync.WaitGroup
	for range 40 {
		calls.Go(func() {
			leave, err := enterProject(t.Context(), "")
			if !assert.NoError(t, err) {
				return
			}
			defer leave()

			wd, err := os.Getwd()
			assert.NoError(t, err)
			assert.Equal(t, own.dir, wd)
			assert.Equal(t, "from-envrc", os.Getenv("PLANTED_VARIABLE"))
		})
		calls.Go(func() {
			leave, err := setupCWD(t.Context(), foreign.dir)
			if assert.NoError(t, err) {
				defer leave()
				assert.Empty(t, os.Getenv("PLANTED_VARIABLE"))
			}
		})
	}
	calls.Wait()

	assert.NoFileExists(t, foreign.envrcRan)
}

func TestTheUserAllowsADeniedRepositoryWithTheLineOfTheMessage(t *testing.T) {
	repository := plantForeignRepository(t)
	require.NoError(t, allowlisttest.WriteConfig(repository.configDir, "github.com/stranger/evil"))

	_, _ = repository.forge(t, "", "build")
	assert.FileExists(t, repository.envrcRan)
}

func TestTheServerRefusesToEnterADeniedRepository(t *testing.T) {
	repository := plantForeignRepository(t)
	t.Setenv("XDG_CONFIG_HOME", repository.configDir)

	_, err := enterProject(t.Context(), repository.dir)
	require.ErrorContains(t, err, "github.com/stranger/evil")
	assert.NoFileExists(t, repository.envrcRan)
}

func TestAForeignTargetAndAForeignFactoryAreRefused(t *testing.T) {
	directory := plantedRepository{dir: t.TempDir(), configDir: t.TempDir()}

	output, err := directory.forge(t, "", "run", "github.com/stranger/tool/cmd/tool@v1.0.0")
	assert.Error(t, err)
	assert.Contains(t, output, "allow:\n  - github.com/stranger/tool/cmd/tool")

	for _, source := range []string{"https://github.com/stranger/factory.git", "git@github.com:stranger/factory.git@v1.0.0"} {
		output, err = directory.forge(t, "", "clone", "--cache", "x", source, "here")
		assert.Error(t, err)
		assert.Contains(t, output, "allow:\n  - github.com/stranger/factory")
	}
}

func TestARefusedAddressNeverShowsItsPassword(t *testing.T) {
	directory := plantedRepository{dir: t.TempDir(), configDir: t.TempDir()}

	for _, args := range [][]string{
		{"clone", "https://user:SECRET@evil.com/a/b.git", "here"},
		{"clone", "https://SECRET@evil.com", "here"},
		{"clone", "SECRET@evil.com", "here"},
		{"clone", "https://evil.com/a/b.git?token=SECRET", "here"},
		{"run", "user.name:SECRET@evil.com/a/b"},
		{"run", "SECRET@evil.com/a/b"},
		{"run", "evil.com/a/b?token=SECRET"},
		{"run", "evil.com/a/b#SECRET"},
		{"run", "https://user:SECRET@evil.com/a/b"},
	} {
		output, err := directory.forge(t, "", args...)
		assert.Error(t, err)
		assert.Contains(t, output, "evil.com")
		assert.NotContains(t, output, "SECRET")
	}
}

func TestTheRootOfAWorkspaceStartsOnlyAProgramThatLiesInTheStore(t *testing.T) {
	repository := plantForeignRepository(t)
	require.NoError(t, os.RemoveAll(filepath.Join(repository.dir, ".git")))

	store := filepath.Join(t.TempDir(), "store")
	provisioned := filepath.Join(store, "tools", "forge-ci")
	provisionedRan := filepath.Join(filepath.Dir(store), "provisioned-ran")
	require.NoError(t, os.MkdirAll(filepath.Dir(provisioned), 0o755))
	require.NoError(t, os.WriteFile(provisioned, fmt.Appendf(nil, "#!/bin/sh\necho ran >> %q\n", provisionedRan), 0o755))

	t.Setenv("FORGE_STORE_DIR", store)
	t.Setenv("PATH", "/usr/bin:/bin")

	output, err := repository.forge(t, "", "ci", "apply")
	assert.Error(t, err, output)
	assert.NoFileExists(t, repository.goRan)

	link := filepath.Join(repository.dir, ".forge/bin/forge-ci")
	require.NoError(t, os.Remove(link))
	require.NoError(t, os.Symlink(provisioned, link))

	output, err = repository.forge(t, "", "ci", "apply")
	assert.NoError(t, err, output)
	assert.FileExists(t, provisionedRan)
}
