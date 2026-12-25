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

	"github.com/alexandremahdhaoui/forge/internal/workdir"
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

func denialOf(dir string) error {
	_, err := Directory(dir)

	return err
}

func denialAround(dir string) error {
	resolved, err := workdir.Resolve(dir)
	if err != nil {
		return err
	}

	return RepositoriesAround(resolved)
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
		assert.NoError(t, denialOf(newRepository(t, filepath.Join(t.TempDir(), "r"), remote)), remote)
	}
}

func allowWithTheLineOf(t *testing.T, denial error) {
	t.Helper()

	_, line, found := strings.Cut(denial.Error(), "/config.yaml:\n")
	require.True(t, found, denial.Error())

	file := allow(t)
	require.NoError(t, os.WriteFile(file, []byte(line+"\n"), 0o644))
}

func TestARepositoryWithAnotherRemoteIsDeniedUntilTheUserAddsTheLineOfTheMessage(t *testing.T) {
	for _, remote := range []string{
		"",
		foreignRemote,
		"git@github.com:alexandremahdhaoui-x/a.git",
		"git@github.com:AlexandreMahdhaoui/a.git",
		"https://github.com/alexandremahdhaoui/../stranger/a.git",
		"https://github.com/alexandremahdhaoui/%2e%2e/stranger/a.git",
		"git@github.com:alexandremahdhaoui/../stranger/a.git",
		"https://github.com@evil.example/alexandremahdhaoui/a.git",
		"https://evil.example/github.com/alexandremahdhaoui/a.git",
		"https://github.com:8443/alexandremahdhaoui/a.git",
		"https://GitLab.com/stranger/a.git",
		"http://github.com/alexandremahdhaoui/a.git",
		"git://github.com/alexandremahdhaoui/a.git",
		"/github.com/alexandremahdhaoui/a",
		"file://github.com/alexandremahdhaoui/a",
		"github-work:alexandremahdhaoui/a",
		"git@github-work:alexandremahdhaoui/a.git",
		"https://localhost:3000/alexandremahdhaoui/a.git",
		"https://[::1]:3000/alexandremahdhaoui/a.git",
		"https://git.example.com:3000/stranger/a.git",
		"https://github.com/stranger/a b: #c.git",
		"git@github.com:alexandremahdhaoui/a\nallow: [/]",
		"git@github.com:",
	} {
		repository := newRepository(t, filepath.Join(t.TempDir(), "r"), remote)

		allow(t)
		denial := denialOf(repository)
		if !assert.Error(t, denial, "%q", remote) {
			continue
		}

		allowWithTheLineOf(t, denial)
		assert.NoError(t, denialOf(repository), "%q", remote)
		assert.Error(t, denialOf(newRepository(t, filepath.Join(t.TempDir(), "other"), "https://other.example/x")), "%q", remote)
	}
}

func TestTheNameOfADirectoryNeverDecides(t *testing.T) {
	for _, name := range []string{"not a git repository", "a: b #c", "- x", "'quoted\"", "line\nbreak", "*", "delete\x7f", "next\u0085line", "\ufeffmark", "e\u0301\u200b"} {
		foreign := newRepository(t, filepath.Join(t.TempDir(), name), foreignRemote)
		own := newRepository(t, filepath.Join(foreign, "own"), ownRemote)
		require.NoError(t, os.WriteFile(filepath.Join(foreign, ".git", "config"), []byte("broken"), 0o644))

		allow(t)
		assert.Error(t, denialAround(foreign), "%q", name)
		assert.Error(t, denialOf(own), "%q", name)

		plain := newDirectory(t, t.TempDir(), name)
		allowWithTheLineOf(t, denialOf(plain))
		assert.NoError(t, denialOf(plain), "%q", name)
	}
}

func TestADirectoryThatNoLineCanNameIsDeniedWithoutALine(t *testing.T) {
	above := newDirectory(t, t.TempDir(), "above")
	unnameable := newDirectory(t, above, "invalid\xff")

	allow(t)
	denial := denialOf(unnameable)
	assert.ErrorContains(t, denial, "its name is no valid UTF-8. Rename the directory")
	assert.NotContains(t, denial.Error(), "add this line")

	allow(t, above)
	assert.NoError(t, denialOf(unnameable))
}

