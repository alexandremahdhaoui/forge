# go-lint

**Run golangci-lint with automatic fixes and structured reporting.**

> "I wanted linting as part of my test pipeline with the same TestReport format as my unit tests. go-lint integrates golangci-lint seamlessly and even auto-fixes issues."

## What problem does go-lint solve?

Running golangci-lint separately from your test pipeline means inconsistent reporting and manual fix steps. go-lint runs golangci-lint with `--fix`, returns a structured TestReport, and integrates cleanly with `forge test-all`.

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
linters:
  enable:
    - gofmt
    - govet
    - errcheck
    - staticcheck
  disable:
    - depguard

issues:
  max-issues-per-linter: 0
  max-same-issues: 0
```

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

- Exit code 0 = passed (no issues or all fixed)
- Exit code 1 = failed (unfixable issues found)
- The `--fix` flag is always applied

## What's next?

- [schema.md](schema.md) - Configuration reference
- [MCP.md](../../MCP.md) - MCP tool documentation
