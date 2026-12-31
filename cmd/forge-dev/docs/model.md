# The forge-dev model

forge-dev generates programs from typed sources along two axes. Kind says
what the program is. Language says what emits it. A generator fills one
kind and language cell. The defaults ship here. A custom generator is any
forge engine, so a new cell never touches forge-dev.

## What core owns and generators never do

forge-dev core parses `forge-dev.yaml` and the OpenAPI spec, validates
them, computes the source checksum, emits
`zz_generated.runnable.yaml` and the shared docs, and writes files. A
generator only answers file contents. This split is the contract: a
generator cannot weaken freshness, escape the engine directory, or
redefine the runnable manifest.

## Kind, axis one

| Kind | Layout | The generated skeleton |
|---|---|---|
| mcp-server | `layout.tools` | stdio JSON-RPC server, config-validate derived from the Spec schema |
| rest-api | the OpenAPI paths | HTTP server: typed handler per operation, mux from the paths verbatim, LISTENING line on bind. A nil handler answers 501, never a 404. Each error answer has the form of RFC 9457, and the text of the handler stands in `detail`. The Go library answers a request that is not valid HTTP with plain text before the generated code runs, and the library has no setting for this answer. A client has 30 seconds for the headers. The server drops the text that a handler did not read, at most 2097152 bytes in 30 seconds. An error answer to a text that no handler read then becomes 408 for a text that is too slow, 413 for a text that is too long and 400 for a broken text. After each of these limits the server ends the connection and prints one line. A text that a handler reads has no limit, and neither has the text of a request whose handler calls `EnableFullDuplex` |
| cli | `layout.commands` | argv dispatcher, exit codes pass through, unknown command fails loud |
| binary | none | nothing. The runnable manifest and the docs are the output |

A custom kind is any other name plus whatever layout its generator
defines. Core passes the layout through opaquely and the generator
validates it. Every kind's runnable manifest has the same `inputs:`
shape, so forge-factory checks inputs without knowing kinds.

### The contract kinds

A contract kind names the contract the engine implements. Its tools,
their inputs and their outputs belong to that contract, so the file
declares none of them. A builder and a test-runner may declare more tools
in `layout.tools`. forge-dev refuses the names `build` and `buildBatch`
for a builder and the name `run` for a test-runner. Every other contract
kind refuses `layout.tools`.

| Kind | Handler the author writes |
|---|---|
| builder | `Build(ctx, BuildInput, *Spec) ([]Artifact, error)`, and one handler per `layout.tools` entry |
| test-runner | `Run(ctx, RunInput, *Spec) (*TestReport, error)`, and one handler per `layout.tools` entry |
| testenv-subengine | `Create`, `Delete` and `Provides` |
| dependency-detector | the detect tool registration |
| mcp-server | one handler per `layout.tools` entry |

## Language, axis two

Builtin cells today. mcp-server in go, rust, python and typescript.
The contract kinds are go only. cli and rest-api in go. binary in every
language. Every other cell is external.

## Generator, the extension door

```yaml
name: my-gui
kind: gui
language: rust
generator: forge://github.com/x/gui-gen/engines/gui-gen
layout:
  windows:
    - name: main-window
```

A generator is an MCP engine with one tool, `generate`. It receives the
normalized model and answers files:

```json
// input
{"name","version","description","kind","language","packageName",
 "layout","runtime","openapiSpec","protoSpec","wiringSpec","checksum","srcDir"}
// output
{"files":[{"path":"zz_generated_gui.rs","content":"..."}],"manifest":false,
 "reads":["../shared/colors.yaml","../shared"]}
```

`reads` names every file and every directory that the generator read on its
own. A path in `reads` is relative to `srcDir` and may point outside of the
engine directory. forge-dev records the digest of each file. forge-dev
records the sorted names in a listed directory, so a new file changes the
record. forge-dev records both after forge-dev wrote the files. A listed
path that does not exist fails the build before forge-dev writes a file.

A generator that reads nothing on its own answers an empty list. When a
generator answers no list, forge-dev cannot know which files count, so the
record of the cell names no input.

forge runs every generator at every build today, because forge-dev does not
declare the capability `incremental`. The list `reads` fills only the record
of the build.

Paths in `files` are relative to the engine directory and never escape it. The
generator resolves like every engine: `forge://` through the factory and
register, so a generator is versioned, proven and cached like anything
else it generates for.

## Refusals of a generator

A generator answers either `files` or `refusals`. A refusal is one mistake in
a text that the generator received:

```yaml
refusals:
  - document: openapi
    path:
      - paths
      - /consent
      - post
      - x-ports
      - 0
      - instant
    message: unknown key "instant", expected adapters, kind, name or spec
```

| Key | Value |
|---|---|
| `document` | `config` for `forge-dev.yaml`, or `openapi`, `proto` or `wiring` for the text of the same name, or the path of a file that the generator opened itself |
| `path` | Keys and indexes from the top of the document to the mistake. forge-dev finds the file, the line and the column from the path |
| `message` | The mistake and its repair |

