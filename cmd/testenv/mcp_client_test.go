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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
	"github.com/stretchr/testify/require"
)

func chdirIntoWorkspaceMember(t *testing.T, modulePath string) {
	t.Helper()

	root := t.TempDir()
	member := filepath.Join(root, "member")
	require.NoError(t, os.MkdirAll(member, 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(root, "go.work"),
		[]byte("go 1.26\n\nuse ./member\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(member, "go.mod"),
		[]byte("module "+modulePath+"\n\ngo 1.26\n"), 0o600))

	cwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(member))
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	t.Setenv("GOWORK", "")
	t.Setenv("GOFLAGS", "")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")
	t.Setenv("FORGE_RUN_LOCAL_BASEDIR", "")
}

func TestAWorkspaceMemberRunsUnversionedFromTheCallersDirectoryWithoutTheLocalFlag(t *testing.T) {
	chdirIntoWorkspaceMember(t, "example.com/member")

	engine, err := resolveEngineURI("forge://example.com/member/cmd/testenv-thing@v0.58.1")
	require.NoError(t, err)

	require.Equal(t, engineInvocation{
		command: "go",
		args:    []string{"run", "example.com/member/cmd/testenv-thing"},
	}, engine)
}

func TestAMemberOutsideTheWorkspaceMaterializesThroughForgeFactoryFromTheCallersDirectory(t *testing.T) {
	chdirIntoWorkspaceMember(t, "example.com/member")

	factory, err := toolresolver.ForgeFactory()
	require.NoError(t, err)

	engine, err := resolveEngineURI("forge://example.com/other/cmd/tool@v2.0.0")
	require.NoError(t, err)

	require.Equal(t, engineInvocation{
		command: factory.Path,
		args:    append(append([]string{}, factory.Args...), "run", "--quiet", "example.com/other/cmd/tool@v2.0.0", "--", "--mcp"),
	}, engine)
}

func pinTestenvVersion(t *testing.T, version string) {
	t.Helper()

	previousVersion, previousCommit, previousTime := Version, CommitSHA, BuildTimestamp
	Version, CommitSHA, BuildTimestamp = version, "abc1234", "now"
	t.Cleanup(func() { Version, CommitSHA, BuildTimestamp = previousVersion, previousCommit, previousTime })
}

func TestForgesOwnEngineRunsFromTheForgeModuleDirectory(t *testing.T) {
	forgeRepo, err := forgepath.FindForgeRepo()
	require.NoError(t, err)

	chdirIntoWorkspaceMember(t, "example.com/member")
	require.NoError(t, os.WriteFile("go.mod", []byte(`module example.com/member

go 1.26

require github.com/alexandremahdhaoui/forge v0.0.0

replace github.com/alexandremahdhaoui/forge => `+forgeRepo+"\n"), 0o600))
	pinTestenvVersion(t, "v0.58.1")

	engine, err := resolveEngineURI("forge://testenv-stub")
	require.NoError(t, err)

	require.Equal(t, "go", engine.command)
	require.Equal(t, []string{"run", "github.com/alexandremahdhaoui/forge/cmd/testenv-stub@v0.58.1"}, engine.args)
	require.Equal(t, forgeRepo, engine.dir)
}

func TestAFullForgeModulePathIsOneOfForgesOwnEngines(t *testing.T) {
	chdirIntoWorkspaceMember(t, "example.com/member")
	pinTestenvVersion(t, "v0.58.1")

	engine, err := resolveEngineURI("forge://github.com/alexandremahdhaoui/forge/cmd/testenv-stub")
	require.NoError(t, err)

	require.Equal(t, "go", engine.command)
	require.Equal(t, []string{"run", "github.com/alexandremahdhaoui/forge/cmd/testenv-stub@v0.58.1"}, engine.args)
}

func TestADevTestenvOutsideAForgeWorkspaceWithNoSourceDirRefusesToRunABuiltinAndNamesBothSources(t *testing.T) {
	chdirIntoWorkspaceMember(t, "example.com/member")
	pinTestenvVersion(t, "dev")

	_, err := resolveEngineURI("forge://testenv-stub")
	require.Error(t, err)
	require.Contains(t, err.Error(), "dev is not a release tag")
	require.Contains(t, err.Error(), "no stamped source directory")
	require.Contains(t, err.Error(), "FORGE_RUN_LOCAL_BASEDIR is unset")
}

func TestForgesOwnEngineRunsFromTheCallersDirectoryWhenTheWorkspaceCarriesForge(t *testing.T) {
	chdirIntoWorkspaceMember(t, "github.com/alexandremahdhaoui/forge")

	engine, err := resolveEngineURI("forge://testenv-stub")
	require.NoError(t, err)

	require.Equal(t, engineInvocation{
		command: "go",
		args:    []string{"run", "github.com/alexandremahdhaoui/forge/cmd/testenv-stub"},
	}, engine)
}

func TestAnEngineURIWithoutTheForgeSchemeIsRefused(t *testing.T) {
	_, err := resolveEngineURI("alias://setup")
	require.Error(t, err)

	_, err = resolveEngineURI("forge://")
	require.Error(t, err)
}
