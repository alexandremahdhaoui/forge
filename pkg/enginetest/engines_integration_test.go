//go:build integration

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

package enginetest_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/enginetest"
)

const repositoryRoot = "../.."

func startEnginesOfThisCheckout(t *testing.T) {
	t.Helper()

	root, err := filepath.Abs(repositoryRoot)
	require.NoError(t, err)
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")
	t.Setenv("FORGE_RUN_LOCAL_BASEDIR", root)
}

func TestEveryEngineOfForgeKeepsTheContract(t *testing.T) {
	startEnginesOfThisCheckout(t)
	enginetest.TestEveryEngine(t, repositoryRoot)
}

func TestTheProgramForgePrintsItsVersion(t *testing.T) {
	enginetest.TestTheVersion(t, "forge", filepath.Join(repositoryRoot, "build", "bin", "forge"))
}

func TestEveryEngineThatDeclaresFrozenRefusesAStaleLockfile(t *testing.T) {
	startEnginesOfThisCheckout(t)

	specs := map[string]map[string]any{
		"go-build": {},
		"generic-builder": {
			"command": "go",
			"args":    []string{"build", "-o", "{{ .Dest }}/probe", "."},
		},
	}

	for _, engine := range enginetest.Engines(t, repositoryRoot) {
		if !engine.Frozen {
			continue
		}

		t.Run(engine.Name, func(t *testing.T) {
			require.Contains(t, specs, engine.Name, "a new engine declares frozen and needs a spec here")
			enginetest.TestAFrozenBuild(t, engine, specs[engine.Name])
		})
	}
}