- The path of a file in `document` is the same text as in `reads`, and the
  answer lists the file there. The file lies in the project, which is the nearest
  directory with a `forge.yaml` above the cell. forge-dev refuses every other
  path.
- When several cells report the same mistake at the same line, `forge build` and
  the tool `lint` of forge show the mistake once.
- A path that goes deeper than the file stands at the last key that exists.
- A refusal without a path stands on line 1.
- A generator lists every mistake, because forge-dev shows all refusals at once.
- An older generator returns one error. The error becomes one refusal on line 1
  of the first document of the cell in the order wiring, proto, openapi.
- A generator that does not start is marked at the key `generator`.

## The tool lint

The tool `lint` of forge-dev does everything that a build does and writes
nothing. A build collects all files in memory and writes them after the last
generator answered. The tool stops before the writing, so both give the same
refusals.

- `src` names the directory of `forge-dev.yaml`.
- `path` and `text` hold the unsaved text of one file of the cell. forge-dev
  refuses the text of a file that the cell does not read.
- The answer `findings` holds `path`, `line`, `column`, `endColumn`, `rule` and
  `message` of each refusal.
- forge-dev starts a generator only when the allow list carries the directory
  and the address of the generator.
- A generator that reads another file on its own reads the saved file.

## The wiring spec

A cell may name a `wiring.specPath:` beside `openapi:` and `proto:`. Its
text travels to the generator as `wiringSpec`, and its path joins the
source checksum, so an edit to the wiring file regenerates the cell.

```yaml
wiring:
  specPath: ./wiring.yaml
```

`config-validate` warns when the file does not exist yet, the same way it
warns for an unresolved OpenAPI or proto spec.

A cell with a `generator:` can leave out all three spec files. The
generator decides which file it needs. When a file is missing, the build
and the tool `lint` show an error such as
`openapi.specPath: the generator needs this file`. For example, the
command line of a program with only a language server needs no spec file.

## What core checks after a generator answers

Three rules run on every answer, before the build calls it a success.

1. Every returned path stays inside the engine directory and is named
   `zz_generated`. A path that is not fails with the path and the
   generator URI, and the whole answer is refused before anything is
   written. A generated root is the one exception, because a language or
   Helm names it: `lib.rs`, `main.rs`, `mod.rs`, `__init__.py`,
   `index.ts`, `Chart.yaml` and `values.yaml` are accepted when line one
   carries the generated header. `values.schema.json` is accepted when its
   top level `$comment` carries the generated header, because JSON has no
   comment syntax. One that misses the header fails with the path and says
   the header is missing.
2. The returned list lands in `zz_generated.runnable.yaml` under `files`.
   On the next run a file the previous list held and the new answer does
   not is removed, and the removal is logged. A recorded entry that
   escapes the engine directory is skipped and logged instead of removed.
   So is one that is neither named `zz_generated` nor a generated root. A
   recorded generated root is removed only when the file on disk still
   carries the generated header, or when it is already gone. A generated
   root without the header is hand written, so it is skipped and logged.
3. An answer with `manifest: true` must hold `zz_generated_cell.yaml`. An
   answer without it fails naming the generator.

## The config keys: the spec is the source of truth

Any cell may name a `configGenerator:`. It speaks the same `generate`
contract, but fills only the config keys: a Spec schema decides the keys,
and the generator answers a typed loader for them. Flag beats env beats
default, a required key with no value is an error, an unknown flag is an
error. Nothing declares a key twice: the schema that validates the spec
is the one that grows its flags and env.

```yaml
kind: cli
configGenerator: forge://github.com/alexandremahdhaoui/golden-configgen/cmd/configgen-gen
```

The block form names the directory the answer lands in. Every path the
config generator answers is prefixed with it. An `outputDir:` that is
absolute or escapes the engine directory fails validation naming it.

```yaml
configGenerator:
  engine: forge://github.com/alexandremahdhaoui/golden-configgen/cmd/configgen-gen
  outputDir: src/config
```

A `generator:` and a `configGenerator:` sit together. The main generator
runs first, then the config generator, then the docs. A main generator
that writes `zz_generated_config_spec.yaml` hands the config generator
that schema instead of the cell's `openapi.specPath`, so a cell whose
keys are derived rather than declared still gets a loader.

## Migration from type: and profile:

Both were the same axis under two names, and both are `kind:` now.

- `type: builder` and the other three, and `profile: X` beside
  `kind: mcp-server`: write `kind: X`.
- `type: generic`: `kind: mcp-server` and move `generate.tools` to
  `layout.tools`.

`type:` fails validation naming its replacement. `profile:` is read for
now, so a checkout written before the fold on 2026-09-08 still
generates; it is refused once every repo has moved.

## Migration from surface:

`surface:` is the old name of `layout:`. A file that still carries it
fails to read with the line of the key and the repair, rename the key to layout.
