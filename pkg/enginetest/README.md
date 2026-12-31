# Tests that every engine must pass

The package `enginetest` tests every engine of a repository with one function call. An engine is a program that forge starts for a build, a test or a generation. An engine in another repository uses the same call as the engines of forge.

## How to use the package

Write one test file with the build tag `integration`, for example `cmd/engines_test.go`:

```go
func TestTheEnginesOfThisRepository(t *testing.T) {
	enginetest.TestEveryEngine(t, "..")
}
```

The second argument is the root of the repository. Run `forge build` first, because the tests start the programs below `build/bin`. A missing program fails the test.

## What the call tests

`TestEveryEngine` reads every file `cmd/*/forge-dev.yaml`. A new engine needs no entry in a list. A file with the kind `cli`, `binary` or `rest-api` describes no engine, so the call leaves the file out.

| Test | Engines |
|---|---|
| The program prints its version for `version`, `--version` and `-v` | all |
| The engine offers the tools of its kind | all |
| The tool `openapi` returns the file `spec.openapi.yaml` of the engine | all |
| The tool `config-validate` refuses an unknown key by its name | all |
| The tool `config-validate` answers the kind, the platforms and the key `frozen` of `forge-dev.yaml` | all, platforms and `frozen` only for the kind `builder` |
| The Go code of the engine never reads the raw `input.Spec`, because the parameter `spec` holds every key of the schema with its type | all, no test for an engine in another language |
| A build refuses a wrong platform and a platform that the engine does not declare | kind `builder` |
| A build never writes `go.mod` or `go.sum` | kind `builder` |

## Examples in the guides

`TestEveryGuide` reads each YAML example in each Markdown file of the repository. Write the test with the build tag `unit`:

```go
func TestForgeAcceptsEveryKeyThatAGuideShows(t *testing.T) {
	enginetest.TestEveryGuide(t, "..")
}
```

The test fails when an example shows a key that forge or the engine refuses, or an engine that forge no longer has. The test knows the engines of the repository and the engines of forge. The settings of any other engine stay unchecked.

## Connections between the programs

`TestEveryConnection` reads the Go code of the repository and finds each place that opens an MCP connection itself. Write the test with the build tag `unit`:

```go
func TestEachConnectionComesFromForge(t *testing.T) {
	enginetest.TestEveryConnection(t, "..")
}
```

The MCP library ends a connection when one line has more than 16777216 bytes. An engine sends each answer as one line, and an answer that holds a long test log or a record of a release can be larger. The package `pkg/mcputil` opens the connections without this limit:

| Function | Connection |
|---|---|
| `EngineCommand` | A program starts an engine and calls its tools. |
| `EngineStreams` | An engine answers the program that started it, or a caller has the two streams of the engine. |
| `AgentStreams` | A program answers an AI agent. The limit of 16777216 bytes stays, because forge does not start the agent. |

The test accepts an own connection that removes the limit itself, such as `&mcp.CommandTransport{Command: command, MaxLineLength: -1}`. A generated file opens its connections in this way. A plain number of bytes still counts as a limit, so the test refuses `MaxLineLength: 1024`.

The test leaves out test files and every directory with the name `testdata`, `build`, `.git` or `.forge`.

## Engines that declare `frozen`

A frozen build refuses a lockfile that misses an entry. `TestAFrozenBuild` tests one engine that declares `frozen: true`. The function needs the spec that makes the engine compile a Go module, so the caller passes this spec.
