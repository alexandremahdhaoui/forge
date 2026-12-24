# forge.yaml and forge-dev.yaml follow YAML 1.2

forge reads `forge.yaml` and `forge-dev.yaml` as YAML 1.2. Older versions of forge read both files as YAML 1.1. Some plain values had another meaning in YAML 1.1, so forge refuses these values and names the repair.

| You wrote | Old meaning | Write now for the old meaning | Write now for the text |
|---|---|---|---|
| `y`, `yes`, `on` | `true` | `true` | `"yes"` |
| `n`, `no`, `off` | `false` | `false` | `"no"` |
| `0755` | `493` | `493` or `0o755` | `"0755"` |
| `1_000` | `1000` | `1000` | `"1_000"` |
| `0b101` | `5` | `5` | `"0b101"` |
| `-0x1F`, `0X1F` | `-31`, `31` | `-31`, `0x1F` | `"0X1F"` |

forge also refuses these forms in every place of both files:

- The merge key `<<`. Older versions copied the keys of the other object. Write the keys of the other object in their place. An alias such as `spec: *base` still works.
- A map or a list as a key.
- A tag that does not fit its value, such as `!!bool "yes"`.

A boolean in quotes, such as `frozen: "true"`, is a text. Write `frozen: true` without quotes.

`forge config validate` names each line that you must change.
