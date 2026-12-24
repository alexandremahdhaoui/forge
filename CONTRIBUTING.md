# Contributing to Forge

**Everything you need to go from clone to merged PR.**

## Quick Start

```bash
git clone https://github.com/alexandremahdhaoui/forge.git
cd forge
go run ./cmd/forge build          # Build all 30 engines
go run ./cmd/forge test-all       # Build + run all 7 test stages
```

Requires Go 1.25.0+, Docker (for integration tests), and Kind (for test environments).

## How do I structure commits?

Each commit uses an emoji prefix and a structured body.

**Emoji conventions:**

| Emoji | Meaning |
|---|---|
| `✨` | New feature (feat:) |
| `🐛` | Bug fix (fix:) |
| `📖` | Documentation (docs:) |
| `🌱` | Misc (chore:, test:, and others) |
| `⚠` | Breaking changes -- never use without maintainer approval |

**Commit body format:**

```
✨ Short imperative summary (50 chars or less)

Why: Explain the motivation. What problem exists?

How: Describe the approach. What strategy did you choose?

What:
- pkg/foo/bar.go: description of change
- cmd/baz/main.go: description of change

How changes were verified:
- Unit tests for new logic (go test)
- forge test-all: all stages passed

Signed-off-by: Your Name <your@email.com>
```

Every commit requires `Signed-off-by`. Use `git commit -s` to add it automatically.

## How do I submit a pull request?

1. Create a feature branch from `main`.
2. Make focused, atomic commits following the format above.
3. Run `go run ./cmd/forge test-all` and confirm all stages pass.
4. Open a PR against `main`. Describe what changed and why.
5. PRs that break `test-all` will not be merged.

## How do I run tests?

Forge defines its test stages in `forge.yaml`. `forge test-all` runs them in this order and stops at the first failed stage:

```bash
go run ./cmd/forge test-all                  # Run all stages (build + test)
go run ./cmd/forge test-all --force          # Force rebuild all artifacts, then test

# Individual stages
go run ./cmd/forge test run lint-tags        # Verify build tags on test files
go run ./cmd/forge test run lint-license     # Verify LICENSE and the license headers
go run ./cmd/forge test run lint             # Run golangci-lint (41 linters)
go run ./cmd/forge test run unit             # Run unit tests
go run ./cmd/forge test run unit-nonroot     # Run unit tests as a user who cannot write to /
go run ./cmd/forge test run integration      # Run tests that start real programs and need no cluster
go run ./cmd/forge test run e2e              # Run the cases in test/e2e/testdata
go run ./cmd/forge test run e2e-run          # Run the tests of forge run
go run ./cmd/forge test run generated        # Verify that a build changes no committed file
go run ./cmd/forge test run cluster          # Run tests inside a new Kind cluster
```

The stage `unit-nonroot` exists for machines where the tests run as root. Root can create a directory below `/`, so a test with a wrong absolute path passes for root and fails for every other user. The stage runs the unit tests as a user who cannot write to `/`.

Only the stage `cluster` creates a Kind cluster with a TLS registry and a Helm chart. That stage takes longer and requires Docker. A test that needs the cluster carries the build tag `cluster`. The stage `integration` requires `clang` with BPF support.

**Test environment management:**

```bash
go run ./cmd/forge test create-env cluster       # Create persistent environment
go run ./cmd/forge test list-env cluster         # List environments
go run ./cmd/forge test get-env cluster <id>     # Get environment details
go run ./cmd/forge test delete-env cluster <id>  # Teardown environment
```

## How is the project structured?

```
forge/
├── cmd/                  # 30 CLI tools, each an MCP server
│   ├── forge/            # Main orchestrator
│   ├── forge-dev/        # Engine scaffolding generator
│   ├── forge-e2e/        # End-to-end test runner
│   ├── go-build/         # Go binary builder
│   ├── container-build/  # Container image builder (Kaniko)
│   ├── ...               # See tool catalog below
│   └── */MCP.md          # Per-tool MCP documentation
├── pkg/                  # Public packages (importable)
├── internal/             # Internal packages
├── docs/                 # User, developer, and architecture docs
├── forge.yaml            # Build and test configuration
└── DESIGN.md             # System design document
```

## What does each CLI tool do?

All 30 tools are MCP servers speaking JSON-RPC 2.0 over stdio.

**Orchestration (4):**

| Tool | Purpose |
|---|---|
| `forge` | Main CLI orchestrator. Reads `forge.yaml`, resolves engines, runs builds and tests. |
| `forge-dev` | Engine scaffolding code generator. Creates new engines from OpenAPI specs. |
| `forge-e2e` | End-to-end test runner for Forge itself. |

**Build Engines (4):**

| Tool | Purpose |
|---|---|
| `go-build` | Builds Go binaries with git version injection via ldflags. |
| `container-build` | Builds container images using Kaniko. |
| `generic-builder` | Wraps any shell command as a build step. |
| `parallel-builder` | Runs multiple build engines concurrently. |

**Test Environment (5):**

| Tool | Purpose |
|---|---|
| `testenv` | Testenv chain orchestrator. Runs sub-engines sequentially, propagating env vars. |
| `testenv-kind` | Creates and manages Kind (Kubernetes in Docker) clusters. |
| `testenv-lcr` | Deploys TLS-enabled local container registries into Kind clusters. |
| `testenv-helm-install` | Installs Helm charts from helm-repo, git, OCI, or S3 sources. |
| `testenv-stub` | Stub testenv for fast testing without real resources. |

**Test Runners (4):**

| Tool | Purpose |
|---|---|
| `go-test` | Runs Go tests with coverage reporting. |
| `go-lint-tags` | Verifies all test files have build tags. |
| `generic-test-runner` | Wraps any shell command as a test. |
| `parallel-test-runner` | Runs multiple test runners concurrently. |

