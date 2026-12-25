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

The allow list protects only the programs that forge starts. When you start an engine yourself inside the repository of a stranger, such as `go-build --mcp`, no allow list protects you, exactly like with a plain `go build`.

## Engines

Forge compares the address of an engine after it applied aliases, the registry and `go.work`. The short name `forge://go-build` means `github.com/alexandremahdhaoui/forge/cmd/go-build`. An engine that stands in a directory follows the rule for repositories. A signature on the registry of engines never allows an address that your list does not allow.

Go compiles local modules into an engine that runs from its checkout. Forge therefore checks every directory that `go.work` uses and every directory that a `replace` line in `go.work` or in the `go.mod` of a member names. One denied directory stops the engine.

## Repositories

Forge allows a repository when one of these conditions holds:

- Every url of the git remote `origin` has an allowed address in the form of https or ssh.
- The repository lies in a directory of the list.

Every repository around the current directory must be allowed too. A submodule and a nested repository of a denied repository are therefore denied, also when their own remote is allowed.

Forge denies a repository when git reports an error that forge does not know.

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
| A cancelled tool call | Forge stops the process group of each engine of the call. A program that leaves its process group, for example with `setsid`, keeps running. A stopped `create` deletes what it created before forge answers. A `delete` runs to its end. |
| A stop of `forge --mcp` | Forge ends the running build or test step. A stop during a `create` ends the running engine at once and deletes what the `create` built. |
| Ctrl-C during `forge test run` | The first Ctrl-C ends the running engine and forge deletes the unfinished test environment. A second Ctrl-C also ends this cleanup, and so does one Ctrl-C during a `delete`, so a part of a cluster can stay on the machine. Remove it with `forge test delete-env STAGE ID`. `forge test list-env STAGE` shows the ID. |
| An engine that hangs | Forge has no time limit for a call of an engine. Stop forge with Ctrl-C. |
| An unpacked archive with its own `.git/config` | Forge trusts the remote in this file and cannot prove it. Never run forge in an archive of a stranger. |
| A symbolic link in the path of the current directory | Forge replaces the link with its target at the start. Forge checks the target, and every program that forge starts sees the target in `PWD`. |
| A directory whose name is no valid UTF-8 | Forge shows no line, because no line in a YAML file can hold this name. Rename the directory, or allow the directory above it. |
| A directory `vendor` that you replaced with a symbolic link | Go compiles the code behind the link. Forge does not check this directory, because only you can create the link in your repository. Point the link only to code that you trust. |
| The flag `-modfile` in the variable `GOFLAGS` of your shell | Go reads the named file in place of `go.mod`. Forge checks only the `replace` lines of `go.mod`. Name only a file that you trust. |
