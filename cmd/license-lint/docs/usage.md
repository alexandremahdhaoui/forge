# license-lint

**license-lint fails for a git repository without a complete LICENSE file and for every source file without a license header.**

## How do I use license-lint?

Add a test stage to `forge.yaml`:

```yaml
test:
  - name: lint-license
    runner: forge://license-lint
    spec:
      exclude:
        - third_party
        - src/ported_*.rs
```

Run the stage:

```bash
forge test run lint-license
```

## What does license-lint refuse?

| Problem | Repair |
|---|---|
| LICENSE is missing | `forge build license-headers` |
| LICENSE still holds `[yyyy] [name of copyright owner]` | `forge build license-headers` |
| The Apache text in LICENSE names no holder | Delete LICENSE, then run `forge build license-headers` |
| Another license in LICENSE names no holder | Write the line `Copyright YEAR HOLDER` by hand |
| The license stands in `LICENSE.md` or `COPYING` | `git mv LICENSE.md LICENSE` |
| A source file has no license header | `forge build license-headers` |
| A source file has no license header and LICENSE is not the Apache License 2.0 | Write the header of your license by hand |
| A source file is UTF-16 text | Save the file as UTF-8, then run `forge build license-headers` |
| An `exclude` entry matches no file | Correct or remove the entry |

`license-headers` is the build entry of the engine license-header. The document of [license-header](../../license-header/docs/usage.md) shows the entry.

## Which files does license-lint check?

license-lint reads the files that git tracks or would track. Files that git ignores do not matter.

license-lint and license-header share one implementation, so both engines agree on every file. The document of [license-header](../../license-header/docs/usage.md) lists the languages, the files without a header and the marks of a foreign header.

## Which settings exist?

| Setting | Required | Meaning |
|---|---|---|
| `exclude` | No | Files and directories that need no header. The setting means the same as in license-header |

## How do I see what the stage leaves out?

license-lint prints one line with a count for each reason and for each ending of an unknown language:

```
license-lint: 435 check(s), 0 failed, left out: exclude list 9, generated files 180, testdata 30, unknown language: .json 4, .md 98
```