**Test Management (1):**

| Tool | Purpose |
|---|---|
| `test-report` | Aggregates and queries test reports. |

**Code Quality (5):**

| Tool | Purpose |
|---|---|
| `go-format` | Formats Go code with gofmt and goimports. |
| `go-lint` | Runs golangci-lint. |
| `go-lint-licenses` | Verifies Apache 2.0 license headers on all Go files. |
| `license-header` | Adds the Apache 2.0 header to source files of every language and writes LICENSE. |
| `license-lint` | Verifies LICENSE and the license header of source files of every language. |

**Code Generation (4):**

| Tool | Purpose |
|---|---|
| `go-gen-mocks` | Generates mock implementations for testing. |
| `go-gen-openapi` | Generates Go client/server code from OpenAPI specs. |
| `go-gen-protobuf` | Compiles Protocol Buffer definitions. |
| `go-gen-bpf` | Generates BPF bytecode. |

**Dependency Detection (3):**

| Tool | Purpose |
|---|---|
| `go-dependency-detector` | Scans Go AST for file and package dependencies (lazy rebuild). |
| `go-gen-mocks-dep-detector` | Detects dependencies for mock generation targets. |
| `go-gen-openapi-dep-detector` | Detects dependencies for OpenAPI generation targets. |

## What does each package do?

**Public packages (`pkg/`):**

| Package | Purpose |
|---|---|
| `enginecli` | Engine CLI framework. Parses flags, starts MCP server. |
| `enginedocs` | Generates MCP documentation from engine schemas. |
| `engineframework` | Type-safe engine framework. Schema validation, handler registration. |
| `engineversion` | Engine version management and reporting. |
| `eventualconfig` | Async configuration with eventual consistency for testenv chains. |
| `flaterrors` | Flattens nested error trees into flat lists. |
| `forge` | Core types: BuildSpec, TestSpec, TestReport, artifact store. |
| `mcpserver` | MCP server framework. JSON-RPC 2.0 message handling. |
| `mcptypes` | MCP protocol types: BuildInput, RunInput, CreateInput. |
| `mcputil` | MCP utilities: validation, batch handling, response formatting. |
| `portalloc` | Dynamic port allocation with flock-based persistence. |
| `templateutil` | Template utilities for Go text/template expansion. |
| `testenvutil` | Test environment utilities shared across testenv sub-engines. |

**Internal packages (`internal/`):**

| Package | Purpose |
|---|---|
| `cmdutil` | Command execution utilities (exec.Command wrappers). |
| `engineresolver` | Resolves engine URIs (`forge://`, `alias://`) to MCP server binaries. |
| `enginetest` | Test helpers for engine development. |
| `forgepath` | Forge path resolution (config, artifact store, build output). |
| `gitutil` | Git operations (SHA, version, dirty state). |
| `integration` | Integration test utilities (Kind, registry helpers). |
| `mcpcaller` | MCP client caller. Sends JSON-RPC 2.0 requests to engines. |
| `orchestrate` | Build and test orchestration logic. |
| `testutil` | General test utilities (temp dirs, assertions). |
| `util` | General utilities (string helpers, env manipulation). |

## How do I create a new engine?

Use `forge-dev` to scaffold the engine from an OpenAPI spec:

```bash
# 1. Create directory structure
mkdir -p cmd/my-engine

# 2. Create OpenAPI spec at cmd/my-engine/openapi.yaml

# 3. Generate scaffolding
go run ./cmd/forge-dev generate --src ./cmd/my-engine

# 4. Implement the handler in cmd/my-engine/handler.go

# 5. Add to forge.yaml build section
#    - name: my-engine
#      src: ./cmd/my-engine
#      dest: ./build/bin
#      engine: forge://go-build

# 6. Reference in forge.yaml test or build section
#    engine: forge://my-engine
```

See [Engine Development](./docs/dev/getting-started.md) and [forge-dev](./docs/dev/forge-dev.md) for complete guides.

## What conventions must I follow?

**Build tags on all test files.** Every `_test.go` file requires a build tag as the first line:

```go
//go:build unit
```

Valid tags: `unit`, `integration`, `cluster`, `e2e`, `e2erun`. The `lint-tags` stage enforces this.

**License headers on all source files.** Every `.go` file starts with the header below. A YAML file and a shell script carry the same text behind `#`:

```go
// Copyright 2024 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// ...
```

`forge build license-headers` adds a missing header. The `lint-license` stage fails for a file without a header. Test files place the build tag before the license header.

**Generated files.** Files produced by `forge-dev` (in `cmd/*/`) are regenerated on build. Do not edit generated code manually -- modify the OpenAPI spec and regenerate.

**Engine URIs.** Reference engines as `forge://engine-name` or `alias://alias-name` in `forge.yaml`. The `engine:` field names the engine; `builder:` is not a valid field.

**Linting.** The project runs golangci-lint with 41 linters enabled. Run `go run ./cmd/forge test lint run` before pushing.

## Documentation

| Audience | Documents |
|---|---|
| Users | [getting-started](./docs/user/getting-started.md), [forge-cli](./docs/user/forge-cli.md), [forge-yaml-schema](./docs/user/forge-yaml-schema.md), [testing](./docs/user/testing.md) |
| Engine developers | [getting-started](./docs/dev/getting-started.md), [forge-dev](./docs/dev/forge-dev.md), [creating-build-engine](./docs/dev/creating-build-engine.md) |
| Architecture | [DESIGN.md](./DESIGN.md), [testenv-architecture](./docs/architecture/testenv-architecture.md) |
