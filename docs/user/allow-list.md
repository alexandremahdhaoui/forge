# Allow list

**Forge starts only engines and repositories that stand on your allow list.**

The allow list is the list `allow` in `~/.config/forge/config.yaml`. Forge never reads an allow list from a repository.

```yaml
allow:
  - github.com/example/tools
  - example.com/engines/cmd/lint
  - /home/me/projects/new-project
```

An entry is an address or an absolute directory. An entry covers everything below it. `github.com/example/tools` covers `github.com/example/tools/cmd/lint` and does not cover `github.com/example/tools-x`.

Forge always allows `github.com/alexandremahdhaoui` and everything below it. No entry is needed for this address.

## Engines

Forge compares the address of an engine after it applied aliases, the registry and `go.work`. The short name `forge://go-build` means `github.com/alexandremahdhaoui/forge/cmd/go-build`. An engine that stands in a directory follows the rule for repositories.

Go compiles local modules into an engine that runs from its checkout. Forge therefore checks every directory that `go.work` uses and every directory that a `replace` line in `go.work` or in the `go.mod` of a member names. One denied directory stops the engine.

## Repositories

Forge allows a repository when one of these conditions holds:

- Every url of the git remote `origin` has an allowed address in the form of https or ssh.
- The repository lies in a directory of the list.

Every repository around the current directory must be allowed too. A submodule and a nested repository of a denied repository are therefore denied, also when their own remote is allowed.

Forge denies a repository when git reports an error that forge does not know. A build entry with the key `context` follows the same rule for the directory or the repository of its context.

In a denied repository forge builds, tests and runs nothing. Forge does not run its `.envrc` and does not use its `.forge/bin`. The commands `version`, `help`, `list`, `docs`, `test list` and `test get` still work. `forge config validate` checks the structure of `forge.yaml` and starts no engine.

## Tests

A test that starts forge in a temporary directory writes its own allow list with the Go package `github.com/alexandremahdhaoui/forge/pkg/allowlisttest`.

```go
func TestForgeBuildsTheProject(t *testing.T) {
	project := t.TempDir()
	allowlisttest.Allow(t, project)
}
```

`Allow` serves one test. `RunWithAllowedFixtures` serves a whole package from its `TestMain`. A test in another language writes `forge/config.yaml` into a temporary directory and starts forge with `XDG_CONFIG_HOME` set to this directory. No variable and no flag switches the allow list off.

## Special cases

| Case | What forge does |
|---|---|
| A new project without a remote | Forge denies the project. The message shows the line with the directory. |
| A git worktree | Forge reads the remote of the repository that owns the worktree. |
| A container without a home directory | Forge uses only the default address. Set `XDG_CONFIG_HOME` to give a list. |
| A remote with a short name of your ssh configuration, such as `github-work:NAME/REPOSITORY` | Forge cannot know the server behind the short name. The message shows the line with the directory. |
| A checkout that belongs to another user of the machine | Git reads no remote there, so forge denies the repository. Make your user the owner, trust the repository with `git config --global --add safe.directory DIRECTORY`, or add the directory to the list. |
| The root of a workspace without git | `forge factory` and `forge ci` use a program in `.forge/bin` only when it is a link into the store of `forge factory sync`. Otherwise forge looks for the program outside the workspace. |
| Several tool calls to one `forge --mcp` | Forge answers them one after another, because a call may change the directory and the variables of the server. |
| An unpacked archive with its own `.git/config` | Forge trusts the remote in this file and cannot prove it. Never run forge in an archive of a stranger. |
