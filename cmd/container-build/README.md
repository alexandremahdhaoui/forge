# container-build

A tool for building container images from declarative configuration with support for multiple build engines and artifact tracking.

## What this engine does not do

Read this before choosing it. Three things it declares are not implemented,
and each of them fails silently rather than loudly.

- **It pushes nothing.** `spec.push`, `spec.registry` and `spec.tags` are
  parsed and never read: `build.go` opens with `_ = spec // TODO`. The kaniko
  mode hardcodes `--no-push`, and no mode runs a push command. A build that
  declares `push: true` succeeds having pushed nothing.
- **It builds the host architecture only.** There is no `--platform` anywhere
  in it, so `platforms:` on the build entry does not reach the build.
- **It needs a container engine.** `CONTAINER_BUILD_ENGINE` is required, and
  it is docker, podman or kaniko-in-docker. There is no daemonless path.

The repository forge-testenv uses the engine for `for-testing-purposes`, the
small image of its cluster tests. No build of forge itself uses the engine.

## Use container-build-simple instead when there are no RUN steps

An image that is a base plus a directory of prebuilt files is layer assembly
rather than a build. `forge://container-build-simple` does that in pure Go:
no daemon, no Containerfile, no shellout, and multi-architecture for free,
because everything this engine carries exists to support `RUN`.

Come back here when the image genuinely needs `RUN` steps, and read the list
above first. Fixing it is tracked in FOLLOWUP.md.

## Overview

`container-build` reads container build specifications from `forge.yaml`, builds all defined containers using docker, kaniko, or podman, and writes artifact metadata to an artifact store for version tracking.

## Features

- **Multi-mode support** - Choose between docker, kaniko, or podman build engines
- **Declarative configuration** - Define container builds in `forge.yaml`
- **Git-based versioning** - Uses git commit hash for artifact versions
- **Artifact tracking** - Maintains artifact store with timestamps and versions
- **Rootless builds** - Support for rootless builds via kaniko or podman
- **Automatic tagging** - Tags images with both version and `latest`

## Prerequisites

- Go 1.22.5 or later
- One of: Docker, Podman, or Docker (for kaniko mode)
- Git repository (for version tracking)
- For kaniko mode: Kaniko executor image available

## Build Modes

### docker
Native Docker builds. Fast, requires Docker daemon.

```bash
CONTAINER_BUILD_ENGINE=docker go run ./cmd/container-build
```

### kaniko
Rootless builds using Kaniko executor (runs in container via docker). Secure, supports layer caching.

```bash
CONTAINER_BUILD_ENGINE=kaniko go run ./cmd/container-build
```

### podman
Native Podman builds. Rootless, requires Podman.

```bash
CONTAINER_BUILD_ENGINE=podman go run ./cmd/container-build
```

## Configuration

### forge.yaml

Define container build specifications:

```yaml
build:
  - name: container-build
    src: ./containers/container-build/Containerfile
    engine: forge://container-build
  - name: my-app
    src: ./containers/my-app/Containerfile
    engine: forge://container-build
```

### Environment Variables

| Variable | Description | Required | Default |
|----------|-------------|----------|---------|
| `CONTAINER_BUILD_ENGINE` | Build engine (docker/kaniko/podman) | Yes | - |
| `BUILD_ARGS` | List of build arguments | No | [] |
| `KANIKO_CACHE_DIR` | Cache directory for kaniko mode | No | ~/.kaniko-cache |

## Usage

### Basic Build

```bash
# Build all containers defined in forge.yaml using docker
CONTAINER_BUILD_ENGINE=docker go run ./cmd/container-build
```

### With Build Arguments

```bash
# Pass build arguments to the build engine
CONTAINER_BUILD_ENGINE=docker \
  BUILD_ARGS="GO_BUILD_LDFLAGS=-X main.Version=1.0.0" \
  go run ./cmd/container-build
```

### Kaniko Mode with Custom Cache

```bash
# Use kaniko with custom cache directory
CONTAINER_BUILD_ENGINE=kaniko \
  KANIKO_CACHE_DIR=/custom/cache \
  go run ./cmd/container-build
```

## How It Works

