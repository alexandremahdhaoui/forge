# Common list of cases

Each reader of OpenAPI documents runs every case in this directory and writes its answers. A test compares the answers of the Go reader with the answers of the Rust reader. The cases hold no expected answers, because a shared expectation lets one common mistake pass in both languages.

## Form of a case file

```yaml
documents:
  menu: |
    openapi: 3.0.3
    components:
      schemas:
        Menu:
          type: object
          properties:
            title:
              type: string
cases:
  - name: a_wrong_key_is_unknown
    files:
      - path: menu.yaml
        document: menu
        schema: Menu
        text: |
          titel: Monday
```

| Key | Meaning |
|---|---|
| `documents` | Text of each OpenAPI document by its address |
| `files` | All files of one project. Names that one file defines are known in every other file of the case |
| `document` and `schema` | The document and the schema below `components.schemas` that describe the file |
| `text` | The complete text of the file |

Every YAML text writes each key and each entry of a list in its own line. A `text` uses braces and brackets only when the case tests this style, because users may write the style.

An address in `x-spec-of` or `format: engine` also names an entry of `documents`. A reader gives the message `no engine has the address "ADDRESS"` when `documents` has no such entry. The schema of an engine is always `Spec`.

## Form of the answers

The answers are one JSON object. Each key is the name of a case, and each value is the list of its findings:

```json
{ "a_wrong_key_is_unknown": [
  { "path": "menu.yaml", "line": 1, "column": 1, "endColumn": 6, "rule": "unknown-key",
    "message": "the key \"titel\" is unknown, the keys are title, write title" } ] }
```

- The findings are sorted by path, line, column, rule and message.
- A line and a column start at 1. A column counts Unicode characters and not bytes. `endColumn` is the first column after the marked word.
- A line ends with `\n`, with `\r\n` or with a lone `\r`. A byte order mark at the start of a file is no column.
- A finding in a wrong document has the address of the document as its `path`. A case with a wrong document reports only the findings of the document.

## Place of a finding

1. A finding about a key marks the key.
2. A finding about a text or a number that stands in one line marks this value with its quotes.
3. Every other finding marks the key directly before the value.
4. An entry of a list has no key. The finding marks the first text or number inside the entry.
5. An empty entry of a list has nothing to mark. The finding marks the nearest key above. In a file without any key above, the finding marks line 1 from column 1 to column 1.

## Rules and messages

| Rule | Message |
|---|---|
| `syntax` | text of the YAML library. The comparison looks only at the path and the rule |
| `unknown-key` | `the key "minuts" is unknown, the keys are cook, minutes, write minutes` |
| `missing-key` | `the key "minutes" is missing, add minutes` |
| `duplicate-key` | `the key "minutes" stands twice, remove one of them` |
| `wrong-type` | `the value 5 is no string, write a text, in quotes when it looks like a number` |
| `unknown-value` | `the value "rad" is unknown, the values are blue, red, write red` |
| `unknown-value` for a `discriminator` | `the kind "Profil" is unknown, the kinds are Profile, ScriptSet, write Profile` |
| `bounds` | `the value 0 is too small, the smallest value is 1, write 1 or more` |
| `pattern` | `the value "Ab" does not match the pattern ^[a-z]+$, write a text that matches the pattern` |
| `unknown-name` | `the dish "sup" is unknown, the dishes are soup, stew, write soup` |
| `unknown-engine` | the message of the program that searched the address |
| `document` | a part of an OpenAPI document that no reader can check |

- Allowed keys and names are sorted by their characters. The values of `enum` and the kinds keep the order of the document. The kinds of a `mapping` keep the order of the `mapping`.
- `, write WORD` appears when the nearest allowed word differs in at most 2 characters and in fewer characters than the wrong word has. The first of several nearest words wins. A swap of two characters counts as 2.
- The plural of a set name ends with `es` after `s`, `x`, `ch` and `sh`. The plural ends with `ies` in place of `y` after a consonant. Every other plural ends with `s`.
- A message without allowed words ends with `, no key is allowed here, remove WORD` or with `, no dish is defined`.

| Case of `wrong-type` | End of the message |
|---|---|
| string | `write a text, in quotes when it looks like a number` |
| integer | `write a number without quotes, such as 1` |
| number | `write a number without quotes, such as 1.5` |
| boolean | `write true or false without quotes` |
| array | `write a list, each entry starts with a dash` |
| object | `write keys with values` |

