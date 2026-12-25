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

package engineresolver

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/registrytest"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

const (
	testenvKind = "github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-kind"
	hexagonal   = "github.com/alexandremahdhaoui/forge-dev-codegen/cmd/hexagonal-rust"
)

func releaseWith(t *testing.T, tools func(directory string) []registrytypes.Tool) {
	t.Helper()

	directory, key := t.TempDir(), registrytest.NewKey(t)
	registrytest.Write(t, directory, key, engineregistry.Toolchain, "v0.60.0", tools(directory)...)

	reader := engineregistry.Reader{Address: engineregistry.Toolchain, Cache: t.TempDir(), Store: t.TempDir(), Mirror: directory, Keys: key.PublicKeys}
	previous := newReader
	newReader = func() (engineregistry.Reader, error) { return reader, nil }
	t.Cleanup(func() { newReader = previous })
}

func releaseOfTheToolchain(t *testing.T) {
	t.Helper()

	releaseWith(t, func(directory string) []registrytypes.Tool {
		return []registrytypes.Tool{
			registrytest.Tool(t, directory, testenvKind, []byte("program of testenv-kind")),
			registrytest.Tool(t, directory, forgeModulePath+"/cmd/go-build", []byte("program of go-build")),
			{Name: "hexagonal-rust", Address: hexagonal, Kind: "mcp-server"},
			{Name: "git-lfs"},
		}
	})
}

func requireProgram(t *testing.T, address, want string) {
	t.Helper()

	inv, err := ResolveForgeURI(address, "v0.60.0")
	require.NoError(t, err, address)
	require.Empty(t, inv.Args, address)

	program, err := os.ReadFile(inv.Command)
	require.NoError(t, err, address)
	require.Equal(t, want, string(program), address)
}

func TestTheReleasedProgramStartsForAShortNameAndForAnAddress(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	for _, address := range []string{"forge://testenv-kind", "forge://testenv-kind@v0.60.0", "forge://" + testenvKind, "forge://" + testenvKind + "@v0.60.0"} {
		requireProgram(t, address, "program of testenv-kind")
	}

	for _, address := range []string{"forge://go-build", "forge://go-build@v0.60.0", "forge://" + forgeModulePath + "/cmd/go-build"} {
		requireProgram(t, address, "program of go-build")
	}
}

func TestAnEngineWithoutAProgramForThisPlatformIsCompiled(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	for _, address := range []string{"forge://hexagonal-rust", "forge://" + hexagonal} {
		inv, err := ResolveForgeURI(address, "v0.60.0")
		require.NoError(t, err)
		require.Equal(t, Invocation{Command: "go", Args: []string{"run", hexagonal + "@v0.60.0"}}, inv)
	}
}

func TestAnOldVersionInAnAddressIsCompiledBecauseItsReleaseHasNoRegistry(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	inv, err := ResolveForgeURI("forge://"+testenvKind+"@v0.16.0", "v0.60.0")
	require.NoError(t, err)
	require.Equal(t, []string{"run", testenvKind + "@v0.16.0"}, inv.Args)

	_, err = ResolveForgeURI("forge://testenv-kind@v0.16.0", "v0.60.0")
	require.ErrorIs(t, err, engineregistry.ErrNoRegistry)
}

func TestAForgeBetweenTwoReleasesReadsTheRegistryOfTheReleaseBefore(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	inv, err := ResolveForgeURI("forge://hexagonal-rust", "v0.60.1-0.20261225111646-736271613b35")
	require.NoError(t, err)
	require.Equal(t, []string{"run", hexagonal + "@v0.60.0"}, inv.Args)

	_, err = ResolveForgeURI("forge://hexagonal-rust", "dev")
	require.ErrorContains(t, err, `forge has the version "dev", which belongs to no release`)
}

