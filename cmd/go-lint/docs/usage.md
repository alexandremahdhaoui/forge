# go-lint

**Report the mistakes that golangci-lint finds, and change no file.**

> "I wanted linting as part of my test pipeline with the same TestReport format as my unit tests."

## What problem does go-lint solve?

Running golangci-lint separately from your test pipeline means inconsistent reporting. go-lint returns a structured TestReport and integrates cleanly with `forge test-all`.

go-lint only reports, and `forge build` formats. A stage that repaired a file and then passed would hide the mistake in your commit.

## How do I use go-lint?

```yaml
test:
  - name: lint
    runner: forge://go-lint
```

Run with:

```bash
forge test run lint
```

## What configuration options are available?

| Option | Description |
|--------|-------------|
| `stage` | Test stage name (typically "lint") |
| `rootDir` | Root directory for linting (defaults to project root) |
| `spec.config` | Path to a settings file of golangci-lint with another name or in another directory |
| `spec.args` | More arguments for `golangci-lint run`. go-lint refuses every argument that lets the linter write a file: `--`, `--fix`, `--output.<format>.path`, `--cpu-profile-path`, `--mem-profile-path` and `--trace-path` |

| Environment Variable | Description | Default |
|---------------------|-------------|---------|
| `GOLANGCI_LINT_VERSION` | Version of golangci-lint to use | `v2.13.1` |

## Which version of golangci-lint runs?

go-lint runs golangci-lint v2.13.1. Two machines with the same go-lint therefore find the same problems.

| Your machine | What go-lint does |
|---|---|
| `PATH` has golangci-lint v2.13.1 | It runs this program. |
| `PATH` has no golangci-lint | It downloads v2.13.1 with `go run`. |
| `PATH` has another version | It refuses the program and names both versions. |

The former default was v2.6.0, and go-lint ran every version that it found in `PATH`. Pick one of two ways after the update:

- Take the new version with `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.13.1`. The new version can find problems that the former one did not know.
- Keep your version with `GOLANGCI_LINT_VERSION=v2.6.0` in the environment of forge, for example in `.envrc`.

## How do I configure linters?

Place a `.golangci.yml` in your project root:

```yaml
version: "2"

linters:
  enable:
    - gocritic
  disable:
    - staticcheck

formatters:
  enable:
    - goimports

issues:
  max-issues-per-linter: 0
  max-same-issues: 0
```

golangci-lint ignores a settings file with another name, unless `spec.config` names it. A settings file of golangci-lint version 1 is refused, and `golangci-lint migrate` converts it.

## How do I repair a mistake?

| Mistake | Repair |
|---|---|
| A wrong format, for example `goimports` | Run the command that the report names, for example `forge build format-code`. The build step runs the formatters of your settings file. |
| Every other mistake | Change the code yourself. go-lint never applies a fix of a linter, because such a fix changes the code and needs your review. |

## What output does it produce?

```json
{
  "stage": "lint",
  "status": "passed",
  "duration": 12.1,
  "testStats": {
    "total": 1,
    "passed": 1,
    "failed": 0,
    "skipped": 0
  }
}
```

A failed report names the file, the line and the linter of each mistake.

## What's next?

- [schema.md](schema.md) - Configuration reference
- [MCP.md](../MCP.md) - MCP tool documentation