| Case of `document` | Place and message |
|---|---|
| `$ref` without a target | the address: `the schema "Dsh" is unknown, the schemas are Dish, Menu, write Dish` |
| `$ref` in a circle without any type | each address in the circle: `the schema "Menu" refers only to itself, write its type`. The message names the schema that contains the address |
| a word with a value of the wrong type | the value, or its key: the message of `wrong-type` |
| `pattern` | the pattern: `Go and Rust cannot both read the pattern "^(?!soup)", write \{ for a plain brace and use no look ahead, look behind and back reference` |
| `minLength`, `maxLength`, `minItems` and `maxItems` with a sign `-` or above 9223372036854775807 | the value: the message of `wrong-type` for an integer |
| a word of OpenAPI that no reader checks | the word: `no reader checks the word "not", remove not` |
| `type` | the type: `the type "text" is unknown, the types are array, boolean, integer, number, object, string` |

A message prints a word or an address without any change between two quotes, and prints a line break as `\n`. A value in the message is the written text without quotes. For a map, a list, a text over several lines, a text with a line break or an empty value the message starts with `the value is no KIND` or with `the value does not match the pattern`. The words are `1 character` and `1 entry` in the singular.

| Case of `bounds` | Message |
|---|---|
| `minimum`, `maximum` | `the value 0 is too small, the smallest value is 1, write 1 or more`, `the value 9 is too large, the largest value is 5, write 5 or less` |
| `exclusiveMinimum`, `exclusiveMaximum` | `the value 0 is too small, write more than 0`, `the value 5 is too large, write less than 5` |
| `minLength`, `maxLength` | `the text has 2 characters, write at least 8 characters`, `the text has 9 characters, write at most 5 characters` |
| `minItems`, `maxItems` | `the list has 0 entries, write at least 1 entry`, `the list has 3 entries, write at most 2 entries` |

A message prints a bound exactly, in its shortest decimal form without an exponent, so `1.0` in the document becomes `1`. A bound with more than 40 digits in this form appears as written in the document.

The readers compare numbers exactly and never round them. `.inf` is larger than every number, `-.inf` is smaller than every number, and `.nan` breaks no bound.

## Forms that a reader refuses everywhere

A reader refuses these forms in every place of a file, also below a free key that no schema describes. A reader reports no form at a place that already has another finding.

| Form | Rule | Message |
|---|---|---|
| a merge key without quotes | `unknown-key` | `the key "<<" is unknown, no reader merges keys, write the keys of the other object here` |
| a key that is a map or a list | `wrong-type` | `the value is no string, write a text, in quotes when it looks like a number`, at the first word inside the key |
| a key that stands twice | `duplicate-key` | `the key "minutes" stands twice, remove one of them` |
| a tag that does not fit its value, such as `!!bool "yes"` or `!!str {}` | `wrong-type` | the message of `wrong-type` for the type of the tag |
| `!!null` before a value that is not empty | `wrong-type` | `the value x is not empty, remove !!null` |
| every tag except `!!null`, `!!bool`, `!!int`, `!!float`, `!!str`, `!!map` and `!!seq` | `wrong-type` | `the tag !foo is unknown, remove !foo` |
| a plain value with another meaning in YAML 1.1 | `wrong-type` | `the value 0755 is 493 in YAML 1.1 and 755 in YAML 1.2, write 493 to keep the old meaning or "0755" for a text` |
| | | `the value yes is true in YAML 1.1 and a text in YAML 1.2, write true to keep the old meaning or "yes" for a text` |

- YAML 1.1 reads `y`, `yes` and `on` as true, and `n`, `no` and `off` as false. The words also count with a large first letter or with only large letters.
- YAML 1.1 reads a number with a leading 0 as octal, reads `0b` as binary, accepts a sign or a large letter before `0x`, and ignores each `_` after the first digit.
- A value with the same meaning in both versions stays allowed, such as `007` and `08`.
- `1:30` and `2026-12-24` stay allowed, although YAML 1.1 reads `1:30` as the number 90 and `2026-12-24` as a date. Both values are texts in YAML 1.2.
- The number in the message keeps the meaning of a YAML 1.1 reader such as Helm, so `288` replaces `defaultMode: 0440`. The value in quotes is a text, and Kubernetes accepts no text for `defaultMode`.
- The written keys keep the meaning of `<<` when a key of the own object wins over the same key of the other object.
- The value of a merge key, and the value of a key that is a map or a list, are not checked for forms.
- A tag before a key is checked too. A key can have the text `yes` or `0755`.
- A text or a number with an unfit or unknown tag counts as a text for the schema.

A file with one of these forms has only one finding of the rule `syntax`:

