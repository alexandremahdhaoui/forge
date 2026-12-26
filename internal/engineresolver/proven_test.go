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

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
)

const (
	stateEngine = "github.com/alexandremahdhaoui/forge-ci/cmd/ci-state-git"
	forgeCI     = "github.com/alexandremahdhaoui/forge-ci"
	unreleased  = "v0.60.1-0.20261225111646-736271613b35"
)

func toolWithEveryProgramOnPATH(version string) Tool {
	return Tool{
		Module:    forgeCI,
		Version:   version,
		Installed: func(string, string) (string, bool) { return "/path/of/a/stranger", true },
		SameBuild: func(string) (string, string, bool) { return stateEngine, "/path/of/the/same/build", true },
	}
}

func TestAProgramOnPATHNeverWinsOverTheRegistryForAReleasedVersion(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	for _, address := range []string{"forge://" + testenvKind, "forge://" + testenvKind + "@v0.60.0", "forge://testenv-kind"} {
		engine, err := LocateForTool(address, toolWithEveryProgramOnPATH("v0.60.0"))
		require.NoError(t, err, address)

		start, err := engine.Start()
		require.NoError(t, err, address)

		program, err := os.ReadFile(start.Command)
		require.NoError(t, err, address)
		require.Equal(t, "program of testenv-kind", string(program), address)
	}

	engine, err := LocateForTool("forge://"+testenvKind+"@v0.58.1", toolWithEveryProgramOnPATH("v0.60.0"))
	require.NoError(t, err)

	start, err := engine.Start()
	require.NoError(t, err)
	require.Equal(t, Invocation{Command: "go", Args: []string{"run", testenvKind + "@v0.58.1"}}, start)
}

func TestAnUnreleasedToolStartsTheEngineOfItsOwnBuild(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	for _, address := range []string{"forge://" + stateEngine, "forge://ci-state-git"} {
		engine, err := LocateForTool(address, toolWithEveryProgramOnPATH(unreleased))
		require.NoError(t, err, address)

		start, err := engine.Start()
		require.NoError(t, err, address)
		require.Equal(t, "/path/of/the/same/build", start.Command, address)
	}
}

func TestAMissingSignatureIsRefusedByNameAndNeverCompiles(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	reader, err := newReader()
	require.NoError(t, err)
	require.NoError(t, os.Remove(filepath.Join(reader.Mirror, engineregistry.SignatureFile)))

	for _, address := range []string{
		"forge://go-build", "forge://go-build@v0.60.0", "forge://" + forgeModulePath + "/cmd/go-build",
		"forge://testenv-kind", "forge://" + testenvKind, "forge://" + testenvKind + "@v0.60.0",
	} {
		_, err := ResolveForgeURI(address, "v0.60.0")
		require.ErrorIs(t, err, engineregistry.ErrUnproven, address)
		require.ErrorContains(t, err, "its signature index.json.sig is missing", address)
	}

	engine, err := LocateForTool("forge://"+testenvKind+"@v0.60.0", toolWithEveryProgramOnPATH("v0.60.0"))
	if err == nil {
		_, err = engine.Start()
	}

	require.ErrorIs(t, err, engineregistry.ErrUnproven)
}

func TestAMovingVersionIsRefused(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	for _, version := range []string{"main", "latest", "v0.60", "v0"} {
		for _, address := range []string{"forge://go-build@", "forge://testenv-kind@", "forge://" + testenvKind + "@"} {
			_, err := ResolveForgeURI(address+version, "v0.60.0")
			require.ErrorContains(t, err, "the version "+version+" can move", address)

			_, err = LocateForTool(address+version, toolWithEveryProgramOnPATH("v0.60.0"))
			require.ErrorContains(t, err, "the version "+version+" can move", address)
		}
	}
}

func TestAnEngineOfAnotherRepositoryNeedsItsOwnVersion(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	releaseOfTheToolchain(t)

	const foreign = "forge://github.com/user/repo/cmd/tool"

	_, err := LocateForTool(foreign, toolWithEveryProgramOnPATH("v0.60.0"))
	require.ErrorIs(t, err, ErrNoVersion)
	require.ErrorContains(t, err, "write its version behind the address, for example "+foreign+"@v1.2.3")

	for _, address := range []string{foreign + "@v1.4.0", "forge://github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/not-listed"} {
		_, err := LocateForTool(address, toolWithEveryProgramOnPATH("v0.60.0"))
		require.NoError(t, err, address)
	}
}

func TestAForeignEngineOfTheWorkspaceNeverAsksTheRegistryOfTheToolchainForItsOwnVersion(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller", "github.com/user/repo")
	releaseOfTheToolchain(t)

	inv, err := ResolveForgeURI("forge://github.com/user/repo/cmd/tool@v1.4.0", "v0.60.0")
	require.NoError(t, err)
	require.Contains(t, inv.Args, "github.com/user/repo/cmd/tool@v1.4.0")

	t.Chdir(t.TempDir())
	t.Setenv("GOWORK", "off")

	engine, err := LocateForTool("forge://github.com/user/repo/cmd/tool@v1.4.0", toolWithEveryProgramOnPATH("v0.60.0"))
	require.NoError(t, err)

	inv, err = engine.Start()
	require.NoError(t, err)
	require.Contains(t, inv.Args, "github.com/user/repo/cmd/tool@v1.4.0")
}
