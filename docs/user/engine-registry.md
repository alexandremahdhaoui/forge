# Engine registry

You write the short name of an engine, and forge finds its program. An engine is a program that forge starts to build or test something.

```yaml
engines:
  - alias: cluster
    type: testenv
    testenv:
      - engine: forge://testenv-kind
```

The registry of engines is the file `index.json` of a toolchain release. The registry holds the name, the address, the kind and the programs of each engine. The address of an engine is its Go package, for example `github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-kind`.

## Order of the search

Forge looks for a short name in these places and takes the first match:

1. An entry with this alias and the key `engine` in your `forge.yaml`.
2. An engine of your repository. The section `build` of `forge.yaml` names its directory in `src`, and the directory holds a `forge-dev.yaml`.
3. An engine of a member of your workspace. The command `forge-factory sync` writes the list into `.forge/engines.yaml`.
4. An engine of the repository forge.
5. The registry of the toolchain release that your forge belongs to.

Forge refuses a short name that two members of your workspace share. The message shows both addresses. Forge refuses an unknown name and shows similar names.

A forge that was built between two releases reads the registry of the release before its commit.

## Version of an engine

An engine without a version has the version of your forge. Write a version to get another release:

```yaml
test:
  - name: integration
    runner: forge://go-test@v0.59.0
```

Forge refuses a version for an engine that `engines` maps to a directory, because a directory has only one state.

A release before the first registry has no short names. Write the complete address for such a release:

```yaml
engines:
  - alias: machines
    type: testenv
    testenv:
      - engine: forge://github.com/alexandremahdhaoui/testenv-vm/cmd/testenv-vm@v0.16.0
```

## Program that forge starts

Inside the repository of an engine forge starts the engine from the checkout. With `FORGE_RUN_LOCAL_ENABLED=true` forge starts every engine of your workspace from its checkout.

In all other cases forge downloads the released program for your platform once and keeps it in `~/.cache/forge/store`. Forge compiles an engine with `go run` when the release has no program for your platform.

## Signature

The pipeline signs the registry with an Ed25519 key, and forge holds the public key. The registry names the SHA-256 checksum of each program, so the signature of the registry covers every program. Forge compares the checksum before each start. A program with one changed byte never starts, and forge does not compile the engine instead.

Forge refuses a registry with a wrong signature. The allow list still decides about every address, also about an address from a signed registry. The page [allow-list.md](./allow-list.md) explains the list.

Check a program that you downloaded by hand with these commands:

```sh
release=https://github.com/alexandremahdhaoui/forge-self-factory/releases/download/v0.59.0
curl -fsSLO "$release/index.json"
curl -fsSLO "$release/index.json.sig"
curl -fsSL -o key.pem https://raw.githubusercontent.com/alexandremahdhaoui/forge/v0.59.0/pkg/engineregistry/public-keys.pem
openssl pkeyutl -verify -pubin -inkey key.pem -rawin -in index.json -sigfile index.json.sig
sha256sum testenv-kind_linux_amd64
grep -A 4 testenv-kind_linux_amd64 index.json
```

## Registry without GitHub

Set `FORGE_DIST_MIRROR` to an address or a directory that holds the files of one release. Forge reads the registry and the programs from this place and checks the same signature.
