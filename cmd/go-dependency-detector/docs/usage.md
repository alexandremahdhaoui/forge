# go-dependency-detector

**Detect Go code dependencies to enable lazy rebuild optimization.**

> "I was rebuilding my Go binaries every time, even when nothing changed. Now forge only rebuilds when my actual dependencies change."

## What problem does go-dependency-detector solve?

Building Go binaries is fast, but unnecessary rebuilds waste time. This detector analyzes Go source code to find all dependencies (local files and external packages) for a given function, enabling forge to skip builds when nothing has changed.

## How do I use go-dependency-detector?

You don't invoke it directly. go-build starts it by itself. container-build starts it when `dependsOn` names it:

```yaml
build:
  - name: myapp-image
    src: ./containers/myapp/Containerfile
    engine: forge://github.com/alexandremahdhaoui/forge-engine-container/cmd/container-build
    spec:
      dependsOn:
        - engine: forge://go-dependency-detector
          spec:
            filePath: ./cmd/myapp/main.go
            funcName: main
```

## What does it detect?

### File Dependencies

The answer holds an absolute path and a sha256 digest for each input of `go build`:
- `go.mod`, `go.sum` and `go.work`
- Each file that can take part in a build, in each local package that the function imports, and the embedded files
- The names of these files in each local package, so a new file changes a digest

The versions of external packages stand in `go.mod` and `go.sum`, so the answer names no external package.

## How does lazy rebuild work?

1. On first build, dependencies are detected and stored with the artifact
2. On subsequent builds, digests are compared
3. If no dependencies changed, build is skipped
4. If any dependency changed, rebuild is triggered

## What's next?

- [schema.md](schema.md) - Configuration reference
- [MCP.md](../MCP.md) - MCP tool documentation
- [go-build usage](../../go-build/docs/usage.md) - Build engine documentation
