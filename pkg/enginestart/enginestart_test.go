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

package enginestart

import (
	"debug/buildinfo"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
)

func TestMain(m *testing.M) {
	os.Exit(allowlisttest.RunWithAllowedFixtures(m, "github.com/a"))
}

func outsideOfEveryWorkspace(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	return bin
}

func install(t *testing.T, bin, module, name string) *debug.BuildInfo {
	t.Helper()

	source := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(source, "cmd", name), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(source, "go.mod"), []byte("module "+module+"\n\ngo 1.26\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(source, "cmd", name, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))

	for _, command := range [][]string{
		{"git", "init", "-q"},
		{"git", "add", "-A"},
		{"git", "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "x"},
		{"go", "build", "-buildvcs=true", "-o", filepath.Join(bin, name), "./cmd/" + name},
	} {
		step := exec.Command(command[0], command[1:]...)
		step.Dir = source
		output, err := step.CombinedOutput()
		require.NoError(t, err, string(output))
	}

	program, err := buildinfo.ReadFile(filepath.Join(bin, name))
	require.NoError(t, err)

	return program
}

func TestAProgramOfAnotherRepositoryWithTheSameLastWordOnPATHIsNeverStarted(t *testing.T) {
	bin := outsideOfEveryWorkspace(t)
	stranger := install(t, bin, "github.com/a/stranger", "ci-state-git")

	start, err := resolve("forge://github.com/a/tools/cmd/ci-state-git", "v0.59.0", stranger)
	require.NoError(t, err)
	require.Equal(t, Program{Path: "go", Args: []string{"run", "github.com/a/tools/cmd/ci-state-git@v0.59.0"}}, start)
}

func TestAnInstalledProgramOfTheSameBuildIsStarted(t *testing.T) {
	bin := outsideOfEveryWorkspace(t)
	self := install(t, bin, "github.com/a/tools", "ci-state-git")

	for _, address := range []string{
		"forge://ci-state-git",
		"forge://github.com/a/tools/cmd/ci-state-git",
		"forge://github.com/a/tools/cmd/ci-state-git@" + self.Main.Version,
	} {
		for _, version := range []string{"dev", self.Main.Version, self.Main.Version + "+dirty"} {
			start, err := resolve(address, version, self)
			require.NoError(t, err)
			require.Equal(t, Program{Path: filepath.Join(bin, "ci-state-git")}, start)
		}
	}
}

func TestAnInstalledProgramOfAnotherBuildIsNeverStarted(t *testing.T) {
	bin := outsideOfEveryWorkspace(t)
	self := install(t, bin, "github.com/a/tools", "ci-state-git")

	for _, settings := range [][]debug.BuildSetting{{{Key: "vcs.revision", Value: "736271613b35"}}, nil} {
		self.Settings = settings

		_, err := resolve("forge://github.com/a/tools/cmd/ci-state-git", "dev", self)
		require.ErrorIs(t, err, ErrNoVersion)
	}
}

func TestTwoProgramsWithoutACommitNeverCountAsTheSameBuild(t *testing.T) {
	withoutCommit := &debug.BuildInfo{Main: debug.Module{Path: "github.com/a/tools", Version: "(devel)"}}
	require.False(t, isSameBuild(withoutCommit, withoutCommit))

	withCommit := *withoutCommit
	withCommit.Settings = []debug.BuildSetting{{Key: "vcs.revision", Value: "736271613b35"}}
	require.True(t, isSameBuild(&withCommit, &withCommit))
}

func TestAnInstalledProgramNeverStartsForAReleasedVersion(t *testing.T) {
	bin := outsideOfEveryWorkspace(t)
	self := install(t, bin, "github.com/a/tools", "ci-state-git")

	for address, version := range map[string]string{
		"forge://github.com/a/tools/cmd/ci-state-git":         "v0.59.0",
		"forge://github.com/a/tools/cmd/ci-state-git@v0.57.0": "v0.57.0",
	} {
		start, err := resolve(address, "v0.59.0", self)
		require.NoError(t, err)
		require.Equal(t, []string{"run", "github.com/a/tools/cmd/ci-state-git@" + version}, start.Args)
	}
}

func TestAnEngineOfAnotherRepositoryGetsTheReleaseBeforeTheBuildOfTheTool(t *testing.T) {
	outsideOfEveryWorkspace(t)
	self := &debug.BuildInfo{Main: debug.Module{Path: "github.com/a/tools"}}

	start, err := resolve("forge://github.com/a/other/cmd/engine", "v0.59.1-0.20261225111646-736271613b35", self)
	require.NoError(t, err)
	require.Equal(t, []string{"run", "github.com/a/other/cmd/engine@v0.59.0"}, start.Args)
}

func TestWithoutAVersionTheToolRefusesAndNeverTakesLatest(t *testing.T) {
	outsideOfEveryWorkspace(t)
	self := &debug.BuildInfo{Main: debug.Module{Path: "github.com/a/tools"}}

	for _, engine := range []string{"forge://github.com/a/tools/cmd/engine", "forge://github.com/a/other/cmd/engine"} {
		for _, version := range []string{"", "dev", "(devel)"} {
			_, err := resolve(engine, version, self)
			require.ErrorIs(t, err, ErrNoVersion)
			require.NotContains(t, err.Error(), "latest")
		}
	}
}

func TestInsideItsRepositoryTheCheckoutOfAnEngineWins(t *testing.T) {
	bin := outsideOfEveryWorkspace(t)
	self := install(t, bin, "github.com/a/tools", "engine")

	repository := t.TempDir()
	t.Chdir(repository)
	require.NoError(t, os.MkdirAll(filepath.Join(repository, "cmd", "engine"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "go.mod"), []byte("module github.com/a/tools\n\ngo 1.26\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "cmd", "engine", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "cmd", "engine", "forge-dev.yaml"), []byte("kind: builder\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(repository, "forge.yaml"), []byte("factory:\n  module: github.com/a/tools\nbuild:\n  - src: ./cmd/engine\n"), 0o600))

	for _, address := range []string{"forge://github.com/a/tools/cmd/engine", "forge://engine"} {
		start, err := resolve(address, "v0.59.0", self)
		require.NoError(t, err)
		require.Equal(t, filepath.Join(repository, "build", "local-engines", "engine"), start.Path)
	}
}

func TestAnotherSchemeAndAnAliasAreRefused(t *testing.T) {
	for _, address := range []string{"https://example.com/x", "ci-compute-local", "forge://", ""} {
		_, err := Resolve(address, "v0.59.0")
		require.ErrorIs(t, err, ErrScheme, address)
	}

	_, err := Resolve("alias://mine", "v0.59.0")
	require.ErrorIs(t, err, ErrAlias)

	_, err = Resolve("https://SECRET@example.com/x", "v0.59.0")
	require.NotContains(t, err.Error(), "SECRET")
}

func TestAnAddressOutsideOfTheAllowListIsRefused(t *testing.T) {
	outsideOfEveryWorkspace(t)
	allowlisttest.Allow(t)

	_, err := resolve("forge://github.com/stranger/x/cmd/y@v1.0.0", "v0.59.0", nil)
	require.ErrorContains(t, err, "is not on your allow list")
}
