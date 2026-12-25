# Creating Testenv Subengines

**Provision specific resources for test environments.**

> "I needed PostgreSQL for integration tests. I created a subengine that starts a container and writes credentials to tmpDir. Now every test environment gets a fresh database."

## What problem does this solve?

A testenv subengine provisions one specific resource (database, cache, mock service). Subengines are composed by the testenv orchestrator to build complete environments.

## What is a testenv subengine?

A subengine:
- Creates a specific resource (database, cluster, mock API)
- Writes configuration files to the shared tmpDir
- Returns metadata for test runners to consume
- Cleans up resources on delete

**Examples:** `cmd/testenv-stack` in this repository, and testenv-kind, testenv-lcr and testenv-helm-install in the repository [forge-engine-kubernetes](https://github.com/alexandremahdhaoui/forge-engine-kubernetes)

## What MCP tools must it provide?

| Tool | Required | Description |
|------|----------|-------------|
| `create` | Yes | Create resource, return files/metadata |
| `delete` | Yes | Clean up resource. An error makes `forge test-all` fail |
| `config-validate` | Yes | Validate configuration |

**create input/output:**
```go
type CreateInput struct {
    TestID string `json:"testID"` // Unique test environment ID
    Stage  string `json:"stage"`  // Test stage name
    TmpDir string `json:"tmpDir"` // Shared temporary directory
}

type CreateOutput struct {
    TestID           string            `json:"testID"`
    Files            map[string]string `json:"files"`            // Relative paths in tmpDir
    Metadata         map[string]string `json:"metadata"`         // Key-value pairs
    ManagedResources []string          `json:"managedResources"` // For cleanup
}
```

**delete receives what create received.** Forge records the inputs of `create` before the call, so your `delete` gets them also after a `create` that failed or got killed.

| Field | Value |
|---|---|
| `TestID`, `Stage`, `TmpDir`, `RootDir` | The values of `create`. |
| `Spec` | The spec of `create`, with its templates filled in. The third parameter holds the same spec as a typed value. It is nil when `create` had no spec. |
| `Env` | The variables that earlier subengines returned. Forge never records the variables of its own process. |
| `Metadata` | The metadata that `create` received, and the metadata that it returned when it succeeded. |

An engine that needs a variable of the process, for example `KIND_BINARY`, reads it again during `delete`. Name a missing variable in the error, so the user can set it and repeat the command.

An engine built with an older forge receives only the fields that its tool `delete` names.

## How does it integrate with testenv?

The orchestrator calls subengines in order during create, **reverse order** during delete.

**Naming convention:** Prefix files/metadata keys with engine name (e.g., `testenv-postgres.credentials`).

## How do I implement a subengine?

Use forge-dev. Create `forge-dev.yaml` and `spec.openapi.yaml` (see [forge-dev.md](./forge-dev.md)), then implement:

```go
func Create(ctx context.Context, input engineframework.CreateInput, spec *Spec) (*engineframework.TestEnvArtifact, error) {
    containerID := startPostgres(spec.Image, spec.Port)
    credsPath := filepath.Join(input.TmpDir, "db-credentials.yaml")
    writeCredentials(credsPath, containerID)

    return &engineframework.TestEnvArtifact{
        TestID: input.TestID,
        Files: map[string]string{"testenv-postgres.credentials": "db-credentials.yaml"},
        Metadata: map[string]string{"testenv-postgres.containerID": containerID},
        ManagedResources: []string{credsPath, containerID},
    }, nil
}

func Delete(ctx context.Context, input engineframework.DeleteInput, spec *Spec) error {
    return stopContainer(input.TestID)
}

func Provides(_ mcptypes.ConfigValidateInput, spec *Spec) ([]forge.ProvidedName, error) {
    return []forge.ProvidedName{
        {Name: spec.UrlEnv, Kind: forge.ProvidedSecret, Field: "urlEnv"},
    }, nil
}
```

`Delete` returns nil when the resource is gone already. `forge test-all` fails when `Delete` returns an error.

`Provides` names every environment variable that `Create` returns in `Env`. Forge calls `Provides` before the first engine starts. The names depend only on the spec and on the files below `input.DirectoryParams.RootDir`, never on a running program. `forge config validate` sends no `DirectoryParams`, because the files of the project can be missing before the first build. The engine then names nothing. `Provides` returns an empty list when the engine returns no variable.

| Kind | Value of the variable |
|---|---|
| `address` | a network address |
| `file` | the path of a file |
| `machine` | the name of a machine |
| `secret` | a value that no output may show, `forge test get-env` prints `hidden` |
| `text` | every other value |

Forge refuses these mistakes before the first engine starts:

- a template such as `{{.Env.SHOP_ADDR}}` with a name that no earlier engine provides
- two engines that provide the same name

A template can also decide a name, for example when the spec holds `name: "{{.Env.SHOP_NAME}}"` and the engine builds the variable from `name`. The value exists only after the start of an earlier engine. Forge therefore asks for these names directly before the start of the engine, refuses a double name there, and does not check the names of the runner. Before the first start, forge finds such a name with two different test values for each template. A name behind a condition such as `{{if eq .Env.COLOR "red"}}` can look the same for both test values, so forge can refuse a correct runner. Write the name without a condition in this case.

Never put a secret into `Metadata`. Forge prints the metadata, and only the value of a variable in `Env` gets hidden.

Forge stops and deletes the environment when `Create` returns a variable that `Provides` did not name, and when a named variable is missing. An engine from an older forge does not name its variables. Forge prints one line for such an engine and checks no name after it.

**Configure in forge.yaml:**
```yaml
engines:
  - alias: testenv-postgres
    engine: ./cmd/testenv-postgres
  - alias: with-database
    type: testenv
    testenv:
      - engine: forge://testenv-postgres
        spec:
          image: postgres:15

test:
  - name: integration
    runner: forge://go-test
    testenv: alias://with-database
```
