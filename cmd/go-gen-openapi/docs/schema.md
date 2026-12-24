# go-gen-openapi Configuration



> Full OpenAPI specification: [spec.openapi.yaml](../spec.openapi.yaml)

## Fields

### `client`

- **Type:** ``
- **Required:** No

### `destinationDir`

- **Type:** `string`
- **Required:** No
- **Description:** Directory of the generated packages (default ./pkg/generated)

### `name`

- **Type:** `string`
- **Required:** No
- **Description:** Name of the API in the file name of the document

### `oapiCodegenVersion`

- **Type:** `string`
- **Required:** No
- **Description:** Version of oapi-codegen to use (default v2.3.0)

### `server`

- **Type:** ``
- **Required:** No

### `sourceDir`

- **Type:** `string`
- **Required:** No
- **Description:** Directory of the document sourceDir/name.version.yaml

### `sourceFile`

- **Type:** `string`
- **Required:** No
- **Description:** Path of the OpenAPI document. Without it, sourceDir, name and version name the document.

### `version`

- **Type:** `string`
- **Required:** No
- **Description:** Version of the API in the file name of the document

