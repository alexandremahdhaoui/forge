# license-header

**license-header adds the Apache License 2.0 header to every source file of a git repository and writes the LICENSE file.**

## How do I use license-header?

Add a build entry with the name `license-headers` to `forge.yaml`. The engine license-lint names this entry in its messages.

```yaml
build:
  - name: license-headers
    src: .
    engine: forge://license-header
    spec:
      holder: "Your Name"
      exclude:
        - third_party
        - src/ported_*.rs
```

Run the entry:

```bash
forge build license-headers
```

Put the entry before the code generators. A new header changes the checksum of a spec file, and the generators write that checksum into the generated code.

`src` names the root of the git repository. The engine refuses a directory below the root.

## Which settings exist?

| Setting | Required | Meaning |
|---|---|---|
| `holder` | Yes | Copyright holder that new headers and a new LICENSE name |
| `exclude` | No | Files and directories that get no header |
| `portions` | No | Files that hold ported code, with the line that names the author of the ported code |

An `exclude` entry is a path from the repository root. The entry of a directory covers every file below the directory. `*` and `?` match inside one directory name or file name. `**` matches across directories. The engine refuses an entry that matches no file, so the list never holds an old path. The engine also refuses an entry that matches every file, and a list that leaves no source file to check. An ignore list like `.gitignore` does not count as a source file here. The engine accepts an entry like `**/*.go` that matches every file of one language while a source file of another language remains, so check such an entry yourself.

The setting `exclude` means the same in license-lint. A YAML anchor declares the list once for both engines:

```yaml
build:
  - name: license-headers
    src: .
    engine: forge://license-header
    spec:
      holder: "Your Name"
      exclude: &foreign
        - third_party

test:
  - name: lint-license
    runner: forge://license-lint
    spec:
      exclude: *foreign
```

## How do I name the author of ported code?

Ported code is code that you translated or copied from another project. A license like MIT allows ported code, and the copyright notice of the author must stay. The setting `portions` lists the ported files and the line that names the author:

```yaml
build:
  - name: license-headers
    src: .
    engine: forge://license-header
    spec:
      holder: "Your Name"
      portions: &ported
        - notice: Portions Copyright (c) 2020 Someone, MIT, see NOTICE
          files:
            - src/parser.rs
            - src/rate_*.rs

test:
  - name: lint-license
    runner: forge://license-lint
    spec:
      portions: *ported
```

license-header writes the line below the Apache header of every listed file. A file with an old header gets only the line. When the header ends on the line that closes the comment, the engine prints a note and you write the line by hand.

license-lint fails in these cases:

- The header of a listed file has no such line
- A file that `portions` does not list carries a declared line, or a line that starts with `Portions` and names a copyright
- A listed file never gets a header, for example a JSON file or a generated file

Both engines refuse an entry that matches no file, an entry without `files` or `notice`, two entries that give one file the same line, and a file that stands in `exclude` and in `portions`. An entry in `files` has the same form as an entry in `exclude`.

## Which files get a header?

| Comment | Files |
|---|---|
| `//` | Go, Rust, TypeScript, JavaScript, proto, C++, C#, SCSS, Less, `go.mod`, `go.work` |
| `#` | Python, shell, PowerShell, YAML, TOML, HCL, Terraform, GraphQL, OpenFGA, Dockerfile, Containerfile, Makefile and `.mk` |
| `#` | `.gitignore` and every other ignore list, `.gitattributes`, `.env`, `.envrc`, `.conf`, `.pad`, `.clang-format`, `hosts`, `requirements.txt`, the configuration files of OpenWrt |
| `--` | Lua, SQL |
| `/* */` | CSS, C with `.h` files, GNU assembly `.s`, Windows resource scripts `.rc` |
| `<!-- -->` | HTML, XML, SVG |
| `;` | NASM assembly `.asm` |
| `%` | LaTeX, BibTeX |
| `@rem` | Batch files `.bat` and `.cmd` |
| `{{- /* */ -}}` | YAML template of a Helm chart, and YAML that starts with `{{` |

Helm drops the comment `{{- /* */ -}}`, so the header never reaches the rendered manifest. A chart template is a YAML file below `templates/` beside a `Chart.yaml`. A chart template without `{{` gets the header with `#`, so kubectl still reads the file.

SCSS and Less drop `//` comments, so the header never reaches the compiled CSS. A LaTeX header is followed by a line with one `%`, because a blank line in LaTeX starts a new paragraph.

The engine reads `a.ts.bak`, `.envrc.example` and `.envrc.sample` like the file without the last ending. The engine reads `dot_bashrc` like `.bashrc`, because chezmoi uses such names.

A script without a file name extension counts when the first line names sh, bash, zsh, dash, ash, ksh, openrc-run, python, node, deno, bun, tsx or lua.

The ending of a file decides the language first. A file like `.env` or `nginx.conf` has no clear ending, so the engine reads the content. Such a file gets no header when the content is JSON or XML.

