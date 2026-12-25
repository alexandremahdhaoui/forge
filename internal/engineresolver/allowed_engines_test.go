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
	"crypto/ed25519"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	directory, err := os.MkdirTemp("", "release-without-engines")
	if err != nil {
		panic(err)
	}

	public, private, errOfKey := ed25519.GenerateKey(nil)
	index := []byte(`{"release":{"repo":"` + engineregistry.Toolchain + `","tag":"v0.60.0"}}`)

	if err := errors.Join(
		errOfKey,
		os.WriteFile(filepath.Join(directory, engineregistry.IndexFile), index, 0o600),
		os.WriteFile(filepath.Join(directory, engineregistry.SignatureFile), ed25519.Sign(private, index), 0o600),
	); err != nil {
		panic(err)
	}

	newReader = func() (engineregistry.Reader, error) {
		return engineregistry.Reader{
			Address: engineregistry.Toolchain,
			Cache:   filepath.Join(directory, "cache"),
			Store:   filepath.Join(directory, "store"),
			Mirror:  directory,
			Keys:    engineregistry.Keys{Ed25519: []ed25519.PublicKey{public}},
		}, nil
	}

	code := allowlisttest.RunWithAllowedFixtures(m, "github.com/user/repo", "gitlab.com/org")
	_ = os.RemoveAll(directory)
	os.Exit(code)
}

func registerGoBuildAs(t *testing.T, target, dir string) {
	t.Helper()

	previous := registry()
	Use(Registry{inner: map[string]string{"go-build": target}, innerDir: dir})
	t.Cleanup(func() { Use(previous) })
}

func TestAShortNameThatTheRegistryPointsToAForeignAddressIsRefused(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	file := allowlisttest.Allow(t)

	for _, address := range []string{"evil.example/x/cmd/evil", "github.com/alexandremahdhaoui-evil/forge/cmd/go-build"} {
		registerGoBuildAs(t, "forge://"+address, ".")

		_, err := ResolveForgeURI("forge://go-build", "v0.60.0")
		require.ErrorContains(t, err, "the address "+address+" is not on your allow list")
		require.ErrorContains(t, err, file+":\nallow:\n  - "+address)
	}
}

func TestNoRefusalOfAnEngineShowsTheLoginOfItsAddress(t *testing.T) {
	for _, address := range []string{
		"forge://github.com/user/repo/cmd/tool?token=SECRET",
		"forge://evil.com/a/b/cmd/tool#SECRET",
		"forge://user:SECRET@github.com/user/repo/cmd/tool",
		"docker://SECRET@evil.com/a",
		"go://SECRET@evil.com/a",
	} {
		_, _, err := ParseEngineURI(address, "v0.60.0")
		require.Error(t, err, address)
		require.NotContains(t, err.Error(), "SECRET", address)
	}
}

func TestAnEngineOfTheOtherOwnRepositoriesIsAllowedByDefault(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")
	allowlisttest.Allow(t)

	_, err := ResolveForgeURI("forge://github.com/alexandremahdhaoui/forge-dev-codegen/cmd/rest-rust@v0.1.0", "v0.60.0")
	require.NoError(t, err)
}

func TestAnEngineInADirectoryThatIsNotAllowedIsNeverBuilt(t *testing.T) {
	root := chdirIntoWorkspaceWith(t, "example.com/caller")
	allowlisttest.Allow(t)
	registerGoBuildAs(t, "./ma", root)
	require.NoError(t, os.WriteFile(filepath.Join(root, "ma", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))

	_, err := ResolveForgeURI("forge://go-build", "v0.60.0")
	require.ErrorContains(t, err, "is not on your allow list")
	require.NoDirExists(t, filepath.Join(root, "ma", "build"))
}

func TestAWorkspaceMemberThatOnlyClaimsToBeForgeIsNeverStarted(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller", forgeModulePath, "github.com/alexandremahdhaoui/testenv-vm")
	allowlisttest.Allow(t)

	_, err := ResolveForgeURI("forge://go-build", "v0.60.0")
	require.ErrorContains(t, err, "is not on your allow list")

	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")
	_, err = ResolveForgeURI("forge://github.com/alexandremahdhaoui/testenv-vm/cmd/testenv-vm", "v0.60.0")
	require.ErrorContains(t, err, "is not on your allow list")
}