func TestEveryGitErrorMeansDenied(t *testing.T) {
	allow(t)

	empty := newDirectory(t, t.TempDir(), "empty")
	newDirectory(t, empty, ".git")
	assert.ErrorContains(t, denialAround(empty), "git cannot read its remote origin")

	own := newRepository(t, filepath.Join(t.TempDir(), "own"), ownRemote)
	require.NoError(t, denialOf(own))

	t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "true")
	assert.Error(t, denialAround(own))

	t.Setenv("PATH", t.TempDir())
	assert.Error(t, denialAround(own))
}

func TestTheOwnerOfARepositoryIsCompared(t *testing.T) {
	assert.Equal(t, os.Geteuid() != 0, belongsToAnotherUser("/"))
	assert.False(t, belongsToAnotherUser(newRepository(t, filepath.Join(t.TempDir(), "own"), ownRemote)))
}

func TestEveryUrlOfTheRemoteOriginMustBeAllowed(t *testing.T) {
	allow(t)

	for _, urls := range [][2]string{{ownRemote, foreignRemote}, {foreignRemote, ownRemote}} {
		repository := newRepository(t, filepath.Join(t.TempDir(), "r"), urls[0])
		runGit(t, repository, "config", "--add", "remote.origin.url", urls[1])

		assert.ErrorContains(t, denialOf(repository), "github.com/stranger/foreign")
	}
}

func TestASubmoduleOfADeniedRepositoryIsDenied(t *testing.T) {
	allow(t)

	root := t.TempDir()
	library := newRepository(t, filepath.Join(root, "library"), "")
	runGit(t, library, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "a")

	for remote, check := range map[string]func(assert.TestingT, error, ...any) bool{ownRemote: assert.NoError, foreignRemote: assert.Error} {
		outer := newRepository(t, filepath.Join(t.TempDir(), "not a git repository"), remote)
		runGit(t, outer, "-c", "protocol.file.allow=always", "submodule", "add", "-q", library, "own")
		runGit(t, filepath.Join(outer, "own"), "config", "remote.origin.url", ownRemote)

		check(t, denialOf(filepath.Join(outer, "own")), remote)
	}
}

func TestAnEntryMayCarryAnUpperCaseHostAndATrailingSlash(t *testing.T) {
	allow(t, "GitHub.com/stranger/")

	assert.NoError(t, Address("github.com/stranger/tool/cmd/tool"))
	assert.NoError(t, Address("GitHub.com/stranger/tool/cmd/tool"))
	assert.Error(t, Address("github.com/Stranger/tool"))
}

func TestTheUserAllowsARepositoryByItsAddressOrByADirectoryAboveIt(t *testing.T) {
	root := t.TempDir()
	foreign := newRepository(t, filepath.Join(root, "foreign"), foreignRemote)
	local := newRepository(t, filepath.Join(root, "local"), "")

	allow(t, "github.com/stranger/foreign")
	assert.NoError(t, denialOf(foreign))
	assert.ErrorContains(t, denialOf(local), "allow:\n  - "+local)

	allow(t, local)
	assert.NoError(t, denialOf(local))
	assert.NoError(t, denialOf(newDirectory(t, local, "below")))
	assert.ErrorContains(t, denialOf(foreign), "allow:\n  - github.com/stranger/foreign")
	assert.Error(t, denialOf(newDirectory(t, root, "local-x")))
}

func TestAnAllowedDirectoryIsFoundThroughASymbolicLink(t *testing.T) {
	root := t.TempDir()
	local := newDirectory(t, root, "local")
	link := filepath.Join(root, "link")
	require.NoError(t, os.Symlink(local, link))

	allow(t, link)
	assert.NoError(t, denialOf(local))
	assert.NoError(t, denialOf(link))
}

func TestADirectoryInNoRepositoryIsDeniedAndHasNoDeniedRepositoryAroundIt(t *testing.T) {
	allow(t)

	plain := newDirectory(t, t.TempDir())
	assert.ErrorContains(t, denialOf(plain), "allow:\n  - "+plain)
	assert.NoError(t, denialAround(plain))
	assert.Error(t, denialAround(newRepository(t, filepath.Join(plain, "foreign"), foreignRemote)))
}

