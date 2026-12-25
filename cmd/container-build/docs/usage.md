# container-build

**Build container images with multiple backend engines and automatic versioning.**

> "Our CI pipeline needed to support both Docker and rootless Kaniko builds. container-build lets us switch backends with an environment variable while keeping consistent versioning and artifact tracking."

## What problem does container-build solve?

Container image builds need to work across different environments - some have Docker daemons, others require rootless builds. container-build provides a unified interface for docker, kaniko, and podman backends while handling git-based versioning and artifact tracking automatically.

## How do I use container-build?

Add a build target to `forge.yaml`:

```yaml
build:
  - name: my-app
    src: ./Containerfile
    engine: forge://container-build
```

Run the build:

```bash
CONTAINER_BUILD_ENGINE=docker forge build
```

## What backend engines are available?

| Engine | Environment Variable | Characteristics |
|--------|---------------------|-----------------|
| docker | `CONTAINER_BUILD_ENGINE=docker` | Fast, requires Docker daemon |
| kaniko | `CONTAINER_BUILD_ENGINE=kaniko` | Rootless, secure, runs in container |
| podman | `CONTAINER_BUILD_ENGINE=podman` | Rootless, requires Podman |

## What configuration options are available?

| Field | Required | Description |
|-------|----------|-------------|
| `name` | Yes | Image name |
| `src` | Yes | Path to Containerfile/Dockerfile |
| `dest` | No | Registry destination (for push) |
| `spec.dependsOn` | No | Dependency detectors whose files stand in the artifact store |

## How do I pass build arguments?

Use the `BUILD_ARGS` environment variable:

```bash
BUILD_ARGS="VERSION=1.0.0,COMMIT=abc123" CONTAINER_BUILD_ENGINE=docker forge build
```

## How do I record the files of a program in an image?

`dependsOn` names the detectors that run after the build. container-build records the files that they name in the artifact store. forge still builds the image every time, because container-build does not record the Containerfile and the copied files. The layer cache of docker, podman or kaniko keeps a repeated build short.

```yaml
build:
  - name: my-app
    src: ./Containerfile
    engine: forge://container-build
    spec:
      dependsOn:
        - engine: forge://go-dependency-detector
          spec:
            filePath: ./cmd/myapp/main.go
            funcName: main
```

## How does it work?

- Tags images with `<name>:<git-sha>` and `<name>:latest`
- Stores artifact metadata in artifact store
- Kaniko exports to tar, then loads into container engine
- The container of kaniko and the tar file go away after every build, also after a failed or cancelled one
- The image `gcr.io/kaniko-project/executor` and the cache directory stay for the next build
- A second build of the same commit takes both tags. The former image stays without a tag, exactly like with a plain `docker build`
- Docker/Podman use native builds for faster execution

## What's next?

- [schema.md](schema.md) - Configuration reference
- [MCP.md](../MCP.md) - MCP tool documentation
