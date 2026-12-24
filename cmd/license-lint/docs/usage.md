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
| LICENSE is not the exact Apache License 2.0 with one line `Copyright YEAR HOLDER` | Delete LICENSE only when you choose the Apache License 2.0, then run `forge build license-headers` |
| The license stands in `LICENSE.md`, `LICENSE-MIT`, `COPYING` or `UNLICENSE` | `git mv LICENSE.md LICENSE` |
| A file like `LICENSE-MIT` or `NOTICE` beside LICENSE names another license or another holder | Check both files, then name the file in `exclude` |
| A source file has no license header | `forge build license-headers` |
| A source file holds a foreign mark, for example the copyright line of another holder | Name the file in `exclude` |
| Your own file holds an incomplete header | Delete the incomplete header, then run `forge build license-headers` |
| Your own file talks about a license in a comment | Write the complete header by hand at the top of the file |
| A license file like `src/LICENSE` is empty | Write the text of the license or delete the file |
| A source file is UTF-16 text | Save the file as UTF-8, then run `forge build license-headers` |
| A file that `portions` lists has no line for the author of the ported code | `forge build license-headers` |
| A file carries a line like `Portions Copyright (c) 2020 Someone`, and `portions` does not list the file | Add the file to `portions`, or delete the line when the file holds no ported code |
| An `exclude` entry or a `portions` entry matches no file | Correct or remove the entry |
| An `exclude` entry matches every file, or the list leaves no source file to check | Name the foreign files only |

`license-headers` is the build entry of the engine license-header. The document of [license-header](../../license-header/docs/usage.md) shows the entry.

## Which files does license-lint check?

license-lint reads the files that git tracks or would track. Files that git ignores do not matter.

license-lint and license-header share one implementation, so both engines agree on every file. The document of [license-header](../../license-header/docs/usage.md) lists the languages, the files without a header, the text of a header and the foreign marks.

## Which settings exist?

| Setting | Required | Meaning |
|---|---|---|
| `exclude` | No | Files and directories that need no header. The setting means the same as in license-header |
| `portions` | No | Files that hold ported code, with the line that names the author. The document of [license-header](../../license-header/docs/usage.md) shows one list for both engines |

## How do I see what the stage leaves out?

license-lint prints the path of each directory with another license, of each file of Ansible Vault, and of each file of an unknown language when there are fewer than 20 of them. The last line holds a count for each reason and for each ending of an unknown language:

```
license-lint: 435 check(s), 0 failed, left out: exclude list 9, generated files 180, testdata 30, unknown language: .json 4, .md 98
```