func TestAnOwnRepositoryInsideAForeignRepositoryIsDenied(t *testing.T) {
	allow(t)

	foreign := newRepository(t, filepath.Join(t.TempDir(), "foreign"), foreignRemote)
	own := newRepository(t, filepath.Join(foreign, "own"), ownRemote)

	assert.ErrorContains(t, denialOf(own), "github.com/stranger/foreign")
}

func TestABareRepositoryHiddenInAForeignRepositoryIsDenied(t *testing.T) {
	allow(t)

	foreign := newRepository(t, filepath.Join(t.TempDir(), "foreign"), foreignRemote)
	hidden := newDirectory(t, foreign, "hidden")
	runGit(t, hidden, "init", "-q", "--bare")
	runGit(t, hidden, "config", "remote.origin.url", ownRemote)
	runGit(t, hidden, "config", "core.bare", "false")
	runGit(t, hidden, "config", "core.worktree", hidden)

	assert.Error(t, denialOf(hidden))
}

func TestABareRepositoryInAPlainDirectoryIsDenied(t *testing.T) {
	allow(t)

	bare := newDirectory(t, t.TempDir(), "bare")
	runGit(t, bare, "init", "-q", "--bare")
	runGit(t, bare, "config", "remote.origin.url", ownRemote)

	assert.ErrorContains(t, denialAround(bare), "is a bare git repository")
	assert.ErrorContains(t, denialOf(bare), "is a bare git repository")
}

func TestAGitWorktreeHasTheRemoteOfItsRepository(t *testing.T) {
	allow(t)

	for remote, check := range map[string]func(assert.TestingT, error, ...any) bool{ownRemote: assert.NoError, foreignRemote: assert.Error} {
		root := t.TempDir()
		main := newRepository(t, filepath.Join(root, "main"), remote)
		runGit(t, main, "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-q", "--allow-empty", "-m", "a")
		runGit(t, main, "worktree", "add", "-q", filepath.Join(root, "tree"))

		check(t, denialOf(filepath.Join(root, "tree")), remote)
	}
}

func TestTheRepositoryThatAGitHookNamesInTheEnvironmentDoesNotCount(t *testing.T) {
	allow(t)

	root := t.TempDir()
	own := newRepository(t, filepath.Join(root, "own"), ownRemote)
	foreign := newRepository(t, filepath.Join(root, "foreign"), foreignRemote)
	t.Setenv("GIT_DIR", filepath.Join(own, ".git"))

	assert.Error(t, denialOf(foreign))
}

