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

package allowlist

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	ownRemote     = "git@github.com:alexandremahdhaoui/own.git"
	foreignRemote = "https://github.com/stranger/foreign.git"
)

func allow(t *testing.T, entries ...string) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)

	file := filepath.Join(dir, "forge", "config.yaml")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte("allow: ["+strings.Join(entries, ", ")+"]\n"), 0o644))

	return file
}

func newDirectory(t *testing.T, elements ...string) string {
	t.Helper()

	dir := filepath.Join(elements...)
	require.NoError(t, os.MkdirAll(dir, 0o755))

	resolved, err := filepath.EvalSymlinks(dir)
	require.NoError(t, err)

	return resolved
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	output, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	require.NoError(t, err, string(output))
}

func newRepository(t *testing.T, dir, remote string) string {
	t.Helper()

	dir = newDirectory(t, dir)
	runGit(t, dir, "init", "-q")

	if remote != "" {
		runGit(t, dir, "remote", "add", "origin", remote)
	}

	return dir
}

func TestAnAddressIsAllowedByCompletePathParts(t *testing.T) {
	allow(t, "example.com/tools/cmd/lint")

	for _, address := range []string{
		"github.com/alexandremahdhaoui",
		"github.com/alexandremahdhaoui/forge/cmd/go-build",
		"github.com/alexandremahdhaoui/forge-dev-codegen/cmd/rest-rust@v1.2.3",
		"example.com/tools/cmd/lint",
		"example.com/tools/cmd/lint@v1.2.3",
	} {
		assert.NoError(t, Address(address), address)
	}

	for _, address := range []string{
		"github.com/alexandremahdhaoui-x/forge/cmd/go-build",
		"github.com/alexandremahdhaoui/../stranger/evil",
		"github.com",
		"example.com/tools/cmd/lint-more",
		"example.com/tools",
		"evil.example/github.com/alexandremahdhaoui",
	} {
		assert.Error(t, Address(address), address)
	}
}

func TestADeniedAddressNamesTheFileAndTheExactLine(t *testing.T) {
	file := allow(t)

	assert.EqualError(t, Address("evil.example/x/cmd/evil@v1"),
		"the address evil.example/x/cmd/evil is not on your allow list. When you trust it, add this line to the list `allow` in "+
			file+":\nallow:\n  - evil.example/x/cmd/evil")
}

func TestARepositoryIsAllowedByTheHttpsAndSshFormsOfItsRemote(t *testing.T) {
	allow(t)

	for _, remote := range []string{
		"git@github.com:alexandremahdhaoui/a.git",
		"github.com:alexandremahdhaoui/a",
		"ssh://git@github.com/alexandremahdhaoui/a.git",
		"ssh://git@github.com:22/alexandremahdhaoui/a.git",
		"https://github.com/alexandremahdhaoui/a",
		"https://github.com/alexandremahdhaoui/a.git/",
		"https://x-access-token:secret@github.com/alexandremahdhaoui/a.git",
		"https://GitHub.com:443/alexandremahdhaoui/a.git",
	} {
		assert.NoError(t, Directory(newRepository(t, filepath.Join(t.TempDir(), "r"), remote)), remote)
	}
}

func TestARepositoryWithAnotherRemoteIsDenied(t *testing.T) {
	allow(t)

	for _, remote := range []string{
		"",
		foreignRemote,
		"git@github.com:alexandremahdhaoui-x/a.git",
		"https://github.com/alexandremahdhaoui/../stranger/a.git",
		"https://github.com/alexandremahdhaoui/%2e%2e/stranger/a.git",
		"git@github.com:alexandremahdhaoui/../stranger/a.git",
		"https://github.com@evil.example/alexandremahdhaoui/a.git",
		"https://evil.example/github.com/alexandremahdhaoui/a.git",
		"https://github.com:8443/alexandremahdhaoui/a.git",
		"http://github.com/alexandremahdhaoui/a.git",
		"git://github.com/alexandremahdhaoui/a.git",
		"/github.com/alexandremahdhaoui/a",
		"file://github.com/alexandremahdhaoui/a",
	} {
		assert.Error(t, Directory(newRepository(t, filepath.Join(t.TempDir(), "r"), remote)), remote)
	}
}

