# Moving to the code of oapi-codegen v2.9.0

go-gen-openapi generates code with oapi-codegen v2.9.0. The default before was v2.3.0. The answers of a server stay the same, but the new code needs three changes in most projects.

## What to do

1. Run `go get github.com/oapi-codegen/runtime@v1.9.1` before you compile the new code. This library needs Go 1.26. The new code needs v1.9.0 or newer, and the old server code does not compile with it.
2. Read your login code. The generated server no longer writes the scopes that a login needs into the context of a request, and constants such as `BearerScopes` are gone. Code that uses such a constant does not compile. **Code that reads the text `bearer.Scopes` directly still compiles, finds nothing and can let a request pass without a login.**
3. Repair the names that the compiler reports. Some constants of an enum have a longer name, for example `GetPetParamsKindCat` in place of `Cat`.

## What else changes

- An error in the format JSON now contains its additional properties. The old server lost them.
- A response header that the OpenAPI document does not mark as required is now a pointer, for example `*string`.
- The library `github.com/oapi-codegen/runtime` no longer contains the package `strictmiddleware`. Your own middleware uses the types `StrictHandlerFunc` and `StrictMiddlewareFunc` of the generated code.
- A client sends a space in a query as `%20` with the library v1.10.0 or newer. Older versions send `+`. The parameters of a query keep the order of the OpenAPI document.
- An OpenAPI document that refers to another document on the internet gets refused.

## Which version runs

go-gen-openapi takes the first version that exists in this list:

1. The environment variable `OAPI_CODEGEN_VERSION`.
2. The key `oapiCodegenVersion` below `spec` of the build step. The key had no effect in older versions of forge.
3. An installed program `oapi-codegen` in PATH, whatever its version is.
4. v2.9.0.

This build step keeps the old code:

```yaml
build:
  - name: pets-v1
    engine: forge://go-gen-openapi
    spec:
      oapiCodegenVersion: v2.3.0
      sourceFile: ./api/pets.v1.yaml
      destinationDir: ./pkg/generated
      client:
        enabled: true
        packageName: petsclient
```