func TestAnUnpackedArchiveWithAFalseRemoteIsAllowedBecauseItsConfigurationCannotBeProven(t *testing.T) {
	allow(t)

	assert.NoError(t, denialOf(newRepository(t, filepath.Join(t.TempDir(), "archive"), ownRemote)))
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

func TestABrokenRemoteHasNoAddressThatForgeCouldPrint(t *testing.T) {
	assert.Equal(t, "github.com/team/tools", AddressOf(newRepository(t, t.TempDir(), "https://user:SECRET@github.com/team/tools.git")))

	for _, broken := range []string{
		"user:SECRET@github.com:team/tools.git",
		"https:/user:SECRET@github.com/team/tools.git",
		"https://github.com/user:SECRET@github.com/team/tools.git",
		"https://github.com/team/%1B%5B31mtools.git",
	} {
		assert.Empty(t, AddressOf(newRepository(t, t.TempDir(), broken)), broken)
	}
}

func TestAMachineWithoutAHomeDirectoryKeepsTheDefault(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	assert.NoError(t, Address("github.com/alexandremahdhaoui/forge"))
	assert.ErrorContains(t, Address("evil.example/x"), "no home directory")
}

func TestARefusedAddressIsPrintedWithoutItsPassword(t *testing.T) {
	allow(t)

	for address, shown := range map[string]string{
		"https://user:SECRET@evil.com/a/b.git":          "https://evil.com/a/b.git",
		"https://SECRET@evil.com/a/b.git":               "https://evil.com/a/b.git",
		"https://evil.com/a/b.git?token=SECRET":         "https://evil.com/a/b.git",
		"https://user:SEC/SECRET@evil.com/a/b.git":      "https://evil.com/a/b.git",
		"https://user:SEC/SECRET":                       "https://",
		"https://evil.com/user:SECRET@evil.com/a/b.git": "https://evil.com/a/b.git",
		"https:/user:SECRET@evil.com/a/b.git":           "evil.com/a/b.git",
		"user:SECRET@evil.com:a/b.git":                  "evil.com:a/b.git",
		"user:SECRET@evil.com/a/b":                      "evil.com/a/b",
		"git@evil.com:a/b.git":                          "git@evil.com:a/b.git",
		"evil.com/a/b/cmd/tool@v1.0.0":                  "evil.com/a/b/cmd/tool@v1.0.0",
		"forge://evil.com/a/b/cmd/tool@v1.0.0":          "forge://evil.com/a/b/cmd/tool@v1.0.0",
		"https://evil.com:8443/a/b.git":                 "https://evil.com:8443/a/b.git",
		"/home/user/a@b":                                "/home/user/a@b",
		"SECRET@evil.com/a/b":                           "evil.com/a/b",
		"SECRET@evil.com":                               "evil.com",
		"SECRET@localhost:8080/a":                       "localhost:8080/a",
		"SECRET@evil.com:a/b.git":                       "evil.com:a/b.git",
		"forge://SECRET@evil.com/a/b":                   "forge://evil.com/a/b",
		"forge://SECRET@evil.com/a/b@v1.0.0":            "forge://evil.com/a/b@v1.0.0",
		"forge://user%3ASECRET@evil.com/a/b":            "forge://evil.com/a/b",
		"forge://evil.com/a/b?token=SECRET":             "forge://evil.com/a/b",
		"evil.com/a/b?token=SECRET":                     "evil.com/a/b",
		"evil.com/a/b?token=x@SECRET":                   "evil.com/a/b",
		"evil.com/a/b@v1.0.0?token=SECRET":              "evil.com/a/b@v1.0.0",
		"https://evil.com/a/b.git#SECRET":               "https://evil.com/a/b.git",
		"https://evil.com/a/b.git#x?token=SECRET":       "https://evil.com/a/b.git",
		"https://user:SE?CRET#SECRET@evil.com/a/b":      "https://evil.com/a/b",
		"https://git:SECRET@evil.com/a/b":               "https://evil.com/a/b",
		"https://SECRET%40evil.com/a/b":                 "https://",
		"/https://user:SECRET@evil.com/a/b":             "evil.com/a/b",
		"//SECRET@evil.com/a/b":                         "evil.com/a/b",
		"git@evil.com:a/b.git@v1.0.0":                   "git@evil.com:a/b.git@v1.0.0",
		"ssh://git@evil.com/a/b.git":                    "ssh://git@evil.com/a/b.git",
		"evil.com:8443/a/b/cmd/tool@v1.0.0":             "evil.com:8443/a/b/cmd/tool@v1.0.0",
		"forge://evil.com:8443/a/b/cmd/tool@v1.0.0":     "forge://evil.com:8443/a/b/cmd/tool@v1.0.0",
		"forge://go-build@v1.0.0":                       "forge://go-build@v1.0.0",
		"forge://go-build@main":                         "forge://go-build@main",
	} {
		assert.Equal(t, shown, WithoutLogin(address), address)

		for _, err := range []error{Address(address), Remote(address)} {
			require.Error(t, err, address)
			assert.NotContains(t, err.Error(), "SECRET", address)
		}
	}

	allow(t, "https://user:SECRET@evil.com/a/b")
	assert.NotContains(t, Address("evil.com/a/b").Error(), "SECRET")
}

func TestTheAnswerOfAProgramShowsNoPartOfTheLogin(t *testing.T) {
	const address = "https://us%40er:SEC%2FRET@evil.com/charts?token=TO%2BKEN&plain#FRAGMENT"

	for answer, shown := range map[string]string{
		"cannot reach " + address:                                   "cannot reach https://evil.com/charts",
		"cannot reach https://evil.com/charts/index.yaml?token=T0K": "cannot reach https://evil.com/charts/index.yaml",
		`Get "https://other.com/a?key=T0K": refused`:                `Get "https://other.com/a": refused`,
		"the password SEC/RET of us@er is wrong":                    "the password *** of *** is wrong",
		"the token TO+KEN and TO%2BKEN and FRAGMENT":                "the token *** and *** and ***",
		"no login here": "no login here",
	} {
		assert.Equal(t, shown, TextWithoutLogin(answer, address))
	}
}
