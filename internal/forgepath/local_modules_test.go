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

package forgepath

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/stretchr/testify/require"
)

func plantModules(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	for name, content := range files {
		file := filepath.Join(root, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}

	for dir, remote := range map[string]string{
		"own":     "git@github.com:alexandremahdhaoui/own.git",
		"foreign": "git@github.com:stranger/foreign.git",
	} {
		dir = filepath.Join(root, dir)
		require.NoError(t, os.MkdirAll(dir, 0o750))
		require.NoError(t, exec.Command("git", "init", "-q", dir).Run())
		require.NoError(t, exec.Command("git", "-C", dir, "remote", "add", "origin", remote).Run())
	}

	t.Chdir(filepath.Join(root, "own"))
	t.Setenv("GOWORK", "")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")
	allowlisttest.Allow(t)

	return root
}

const (
	ownModule     = "module github.com/alexandremahdhaoui/own\n\ngo 1.26\n"
	foreignModule = "module github.com/alexandremahdhaoui/library\n\ngo 1.26\n"
	ownPackage    = "github.com/alexandremahdhaoui/own/cmd/engine"
)

func TestAnEngineOfAWorkspaceRunsOnlyWhenEveryLocalModuleIsAllowed(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"a member": {
			"go.work":        "go 1.26\n\nuse (\n\t./own\n\t\"./foreign\"\n)\n",
			"own/go.mod":     ownModule,
			"foreign/go.mod": foreignModule,
		},
		"a replacement in go.work": {
			"go.work":        "go 1.26\n\nuse ./own\n\nreplace github.com/alexandremahdhaoui/library => ./foreign\n",
			"own/go.mod":     ownModule,
			"foreign/go.mod": foreignModule,
		},
		"a replacement in go.mod": {
			"go.work":        "go 1.26\n\nuse ./own\n",
			"own/go.mod":     ownModule + "\nreplace github.com/alexandremahdhaoui/library v1.0.0 => ../foreign\n",
			"foreign/go.mod": foreignModule,
		},
	} {
		t.Run(name, func(t *testing.T) {
			plantModules(t, files)

			_, _, err := RunWorkspaceMember(ownPackage)
			require.ErrorContains(t, err, "the repository github.com/stranger/foreign is not on your allow list")

			allowlisttest.Allow(t, "github.com/stranger/foreign")
			_, args, err := RunWorkspaceMember(ownPackage)
			require.NoError(t, err)
			require.Equal(t, []string{"run", ownPackage}, args)
		})
	}
}

func TestTheWorkspaceThatTheEnvironmentNamesIsChecked(t *testing.T) {
	root := plantModules(t, map[string]string{
		"go.work":        "go 1.26\n\nuse ./own\n",
		"other/go.work":  "go 1.26\n\nuse (\n\t../own\n\t../foreign\n)\n",
		"own/go.mod":     ownModule,
		"foreign/go.mod": foreignModule,
	})

	_, _, err := RunWorkspaceMember(ownPackage)
	require.NoError(t, err)

	t.Setenv("GOWORK", filepath.Join(root, "other", "go.work"))
	_, _, err = RunWorkspaceMember(ownPackage)
	require.ErrorContains(t, err, "github.com/stranger/foreign")
}

func TestAWorkspaceFileInsideADeniedRepositoryIsRefused(t *testing.T) {
	root := plantModules(t, map[string]string{
		"foreign/go.work": "go 1.26\n\nuse ../own\n",
		"own/go.mod":      ownModule,
	})
	t.Setenv("GOWORK", filepath.Join(root, "foreign", "go.work"))

	_, _, err := RunWorkspaceMember(ownPackage)
	require.ErrorContains(t, err, "github.com/stranger/foreign")
}

func TestAProgramOfAnotherRepositoryIsStampedWithTheCheckoutThatReplacesForge(t *testing.T) {
	root := plantModules(t, map[string]string{
		"own/go.mod":      ownModule + "\nreplace " + forgeModule + " => ../forge\n",
		"released/go.mod": ownModule + "\nreplace " + forgeModule + " => " + forgeModule + " v0.60.0\n",
	})

	const stamp = "-X " + forgeModule + "/internal/forgepath.SourceDir="

	require.Equal(t, stamp+filepath.Join(root, "forge"), SourceDirLDFlag(filepath.Join(root, "own")))
	require.Equal(t, stamp+filepath.Join(root, "released"), SourceDirLDFlag(filepath.Join(root, "released")))
}

func TestAnEngineIsNotBuiltFromSourceWithAReplacementThatIsDenied(t *testing.T) {
	root := plantModules(t, map[string]string{
		"own/go.mod":             ownModule + "\nreplace github.com/alexandremahdhaoui/library => ../foreign\n",
		"own/cmd/engine/main.go": "package main\n\nfunc main() {}\n",
		"foreign/go.mod":         foreignModule,
	})

	_, err := BuildEngineFromSource(filepath.Join(root, "own", "cmd", "engine"), "engine")
	require.ErrorContains(t, err, "the repository github.com/stranger/foreign is not on your allow list")
	require.NoDirExists(t, filepath.Join(root, "own", "build"))
}
