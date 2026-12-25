# Lazy Rebuild

**Skip rebuilding what its digests say is fresh.**

## What is lazy rebuild?

A build records what it read and what it wrote, each with the sha256 of
its content. The next build compares those digests with the files on disk
and skips the artifact when every one still matches. Nothing is configured
and no clock is consulted.

## How does forge know when to rebuild?

**Forge rebuilds if ANY of:**
- No record exists for the artifact on this platform
- The record carries no dependencies
- A recorded input is missing, or its content digest differs
- A new or deleted file changes the names in a directory that the build read
- The build entry in `forge.yaml` differs from the entry of the last build
- The output carries a recorded digest and is missing or differs

**Forge skips the rebuild if ALL of:**
- A record exists with dependencies
- Every recorded input still has its recorded digest
- The build entry in `forge.yaml` is still the same
- The output, when digested, still has its recorded digest

A modification time is never read. A `touch` rebuilds nothing; a fresh
clone that dates every file today is exactly as fresh as its content says;
a one-byte edit rebuilds.

## How do I see it in action?

```bash
# First build
forge build
# Output: Building my-app (no previous build for linux/amd64)

# Second build - nothing changed
forge build
# Output: Skipping my-app (unchanged)

# A touch is not a change
touch cmd/my-app/main.go
forge build
# Output: Skipping my-app (unchanged)

# An edit is
echo '// note' >> cmd/my-app/main.go
forge build
# Output: Building my-app (dependency /abs/cmd/my-app/main.go changed)
```

## How do I force a rebuild?

There is no flag. Delete the output and build:

```bash
rm build/bin/my-app
forge build my-app
# Output: Building my-app (artifact build/bin/my-app missing for linux/amd64)
```

The record does not contain the Go version and the variables of your shell,
such as `GOFLAGS`. Delete the output after you changed one of them.

## What is recorded?

- `go-build` records `go.mod`, `go.sum` and the digest of the program that it built. The versions of
  external modules stand in these two files, so no external module is recorded.
- `go-build` records each local package that the program imports. A local package lies in the
  module itself, in a module of `go.work` or in a directory that a `replace` line names. The record
  holds the content of the Go files, assembler files and embedded files of the package.
- `go-build` records the names of the Go files in each local package and the names that a
  `//go:embed` pattern matches. A path such as `greet/[^._]*.go` in the record means these names. A
  new test file changes the names too, so it starts a build.
- `go-build` records `go.work`. When no `go.work` exists, `go-build` records that no parent
  directory has one. A new `go.work` starts a build.
- A generator (`forge-dev`, mocks, openapi) records what it read and what
  it wrote, so a hand-edited generated file is stale by the same rule as
  an edited source and regenerates with no flag.
- An engine that records no dependencies rebuilds every time.

## How do I debug rebuild issues?

```bash
# See the record: paths and digests
grep -A 30 "name: my-app" .forge/artifact-store.yaml

# Reset every record
rm -rf build/ .forge/artifact-store.yaml
forge build
```

## What are the limitations?

- **Inputs are what the detector says**: an engine without a detector
  rebuilds every time.
- **The toolchain is not an input**: a new compiler with the same sources
  does not rebuild on its own.
- **forge builds a container image every time**: container-build does not
  record the Containerfile and the copied files. The key `dependsOn` changes
  nothing about this.

## What's next?

- [Schema Reference](./forge-yaml-schema.md) - Every key of `forge.yaml`
- [Getting Started](./getting-started.md) - Basic forge setup