1. **Read Configuration** - Loads `forge.yaml` to get container specs
2. **Get Git Version** - Runs `git rev-parse HEAD` to get current commit hash
3. **Build Each Container** (mode-specific):
   - **docker mode**: Runs `docker build` with tags
   - **kaniko mode**:
     - Runs Kaniko executor in container via docker
     - Exports build to tar file
     - Loads tar into docker
     - Tags with `{name}:{version}` and `{name}:latest`
     - Removes its container and the tar file, also after a failed or cancelled build
   - **podman mode**: Runs `podman build` with tags
4. **Update Artifact Store** - Writes artifact metadata to store file

## Artifact Store

The artifact store (`. ignore.artifact-store.yaml`) contains metadata for all built artifacts:

```yaml
artifacts:
  - name: container-build
    type: container
    location: container-build:2be2494abc123...
    timestamp: "2025-11-02T21:00:00Z"
    version: 2be2494abc123...
  - name: my-app
    type: container
    location: my-app:2be2494abc123...
    timestamp: "2025-11-02T21:00:05Z"
    version: 2be2494abc123...
```

### Artifact Fields

- `name` - Container name from config
- `type` - Always "container" for this tool
- `location` - Local image reference
- `timestamp` - Build time in RFC3339 format
- `version` - Git commit hash
- Each build creates/updates artifact with current version

## Example Workflow

```bash
# 1. Define containers in forge.yaml
cat >> forge.yaml <<EOF
build:
  artifactStorePath: .ignore.artifact-store.yaml
  specs:
    - container:
        name: my-app
        file: ./containers/my-app/Containerfile
EOF

# 2. Create Containerfile
mkdir -p containers/my-app
cat > containers/my-app/Containerfile <<EOF
FROM alpine:3.20
CMD ["echo", "Hello from my-app"]
EOF

# 3. Build (choose your mode)
CONTAINER_BUILD_ENGINE=docker go run ./cmd/container-build
# or
CONTAINER_BUILD_ENGINE=kaniko go run ./cmd/container-build
# or
CONTAINER_BUILD_ENGINE=podman go run ./cmd/container-build

# 4. Verify images
docker images | grep my-app
# my-app    2be2494abc...    ...
# my-app    latest           ...

# 5. Check artifact store
cat .ignore.artifact-store.yaml
```

## Integration with testenv-lcr

The engine testenv-lcr pushes a built image into the registry of a test cluster. Name the image in the test environment:

```yaml
engines:
  - alias: setup-integration
    type: testenv
    testenv:
      - engine: forge://github.com/alexandremahdhaoui/forge-testenv/cmd/testenv-kind
      - engine: forge://github.com/alexandremahdhaoui/forge-testenv/cmd/testenv-lcr
        spec:
          enabled: true
          images:
            - name: local://my-app:latest
```

**Note**: testenv-lcr reads `CONTAINER_ENGINE`, not `CONTAINER_BUILD_ENGINE`, to find the program that pushes the image.

## Troubleshooting

### Git version error

```
Error: getting git version: exit status 128
```

**Solution**: Ensure you're in a git repository with commits:
```bash
git init
git add .
git commit -m "Initial commit"
```

### Kaniko pull error

```
Error: failed to pull image gcr.io/kaniko-project/executor:latest
```

**Solution**: Pull the Kaniko image first:
```bash
docker pull gcr.io/kaniko-project/executor:latest
```

### Container build fails

```
Error: building container
```

**Solution**: Check:
- Containerfile path is correct
- Containerfile syntax is valid
- All referenced files exist in context

### Artifact store not found

The tool creates the artifact store automatically if it doesn't exist. If you see errors reading it, ensure:
- Parent directory exists
- You have write permissions
- File is valid YAML (if it exists)

## Architecture

See [DESIGN.md](../../DESIGN.md#component-catalog) for detailed architecture documentation.

## Related Tools

- [testenv-lcr](https://github.com/alexandremahdhaoui/forge-testenv/blob/main/cmd/testenv-lcr/MCP.md) - Push built images into the registry of a test cluster
- [testenv-kind](https://github.com/alexandremahdhaoui/forge-testenv/blob/main/cmd/testenv-kind/MCP.md) - Local Kubernetes cluster