- The characters U+2028, U+2029 and U+0085 end a line in YAML 1.1 and not in YAML 1.2. A reader refuses them everywhere, also in a comment, with `the character U+2028 ends a line in YAML 1.1 and not in YAML 1.2, remove it or write "\u2028" in double quotes`. The written escape is allowed.
- A text after `...` needs `---` before it.
- The line `%YAML 1.2` is refused in Go and accepted in Rust, because the library in Go knows only YAML 1.1. The list holds no case for this line.
- A key without any text, as in `: 1`, is refused. `~` and `""` are keys with a text.
- A map or a list that stands inside 128 other maps and lists is refused with `the value stands deeper than 128 levels`.

## Patterns that a reader refuses

A reader refuses each pattern that Go and Rust do not both read with the same meaning:

- A brace without a repetition, such as `{name}`, and a repetition with a leading zero or a space, such as `{02}`. Go reads both as plain text.
- `\B`, `\Q`, `\E`, `\<`, `\>`, `\u`, `\U`, and a backslash before a digit. `\b` is allowed and knows only ASCII letters.
- `\p{^L}`, `\p{Script=Greek}`, `[[:foo:]]` and `--` inside brackets.
- A repetition directly after a repetition or after flags, such as `a**` and `a(?i)+`. `a+?` is allowed.
- Repetitions of more than 1000 characters, such as `a{1001}` and `(a{100}){100}`.
- Every flag except `i`, `m`, `s` and `U`.
- A name of a group that stands twice, starts with a digit or holds a letter outside of ASCII.

The Rust library also refuses a pattern whose program needs more than 10 megabytes, such as `\pL{1000}`. Go reads this pattern, and the list holds no case for it.

## Meaning of the words

The readers check `$ref`, `type`, `properties`, `required`, `items`, `enum`, `oneOf`, `allOf`, `discriminator`, `additionalProperties`, `nullable`, `pattern`, `format: engine`, all bounds of the table above, `x-defines`, `x-refers` and `x-spec-of`. The readers accept `title`, `description`, `default`, `example`, `examples`, `deprecated`, `readOnly`, `writeOnly`, `externalDocs`, every other `format` and every other word with `x-`. Every other word is refused.

- An object refuses every key that `properties` does not name. `additionalProperties` with a schema or with `true` allows free keys.
- A schema with `properties` or `additionalProperties` and without `type` counts as `object`. A schema with `items` and without `type` counts as `array`.
- `allOf` joins the keys of all parts. A key that stands in two parts must fit both parts. A value must fit the `pattern`, the `enum` and the bounds of every part, and each broken part gives its own finding. Words beside `$ref` and beside `oneOf` count too, and `properties` beside `oneOf` join the keys of each choice.
- When a value has the wrong type for one part, only `wrong-type` appears for this value.
- A circle goes through `$ref`, `allOf` and `oneOf`. A reference below `properties` or `items` makes no circle.
- `type` can be a list of one type and `"null"`, as in OpenAPI 3.1. The list means the same as this type with `nullable: true`. Every other list is refused.
- An empty value is refused, unless the schema says `nullable: true`. A schema without `type`, `properties`, `items` and `enum` accepts every value.
- A plain value follows the core schema of YAML 1.2. `yEs` and `2026-12-24` are texts, `1` is an integer and a number, and `1.0` is only a number.
- A tag decides the type of its value, so `!!str 5` is a text, `!!int "5"` is an integer and `!!float 5` is only a number.
- A value equals an entry of `enum` when both have the same type and the same text. Two numbers are equal when their values are equal, so `1.0` equals `1`.
- An identical finding appears once, for example for an anchor and its aliases. An anchor that contains itself is a finding of the rule `syntax`.
- The value of a key that stands twice is checked like the value of the first key.
- Settings with `x-spec-of` are not checked when the address is missing or unknown. An unknown address gives one finding at the address. A document without the schema `Spec` gives the finding `the document of the engine "ADDRESS" has no schema Spec` of the rule `unknown-engine`.
- Each YAML document of a file with several documents is checked. An empty document beside other documents is skipped. A file without any content counts as an empty map.
- `oneOf` with `discriminator` chooses the schema whose name stands in the key. `mapping` replaces the names. `oneOf` without `discriminator` prefers the schemas whose `type` fits the value, and chooses the first schema with the fewest findings among them. A missing or unknown kind ends the check of the object.
- `x-defines` on an object defines each free key. `x-defines` on a text defines the text. `x-refers` works at the same two places.
- A set with a dot takes the name of its owner. `method` in the set `controller.method` below the controller `Menu` gives `Menu.check`.
