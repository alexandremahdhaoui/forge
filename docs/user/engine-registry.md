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
    runner: forge://go-test@v0.60.0
```

Forge refuses a version for an engine that `engines` maps to a directory, because a directory has only one state. Forge also refuses a version that can move, for example `main`, `latest` or `v0.60`.

Every release after v0.59.0 has a registry. The release v0.59.0 and every older release have no short names. Write the complete address for such a release:

```yaml
engines:
  - alias: machines
    type: testenv
    testenv:
      - engine: forge://github.com/alexandremahdhaoui/testenv-vm/cmd/testenv-vm@v0.16.0
```

## Program that forge starts

Inside the repository of an engine forge starts the engine from the checkout. With `FORGE_RUN_LOCAL_ENABLED=true` forge starts every engine of your workspace from its checkout.

In all other cases forge downloads the released program for your platform once and keeps it in `~/.cache/forge/store`. The error output names each download with its size, for example `downloading testenv-vm v0.61.0, 18 MB`. Forge compiles an engine with `go run` in two cases. The signed registry lists no program for your platform, or the release has no registry.

The tools forge-ci, forge-factory and forge-register find engines in the same way. A program in a directory of `PATH` starts only when two conditions hold. The tool itself belongs to no release, and the program comes from the same commit. A released version of an engine always comes from the registry.

## Signature

The pipeline signs the registry with an Ed25519 key today, and forge contains the public key. An ML-DSA-65 key signs the registry after the change of the key, which the section "New key" describes. ML-DSA is the standard FIPS 204, and no known method lets a quantum computer forge its signatures. The registry contains the SHA-256 checksum of each program, so the signature of the registry covers every program. Forge compares the checksum before each start. A program with one changed byte never starts, and forge does not compile the engine instead.

Forge refuses a registry with a wrong signature and a release without its signature. The message contains the version of the release, and forge does not compile the engine instead. The allow list still decides about every address, also about an address from a signed registry. The page [allow-list.md](./allow-list.md) explains the list.

Check a program that you downloaded by hand with these commands. They need openssl 3.5 or newer:

```sh
version=v0.60.0
release=https://github.com/alexandremahdhaoui/forge-self-factory/releases/download/$version
curl -fsSLO "$release/index.json"
curl -fsSLO "$release/index.json.sig"
curl -fsSL -o key.pem https://raw.githubusercontent.com/alexandremahdhaoui/forge/$version/pkg/engineregistry/public-keys.pem
openssl pkeyutl -verify -pubin -inkey key.pem -rawin -in index.json -sigfile index.json.sig
sha256sum testenv-kind_linux_amd64
grep -B 2 '"testenv-kind_linux_amd64"' index.json
```

The command `openssl` reads only the first key of the file. The first key in `public-keys.pem` therefore always belongs to the signature of the same release.

### New key

The first releases have a signature with an Ed25519 key. The key changes in this order, so that every forge can read the next release:

1. The file `public-keys.pem` gets the new key at its end. The old key still signs this release.
2. The new key moves to the top of the file and signs the next release. Forge still reads the older releases.
3. The old key leaves the file. Forge then refuses every release with a signature of the old key.

A forge from before step 1 cannot read a release with the new key. Its message ends with `because its signature is wrong`. Every later forge says `because its signature fits no public key of this program` and names the next step. An engine without a version is not affected, because forge reads the registry of its own release.

## Registry without GitHub

Set `FORGE_DIST_MIRROR` to an address or a directory that holds the files of one release. Forge reads the registry and the programs from this place and checks the same signature.
