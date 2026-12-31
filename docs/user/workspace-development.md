# Workspace Development

**Run forge across multiple repos from a single Go workspace.**

> "I have forge, shaper, and testenv-vm in one Go workspace. Now I can build and test any repo
> without leaving the workspace root or switching directories."

## What problem does this solve?

When developing multiple Go modules that depend on each other, you typically use a
[Go workspace](https://go.dev/doc/tutorial/workspaces) (`go.work`). But forge resolves all
paths relative to its working directory -- so running forge from the workspace root breaks
config loading, build paths, and engine execution.

The `--cwd` flag solves this. Forge changes to the named directory before any work, so all
relative paths in `forge.yaml` resolve correctly.

## How do I set up a Go workspace with forge?

```
my-workspace/
  go.work          # references ./forge, ./my-app, ./my-lib
  forge/
    cmd/forge/
    forge.yaml
  my-app/
    forge.yaml
  my-lib/
    forge.yaml
```

Your `go.work` references each module:

```
use (
    ./forge
    ./my-app
    ./my-lib
)
```

## How do I run forge from the workspace root?

Point `--cwd` at the directory of the target repo:

```bash
# Build my-app from workspace root
go run ./forge/cmd/forge --cwd ./my-app build

# Run my-lib's unit tests from workspace root
go run ./forge/cmd/forge --cwd ./my-lib test run unit

# List forge's own targets
go run ./forge/cmd/forge --cwd ./forge list
```

`--cwd=./my-app` does the same. Forge always reads the file `forge.yaml` of the directory. No
flag names another file.

## How do I run forge from a sibling repo?

When your working directory is already inside a repo, forge finds `forge.yaml` in the
current directory and needs no flag:

```bash
cd my-app
go run ../forge/cmd/forge list        # uses my-app/forge.yaml
go run ../forge/cmd/forge build       # builds my-app
go run ../forge/cmd/forge test-all    # tests my-app
```

## What about .envrc files?

Each repo typically has its own `.envrc` (gitignored, copied from `.envrc.example`) that sets
environment variables like `CONTAINER_BUILD_ENGINE`. Workspace mode needs no variable: when
`go.work` lists the forge module, builtin engines run from that checkout. Since forge
changes to the target repo's directory first, it sources that repo's `.envrc` automatically.

Forge sources `.envrc` only when a command builds, tests or runs something. `forge config validate`
and the tool `lint` never source `.envrc`. Set a variable that an engine needs in your shell.

Make sure each repo has its `.envrc` populated:

```bash
cp my-app/.envrc.example my-app/.envrc
# Edit my-app/.envrc with your local values
```

## What's next?

- [Getting Started](./getting-started.md) - First 5 minutes with forge
- [CLI Reference](./forge-cli.md) - All commands and flags
- [forge.yaml Schema](./forge-yaml-schema.md) - Configuration reference
