# Forge Documentation

**Find the right documentation for your needs in under 30 seconds.**

> "I wanted to build my project but didn't know where to start. The getting started guide had me running `forge build` in 2 minutes."
> -- New Forge User

## Quick Navigation

| I want to... | Go to... |
|--------------|----------|
| Build my project | [User: Getting Started](./user/getting-started.md) |
| Run tests | [Testing](./user/testing.md) |
| Use forge in a Go workspace | [Workspace Development](./user/workspace-development.md) |
| Create a custom engine | [Dev: Getting Started](./dev/getting-started.md) |
| Understand the architecture | [Architecture Overview](./architecture/overview.md) |
| Configure forge.yaml | [forge.yaml Schema](./user/forge-yaml-schema.md) |

## Using Forge

Documentation for using forge to build, test, and manage your projects.

- **[Getting Started](./user/getting-started.md)** - First 5 minutes with forge
- **[CLI Reference](./user/forge-cli.md)** - Complete command reference
- **[Testing](./user/testing.md)** - Running tests and managing environments
- **[forge.yaml Schema](./user/forge-yaml-schema.md)** - Configuration reference
- **[Generic Builder](./user/generic-builder.md)** - Custom build commands
- **[Generic Test Runner](./user/generic-test-runner.md)** - Custom test commands
- **[Workspace Development](./user/workspace-development.md)** - Multi-repo Go workspace setup
- **[Lazy Rebuild](./user/lazy-rebuild.md)** - Skip unchanged artifacts
- **[Allow List](./user/allow-list.md)** - Engines and repositories that forge may start
- **[Migrating from Makefile](./user/migrating-from-makefile.md)** - Replace your Makefile

## Extending Forge

Documentation for building custom engines and extending forge capabilities.

- **[Getting Started](./dev/getting-started.md)** - Engine developer introduction
- **[forge-dev](./dev/forge-dev.md)** - Code generation from OpenAPI specs
- **[Creating Build Engines](./dev/creating-build-engine.md)** - Build engine guide
- **[Creating Test Runners](./dev/creating-test-runner.md)** - Test runner guide
- **[Creating Testenv Orchestrators](./dev/creating-testenv-orchestrator.md)** - Testenv orchestrator guide
- **[Creating Testenv Subengines](./dev/creating-testenv-subengine.md)** - Testenv subengine guide

## Understanding Forge

Deep dives into forge architecture and design.

- **[Architecture Overview](./architecture/overview.md)** - High-level system design
- **[Design Document](../DESIGN.md)** - Complete design documentation
- **[Testenv Architecture](./architecture/testenv-architecture.md)** - Test environment system design
- **[Built-in Tools](./user/built-in-tools.md)** - Detailed tool documentation
