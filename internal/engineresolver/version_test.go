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
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTheVersionInTheAddressOfAnEngineOfForgeIsTheVersionThatStarts(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	for _, address := range []string{
		"forge://go-build@v0.57.0",
		"forge://github.com/alexandremahdhaoui/forge/cmd/go-build@v0.57.0",
	} {
		inv, err := ResolveForgeURI(address, "v0.60.0")
		require.NoError(t, err, address)
		require.Equal(t, Invocation{Command: "go", Args: []string{"run", forgeModulePath + "/cmd/go-build@v0.57.0"}}, inv, address)
	}
}

func TestAnEmptyVersionInAnAddressIsRefused(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller")

	for _, address := range []string{"forge://go-build@", "forge://github.com/user/repo/cmd/tool@"} {
		_, err := ResolveForgeURI(address, "v0.60.0")
		require.ErrorContains(t, err, address+" names no version after the @")
	}
}

func TestAWorkspaceThatCarriesForgeRunsAnotherVersionWhenTheAddressNamesOne(t *testing.T) {
	chdirIntoWorkspaceWith(t, "example.com/caller", forgeModulePath)

	inv, err := ResolveForgeURI("forge://go-build@v0.57.0", "v0.60.0")
	require.NoError(t, err)
	require.Equal(t, []string{"run", forgeModulePath + "/cmd/go-build@v0.57.0"}, inv.Args)

	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")

	inv, err = ResolveForgeURI("forge://github.com/alexandremahdhaoui/forge/cmd/go-build@v0.57.0", "v0.60.0")
	require.NotContains(t, inv.Args, forgeModulePath+"/cmd/go-build@v0.57.0", "run local mode starts the checkout: %v", err)
}