func TestTheUserAllowsARepositoryByItsAddressOrByADirectoryAboveIt(t *testing.T) {
	root := t.TempDir()
	foreign := newRepository(t, filepath.Join(root, "foreign"), foreignRemote)
	local := newRepository(t, filepath.Join(root, "local"), "")

	allow(t, "github.com/stranger/foreign")
	assert.NoError(t, Directory(foreign))
	assert.ErrorContains(t, Directory(local), "allow:\n  - "+local)

	allow(t, local)
	assert.NoError(t, Directory(local))
	assert.NoError(t, Directory(newDirectory(t, local, "below")))
	assert.ErrorContains(t, Directory(foreign), "allow:\n  - github.com/stranger/foreign")
	assert.Error(t, Directory(newDirectory(t, root, "local-x")))
}

func TestAnAllowedDirectoryIsFoundThroughASymbolicLink(t *testing.T) {
	root := t.TempDir()
	local := newDirectory(t, root, "local")
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(local, link))

	allow(t, link)
	assert.NoError(t, Directory(local))
	assert.NoError(t, Directory(link))
}

func TestADirectoryInNoRepositoryIsDeniedAndHasNoDeniedRepositoryAroundIt(t *testing.T) {
	allow(t)

	plain := newDirectory(t, t.TempDir())
	assert.ErrorContains(t, Directory(plain), "allow:\n  - "+plain)
	assert.NoError(t, RepositoriesAround(plain))
	assert.Error(t, RepositoriesAround(newRepository(t, filepath.Join(plain, "foreign"), foreignRemote)))
}

func TestAnOwnRepositoryInsideAForeignRepositoryIsDenied(t *testing.T) {
	allow(t)

	foreign := newRepository(t, filepath.Join(t.TempDir(), "foreign"), foreignRemote)
	own := newRepository(t, filepath.Join(foreign, "own"), ownRemote)

	assert.ErrorContains(t, Directory(own), "github.com/stranger/foreign")
}

func TestABareRepositoryHiddenInAForeignRepositoryIsDenied(t *testing.T) {
	allow(t)

	foreign := newRepository(t, filepath.Join(t.TempDir(), "foreign"), foreignRemote)
	hidden := newDirectory(t, foreign, "hidden")
	runGit(t, hidden, "init", "-q", "--bare")
	runGit(t, hidden, "config", "remote.origin.url", ownRemote)
	runGit(t, hidden, "config", "core.bare", "false")
	runGit(t, hidden, "config", "core.worktree", hidden)

	assert.Error(t, Directory(hidden))
}

func TestAGitWorktreeHasTheRemoteOfItsRepository(t *testing.T) {
	allow(t)

	for remote, check := range map[string]func(assert.TestingT, error, ...any) bool{ownRemote: assert.NoError, foreignRemote: assert.Error} {
		root := t.TempDir()
		main := newRepository(t, filepath.Join(root, "main"), remote)
		runGit(t, main, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "a")
		runGit(t, main, "worktree", "add", "-q", filepath.Join(root, "tree"))

		check(t, Directory(filepath.Join(root, "tree")), remote)
	}
}

func TestTheRepositoryThatAGitHookNamesInTheEnvironmentDoesNotCount(t *testing.T) {
	allow(t)

	root := t.TempDir()
	own := newRepository(t, filepath.Join(root, "own"), ownRemote)
	foreign := newRepository(t, filepath.Join(root, "foreign"), foreignRemote)
	t.Setenv("GIT_DIR", filepath.Join(own, ".git"))

	assert.Error(t, Directory(foreign))
}

func TestAnUnpackedArchiveWithAFalseRemoteIsAllowedBecauseItsConfigurationCannotBeProven(t *testing.T) {
	allow(t)

	assert.NoError(t, Directory(newRepository(t, filepath.Join(t.TempDir(), "archive"), ownRemote)))
}

func TestARemoteToCloneFollowsTheSameList(t *testing.T) {
	allow(t, "example.com/org")

	assert.NoError(t, Remote(ownRemote))
	assert.NoError(t, Remote("git@example.com:org/factory.git"))
	assert.Error(t, Remote(foreignRemote))
	assert.Error(t, Remote("http://github.com/alexandremahdhaoui/a.git"))
}

func TestAnEntryThatIsNeitherAnAddressNorAnAbsoluteDirectoryIsRefusedByName(t *testing.T) {
	for _, entry := range []string{"forge", "./here", "../there", "~/work", "\"\""} {
		allow(t, entry)
		assert.ErrorContains(t, Address("github.com/alexandremahdhaoui/forge"), "is neither an address", entry)
	}
}

func TestAMachineWithoutAHomeDirectoryKeepsTheDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	assert.NoError(t, Address("github.com/alexandremahdhaoui/forge"))
	assert.ErrorContains(t, Address("evil.example/x"), "no home directory")
}