func TestAnUnknownShortNameIsRefusedWithTheRegistryAndSimilarNames(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	_, err := ResolveForgeURI("forge://testenv-kin", "v0.60.0")
	require.ErrorIs(t, err, engineregistry.ErrUnknownEngine)
	require.ErrorContains(t, err, "the registry "+engineregistry.Toolchain+" v0.60.0 has no engine testenv-kin. Similar names: testenv-kind")

	_, err = ResolveForgeURI("forge://git-lfs", "v0.60.0")
	require.ErrorContains(t, err, "git-lfs is a program and no engine")
}

func TestTheOldAddressOfAnEngineThatLeftForgeNamesItsShortName(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	_, err := ResolveForgeURI("forge://"+forgeModulePath+"/cmd/testenv-kind", "v0.60.0")
	require.ErrorIs(t, err, engineregistry.ErrUnknownEngine)
	require.ErrorContains(t, err, "Write forge://testenv-kind when the engine lives in another repository")

	inv, err := ResolveForgeURI("forge://"+forgeModulePath+"/cmd/testenv-kind@v0.54.0", "v0.60.0")
	require.NoError(t, err)
	require.Equal(t, []string{"run", forgeModulePath + "/cmd/testenv-kind@v0.54.0"}, inv.Args)
}

func TestASignedRegistryNeverWidensTheAllowList(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	allowlisttest.Allow(t)
	releaseWith(t, func(directory string) []registrytypes.Tool {
		return []registrytypes.Tool{registrytest.Tool(t, directory, "example.org/stranger/cmd/evil", []byte("evil"))}
	})

	for _, address := range []string{"forge://evil", "forge://example.org/stranger/cmd/evil", "forge://example.org/stranger/cmd/evil@v0.60.0"} {
		_, err := ResolveForgeURI(address, "v0.60.0")
		require.ErrorContains(t, err, "the address example.org/stranger/cmd/evil is not on your allow list", address)
	}
}

func TestAProgramThatChangedByOneByteIsRefusedAndNeverCompiledInstead(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseWith(t, func(directory string) []registrytypes.Tool {
		tool := registrytest.Tool(t, directory, testenvKind, []byte("program of testenv-kind"))
		for _, program := range tool.Platforms {
			require.NoError(t, os.WriteFile(filepath.Join(directory, program.Asset), []byte("program of testenv-kinD"), 0o600))
		}

		return []registrytypes.Tool{tool}
	})

	_, err := ResolveForgeURI("forge://testenv-kind", "v0.60.0")
	require.ErrorContains(t, err, "so forge does not start it")
}

func workspaceWithMembers(t *testing.T, list string) string {
	t.Helper()

	root := chdirIntoWorkspaceWith(t, "example.com/caller")
	writeFile(t, filepath.Join(root, "forge-factory.yaml"), "name: x\n")
	writeFile(t, filepath.Join(root, FactoryEnginesPath), list)

	registry, err := Load(nil, resolved(t, root))
	require.NoError(t, err)
	Use(registry)
	t.Cleanup(func() { Use(Registry{}) })

	return root
}

func TestAnEngineOfTheWorkspaceWinsOverTheRegistryAndRunsFromItsCheckoutInLocalMode(t *testing.T) {
	const list = "members:\n  - name: testenv-kind\n    address: github.com/user/repo/cmd/testenv-kind\n    kind: builder\n    directory: repo/cmd/testenv-kind\n"

	root := workspaceWithMembers(t, list)
	releaseOfTheToolchain(t)
	writeFile(t, filepath.Join(root, "repo", "go.mod"), "module github.com/user/repo\n\ngo 1.26\n")
	writeFile(t, filepath.Join(root, "repo", "cmd", "testenv-kind", "main.go"), "package main\n\nfunc main() {}\n")

	inv, err := ResolveForgeURI("forge://testenv-kind", "v0.60.0")
	require.NoError(t, err)
	require.Contains(t, inv.Args, "github.com/user/repo/cmd/testenv-kind")

	allowlisttest.Allow(t, "github.com/user/repo", root)
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")

	for _, address := range []string{"forge://testenv-kind", "forge://github.com/user/repo/cmd/testenv-kind"} {
		inv, err = ResolveForgeURI(address, "v0.60.0")
		require.NoError(t, err)
		require.Equal(t, Invocation{Command: filepath.Join(root, "repo", "build", "local-engines", "testenv-kind")}, inv)
	}
}

