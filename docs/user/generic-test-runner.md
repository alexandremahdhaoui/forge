# generic-test-runner

**Wrap any CLI command as a forge test runner.**

> "I wanted golangci-lint and shellcheck as test stages. Generic-test-runner made it a 5-line config change."

## What problem does generic-test-runner solve?

You have validation tools (linters, security scanners, compliance checks) that exit with code 0 on success and non-zero on failure. You want them as forge test stages without writing custom Go code. Generic-test-runner wraps any command as a test runner using YAML configuration.

## How do I configure generic-test-runner?

Name the engine as the runner of a test stage and write the command into its spec:

```yaml
test:
  - name: lint
    runner: forge://generic-test-runner
    spec:
      command: "golangci-lint"
      args:
        - "run"
        - "./..."
```

Run with: `forge test lint run`

## What configuration options are available?

| Option | Required | Description |
|--------|----------|-------------|
| `command` | Yes | Executable to run (in PATH or full path) |
| `args` | No | Array of command arguments |
| `env` | No | Environment variables as key-value map |
| `envFile` | No | Path to .envrc file with environment variables |
| `context` | No | Context directory for command execution |

**Exit code interpretation:**
- Exit 0 = test passed
- Exit non-zero = test failed
- Exit 0 with a report of `go test`, `gotestsum` or `cargo test` that counts 0 tests = test failed

## When should I use a built-in runner instead?

Use built-in runners when available:
- **Go tests**: `forge://go-test`
- **Go linting**: `forge://go-lint`
- **Build tag verification**: `forge://go-lint-tags`

Use generic-test-runner when no built-in exists for your tool.

## Quick examples

**Security scanner:**
```yaml
test:
  - name: security
    runner: forge://generic-test-runner
    spec:
      command: "gosec"
      args:
        - "-quiet"
        - "./..."
```

**Shell script linter:**
```yaml
test:
  - name: shell-lint
    runner: forge://generic-test-runner
    spec:
      command: "shellcheck"
      args:
        - "scripts/*.sh"
```

**Python tests:**
```yaml
test:
  - name: python-tests
    runner: forge://generic-test-runner
    spec:
      command: "pytest"
      args:
        - "--verbose"
        - "tests/"
      context: "./python-service"
```

## How is this different from generic-builder?

| Aspect | generic-builder | generic-test-runner |
|--------|----------------|---------------------|
| Used in | `build:` section | `test:` section |
| Output | Artifact | TestReport |
| Exit non-zero | Build fails | Test fails (valid report) |

## How do I debug a failing test?

1. Run the command manually to see full output
2. Check exit code: `echo $?`
3. Add verbose flags to args for more detail

## What's next?

- [generic-builder](./generic-builder.md) - Wrap CLI tools as build engines
- [Schema Reference](./forge-yaml-schema.md) - Full forge.yaml options
