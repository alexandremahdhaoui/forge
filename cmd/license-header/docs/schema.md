# license-header Configuration

Adds the Apache License 2.0 header to every source file of a git repository that has none, and writes the LICENSE file when the repository has none. An existing header keeps its year and its holder.


> Full OpenAPI specification: [spec.openapi.yaml](../spec.openapi.yaml)

## Fields

### `exclude`

- **Type:** `array of string`
- **Required:** No
- **Description:** Files and directories that get no header, as paths from the repository root with the wildcards *, ? and **. An entry that matches no file is refused

### `holder`

- **Type:** `string`
- **Required:** Yes
- **Description:** Copyright holder that new headers and a new LICENSE name

### `portions`

- **Type:** `array of `
- **Required:** No
- **Description:** Files that hold ported code, with the line that names the author of the ported code