func TestANameWithTwoOwnersInTheWorkspaceIsRefusedWithBothAddresses(t *testing.T) {
	workspaceWithMembers(t, `members:
  - name: configgen-gen
    address: github.com/user/repo/a/cmd/configgen-gen
    kind: mcp-server
    directory: a/cmd/configgen-gen
  - name: configgen-gen
    address: github.com/user/repo/b/cmd/configgen-gen
    kind: mcp-server
    directory: b/cmd/configgen-gen
`)

	_, err := ResolveForgeURI("forge://configgen-gen", "v0.60.0")
	require.ErrorContains(t, err, "Write forge://github.com/user/repo/a/cmd/configgen-gen or forge://github.com/user/repo/b/cmd/configgen-gen")
}

func TestANameWithTwoOwnersInOneRepositoryIsRefusedWithBothDirectories(t *testing.T) {
	repository := t.TempDir()
	writeFile(t, filepath.Join(repository, "forge.yaml"), "factory:\n  module: github.com/user/repo\nbuild:\n  - src: ./a/gen\n  - src: ./b/gen\n")
	writeFile(t, filepath.Join(repository, "a", "gen", "forge-dev.yaml"), "kind: builder\n")
	writeFile(t, filepath.Join(repository, "b", "gen", "forge-dev.yaml"), "kind: builder\n")

	registry, err := Load(&forge.Spec{}, resolved(t, repository))
	require.NoError(t, err)
	Use(registry)
	t.Cleanup(func() { Use(Registry{}) })

	_, err = Locate("forge://gen", "v0.60.0")
	require.ErrorContains(t, err, "a/gen and b/gen have the same last word")
}

func TestARepositoryFindsItsOwnEnginesWithoutAnEntryInEngines(t *testing.T) {
	repository := t.TempDir()
	writeFile(t, filepath.Join(repository, "forge.yaml"), "name: x\nfactory:\n  module: github.com/user/repo\nbuild:\n  - name: mine\n    src: ./cmd/mine\n    engine: forge://go-build\n")
	writeFile(t, filepath.Join(repository, "cmd", "mine", "forge-dev.yaml"), "kind: builder\n")

	registry, err := Load(&forge.Spec{}, resolved(t, repository))
	require.NoError(t, err)

	target, dir, ok := registry.Lookup("mine")
	require.True(t, ok)
	require.Equal(t, "./cmd/mine", target)
	require.Equal(t, resolved(t, repository).Path(), dir)

	registry, err = Load(&forge.Spec{Engines: []forge.EngineConfig{{Alias: "mine", Engine: "forge://github.com/user/repo/cmd/other"}}}, resolved(t, repository))
	require.NoError(t, err)

	target, _, _ = registry.Lookup("mine")
	require.Equal(t, "forge://github.com/user/repo/cmd/other", target, "an entry in engines replaces the engine of the repository")
}

func TestAVersionForAnEngineInADirectoryIsRefused(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	registerGoBuildAs(t, "./cmd/go-build", t.TempDir())

	_, err := ResolveForgeURI("forge://go-build@v0.57.0", "v0.60.0")
	require.ErrorContains(t, err, "forge://go-build@v0.57.0 names a version, and the engine go-build runs from the directory ./cmd/go-build. Remove @v0.57.0")
}

func TestForgeKnowsItsOwnEnginesWithoutNetwork(t *testing.T) {
	engines, err := OwnEngines()
	require.NoError(t, err)

	directories, err := filepath.Glob(filepath.Join("..", "..", "cmd", "*", "forge-dev.yaml"))
	require.NoError(t, err)
	require.Len(t, engines, len(directories))
}
