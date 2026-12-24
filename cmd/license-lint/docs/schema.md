# license-lint Configuration

Fails for a git repository without a LICENSE file, for a LICENSE that names no copyright holder, and for every source file without a license header.


> Full OpenAPI specification: [spec.openapi.yaml](../spec.openapi.yaml)

## Fields

### `exclude`

- **Type:** `array of string`
- **Required:** No
- **Description:** Files and directories that need no header, as paths from the repository root with the wildcards *, ? and **. An entry that matches no file is refused

