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
| `GOLANGCI_LINT_VERSION` | Version of golangci-lint to use | The version in the next section |

## Which files does go-lint read?

go-lint reads all Go files that your project compiles, with the test files of every stage. A test file often starts with a build tag such as `//go:build unit`, and golangci-lint skips this file without the tag. go-lint therefore takes the tags from the stages in `forge.yaml` that run `forge://go-test`:

```yaml
test:
  - name: lint
    runner: forge://go-lint

  - name: unit
    runner: forge://go-test

  - name: slow
    runner: forge://go-test
    spec:
      tags:
        - e2e
        - postgres
```

| Run of golangci-lint | Build tags |
|---|---|
| 1 | none, as in `go build` |
| 2 | `unit`, the name of the stage |
| 3 | `e2e` and `postgres`, the tags of the stage `slow` |

Each run compiles the files like its stage, so two files with the same function and different tags never meet. A mistake that several runs find appears once in the report. Tags in `run.build-tags` of your settings file count in every run.

A stage with another runner gets no run of its own, for example a stage with an alias or a stage that calls `go test -tags` through `forge://generic-test-runner`. go-lint reads the test files of such a stage only when `run.build-tags` in your settings file names their tag.

go-lint refuses a directory without `forge.yaml`, because nobody names the tags there.

## Which version of golangci-lint runs?

go-lint runs golangci-lint v2.16.0. Two machines with the same go-lint therefore find the same problems.

| Your machine | What go-lint does |
|---|---|
| `PATH` has golangci-lint with this version | It runs this program. |
| `PATH` has this version, and an older Go than the Go of your repository built it | It downloads this version with `go run`, because golangci-lint refuses code of a newer Go. |
| `PATH` has no golangci-lint | It downloads this version with `go run`. |
| `PATH` has another version | It refuses the program and names both versions. |

An update of forge can bring a new version of golangci-lint. Pick one of two ways when go-lint refuses your program:

- Take the new version with the command `go install` in the message of go-lint. The new version can find problems that the former one did not know.
- Keep your version with the variable `GOLANGCI_LINT_VERSION` in the environment of forge, for example in `.envrc`. The message of go-lint names the value.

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