These lines stay above the header: `#!`, a Go build tag, a Python encoding line, a jupytext header, a Jest docblock with `@jest-`, `<!DOCTYPE`, `<?xml`, `@charset`, `## template:`, `#cloud-config`, `#cloud-boothook`, `# yamllint`, `#compdef`, `#autoload`, the LaTeX lines `%&` and `% !TEX`, and the directives `# syntax=`, `# escape=` and `# check=` of a Dockerfile. A byte order mark stays the first bytes of the file. Line ends and the file mode stay the same.

A new header names the year of the run. An existing header keeps its year, so a second run changes nothing.

## What counts as a header?

A header is one of these two texts in the first comments of a file:

- The line `Copyright YEAR HOLDER` and the complete Apache text of the header
- The line `Copyright YEAR HOLDER` and the line `SPDX-License-Identifier: Apache-2.0`

`HOLDER` is the holder in the LICENSE file. The setting `holder` must name the same holder. The first comments may stand below a template line like `{{- if .Values.enabled }}`.

A foreign mark is a text that points to the license or the copyright of somebody else. The engine searches the complete file for these marks:

| Place | Mark |
|---|---|
| Every line, also inside a string | A line like `Copyright 2020 Someone`, the signs `©`, `&copy;` and `&#169;`, the words `SPDX-License-Identifier`, `SPDX-FileCopyrightText`, `licensed under`, `licensed to`, `disclaims copyright` and `permission is hereby granted` |
| Every comment and docstring | The words `license`, `licence`, `copyright`, `copyleft`, `public domain` and `all rights reserved`, a web address with one of these words, and the name of a license like `MIT`, `BSD`, `GPLv2`, `MPL` or `Apache` |

The word `license` in code is no mark, so a `Cargo.toml` with `license = "Apache-2.0"` gets a header.

A file with a foreign mark and without a header stays untouched, and the engine prints the path and the mark. license-lint fails for such a file until an `exclude` entry names the file. The rule also stops at your own comment about a license, because naming your file is safer than putting your name on foreign code. Write the complete header by hand above such a comment.

A file with the complete header and a foreign mark below the header passes, and both engines print a note with the path and the mark.

The engine cannot see foreign code without a mark. The texts `@author John Smith` and `Adapted from https://example.org` are no marks. Name such code in `exclude` before the first run.

## Which files get no header?

The engine prints a count for each reason in this table after the words `left out`.

| Reason | Files |
|---|---|
| `exclude list` | Files that an `exclude` entry matches |
| `vendor`, `node_modules`, `target`, `testdata` | Files below a directory with this name |
| `templates` | Files below a directory with this name, except the YAML templates of a Helm chart. A header in a template would reach every generated file |
| `generated files` | Files with a name or a directory that starts with `zz_generated`. Files whose first comments hold the line `Code generated ... DO NOT EDIT.` of Go or a line that starts with `Generated by forge` |
| `files below another license` | Files below a directory with a `LICENSE`, `LICENSE-MIT`, `LICENSE.md`, `COPYING`, `UNLICENSE` or `NOTICE` that is not the Apache license of the same holder. The engine prints the name of the license file. When your own files stand in the same directory, name the license file and the foreign files in `exclude`. An empty license file is a problem and leaves nothing out |
| `files of Ansible Vault` | Files that start with `$ANSIBLE_VAULT`. The engine prints each path |
| `empty or binary files` | Files without text |
| `nested git repositories` | Each git repository below the root counts once. A file that both repositories track counts once per file. The engine never enters a nested repository |

The engine prints every other file without a header after the words `unknown language`, with one count for each file name ending. A file without an ending and a lock file count under the full file name. The engine also prints the path of each such file when there are fewer than 20. The LICENSE file covers these files:

- Markdown, MDX, JSON, NDJSON, CSV, TSV, notebooks and lock files
- `.tmpl`, `.tpl` and `.gotpl` files, because a header in a template would reach every generated file
- `.inc` files, because assembly, C and PHP share this ending and need different comments
- Every other language that the first table does not name

The engine does not count symbolic links and files that git ignores.

## What happens to the LICENSE file?

| State of LICENSE | Result |
|---|---|
| Missing | The engine writes the text of the Apache License 2.0 with the line `Copyright YEAR HOLDER` |
| Apache text with the placeholder `[yyyy] [name of copyright owner]` | The engine writes year and holder in the place of the placeholder |
| Exact Apache text with the line `Copyright YEAR HOLDER` | The file stays untouched |
| Exact Apache text with another holder than the setting `holder` | The engine refuses the repository and names both holders |
| Any other text | The engine refuses the repository, because an Apache header would contradict the LICENSE file |
| Missing, but `LICENSE.md`, `LICENSE-MIT`, `COPYING` or `UNLICENSE` exists | The engine refuses the repository and names the command that renames the file |

The comparison with the Apache text ignores spaces and line ends. Only the copyright line is free.

A second license file beside LICENSE is a problem when the file names another license or another holder. The engine prints the name, and license-lint fails until an `exclude` entry names the file.

## Which other cases does the engine refuse?

- A source file in UTF-16, because the header is UTF-8 text
- A LICENSE file that git ignores
- A LICENSE that is a symbolic link
- A `holder` that contains a line end, `*/`, `--` or `}}`
- A file that the engine cannot open for writing

The engine checks every case before the first change, so a refused repository stays untouched. When a write fails later, for example on a full disk, the message names the changed files and the files without a change.
