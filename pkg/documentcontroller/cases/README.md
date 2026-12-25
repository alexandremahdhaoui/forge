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
    "message": "unknown key \"titel\", did you mean \"title\"?" } ] }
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
| `unknown-key` | `unknown key "minuts", did you mean "minutes"?` or `unknown key "colour", expected cook, hot or minutes` |
| `missing-key` | `missing required key "minutes"` |
| `duplicate-key` | `duplicate key "minutes"` |
| `wrong-type` | `expected an integer but found many` or `expected a string but found 5, add quotes: "5"` |
| `unknown-value` | `unknown value "rad", did you mean "red"?` or `unknown value "3", expected 1, 2 or 4` |
| `unknown-value` for a `discriminator` | `unknown kind "Profil", did you mean "Profile"?` |
| `bounds` | `0 is too small, the minimum is 1` |
| `pattern` | `"Ab" does not match the pattern ^[a-z]+$` |
| `unknown-name` | `unknown dish "sup", did you mean "soup"?` |
| `unknown-engine` | the message of the program that searched the address |
| `document` | a part of an OpenAPI document that no reader can check |

- Allowed keys and names are sorted by their characters. The values of `enum` and the kinds keep the order of the document. The kinds of a `mapping` keep the order of the `mapping`.
- `did you mean "WORD"?` appears when the nearest allowed word differs in 1 or 2 characters and in fewer characters than the wrong word has. The first of several nearest words wins. A swap of two characters counts as 2.
- Every other message lists the allowed words: `expected a`, `expected a or b`, `expected a, b or c`. An example is the value `"3"` where the number `3` is allowed.
- A message without allowed words ends with `, no keys are allowed here` or with `, no dish is defined`.

A message of `wrong-type` has the form `expected KIND but found VALUE`.

| Expected type | Text of `KIND` |
|---|---|
| string | `a string` |
| integer | `an integer` |
| number | `a number` |
| boolean | `true or false` |
| array | `a list` |
| object | `an object` |

| Found value | Text of `VALUE` |
|---|---|
| a map | `an object` |
| a list | `a list` |
| a value without quotes in one line | the written text, for example `5` |
| a value with quotes in one line | the text between two quotes, for example `"5"` |
| an empty value | `no value` |
| an empty text in quotes, a text over several lines or a text with a line break | `a string` |

The message for a string ends with `, add quotes: "5"` when the value stands in one line without quotes and without a tag.

A tag that fits its value replaces the quotes of the file. The message shows a value with `!!str` between two quotes, and a value with `!!int`, `!!float`, `!!bool` or `!!null` without quotes. An example is `expected a string but found 5` for `!!int "5"`.

| Case of `document` | Place and message |
|---|---|
| `$ref` without a target | the address: `unknown schema "Dsh", did you mean "Dish"?` |
| `$ref` in a circle without any type | each address in the circle: `schema "Menu" only refers to itself, add a type`. The message names the schema that contains the address |
| a word with a value of the wrong type | the value, or its key: the message of `wrong-type` |
| `pattern` | the pattern: `invalid pattern "^(?!soup)" at character 2, a group must start with (, (?: or (?P<name>`. The section about the grammar of a pattern lists the allowed forms |
| `minLength`, `maxLength`, `minItems` and `maxItems` with any other value than an integer from 0 to 9223372036854775807 | the value: `expected an integer from 0 to 9223372036854775807 but found -1` |
| a word of OpenAPI that no reader checks | the word: `unsupported keyword "not"` |
| `type` | the type: `unknown type "text", expected array, boolean, integer, number, object or string` |
| an empty text in `x-defines`, `x-refers`, `x-spec-of` or `propertyName` | the text: `expected at least 1 character but found 0` |
| a `discriminator` without `propertyName` | the key `discriminator`: `missing required key "propertyName"` |
| a `discriminator` without `mapping` beside a choice without `$ref` | the choice: `a choice with a discriminator needs a name, write its schema below components.schemas and refer to it` |

A message prints a word without any change between two quotes, and prints a line break as `\n`. An address is the one exception: a message prints `https://host/path` for `https://user:password@host/path?token=x`, because the output of a lint often lands in a log. The user name, the password, the query and the fragment never appear. A message prints only the scheme, such as `https://`, when a reader cannot tell the host from a password. A version stays, as in `forge://host/tool@v1.0.0`. With another scheme than `forge` or `alias`, a version needs a path and a host with a dot in front of it, because `https://password@host` looks like a version too.

A message of the rule `pattern` starts with `the value does not match the pattern` for an empty text, a text over several lines and a text with a line break. The words are `1 character` and `1 entry` in the singular.

| Case of `bounds` | Message |
|---|---|
| `minimum`, `maximum` | `0 is too small, the minimum is 1`, `9 is too large, the maximum is 5` |
| `exclusiveMinimum`, `exclusiveMaximum` | `0 is too small, it must be greater than 0`, `5 is too large, it must be less than 5` |
| `minLength`, `maxLength` | `expected at least 8 characters but found 2`, `expected at most 5 characters but found 9` |
| `minItems`, `maxItems` | `expected at least 1 entry but found 0`, `expected at most 2 entries but found 3` |

A message prints a bound exactly, in its shortest decimal form without an exponent, so `1.0` in the document becomes `1`. A bound with more than 40 digits in this form appears as written in the document.

The readers compare numbers exactly and never round them. `.inf` is larger than every number, `-.inf` is smaller than every number, and `.nan` breaks no bound.

## Forms that a reader refuses everywhere

A reader refuses these forms in every place of a file, also below a free key that no schema describes. A reader reports no form at a place that already has another finding.

| Form | Rule | Message |
|---|---|---|
| a merge key without quotes | `unknown-key` | `the merge key "<<" is not supported, copy the keys of the other object here` |
| a key that is a map or a list | `wrong-type` | `expected a string but found an object` or `expected a string but found a list`, at the first word inside the key |
| a key that stands twice | `duplicate-key` | `duplicate key "minutes"` |
| a tag that does not fit its value, such as `!!bool "yes"` or `!!str {}` | `wrong-type` | the message of `wrong-type` for the type of the tag |
| `!!null` before a value that is not empty | `wrong-type` | `expected no value after !!null but found x` |
| every tag except `!!null`, `!!bool`, `!!int`, `!!float`, `!!str`, `!!map` and `!!seq` | `wrong-type` | `unsupported tag !foo` |
| a plain value with another meaning in YAML 1.1 | `wrong-type` | `ambiguous value 0755, it means 493 in YAML 1.1 but 755 in YAML 1.2, write 493 or "0755"` |
| | | `ambiguous value yes, it means true in YAML 1.1 but a string in YAML 1.2, write true or "yes"` |

- YAML 1.1 reads `y`, `yes` and `on` as true, and `n`, `no` and `off` as false. The words also count with a large first letter or with only large letters.
- YAML 1.1 reads a number with a leading 0 as octal, reads `0b` as binary, accepts a sign or a large letter before `0x`, and ignores each `_` after the first digit.
- A value with the same meaning in both versions stays allowed, such as `007` and `08`.
- `1:30` and `2026-12-24` stay allowed, although YAML 1.1 reads `1:30` as the number 90 and `2026-12-24` as a date. Both values are texts in YAML 1.2.
- The number in the message keeps the meaning of a YAML 1.1 reader such as Helm, so `288` replaces `defaultMode: 0440`. The value in quotes is a text, and Kubernetes accepts no text for `defaultMode`.
- The written keys keep the meaning of `<<` when a key of the own object wins over the same key of the other object.
- The value of a merge key, and the value of a key that is a map or a list, are not checked for forms.
- A tag before a key is checked too. A key can have the text `yes` or `0755`.
- A text or a number with an unfit or unknown tag counts as a text for the schema. A message then shows a number, `true`, `false` or `null` between two quotes, because the value is no longer a number, a boolean or `null`.

A file with one of these forms has only one finding of the rule `syntax`:

- The characters U+2028, U+2029 and U+0085 end a line in YAML 1.1 and not in YAML 1.2. A reader refuses them everywhere, also in a comment, with `the character U+2028 is a line break in YAML 1.1 but not in YAML 1.2, remove it or write "\u2028" in double quotes`. The written escape is allowed.
- A text after `...` needs `---` before it.
- The line `%YAML 1.2` is refused in Go and accepted in Rust, because the library in Go knows only YAML 1.1. The list holds no case for this line.
- A key without any text, as in `: 1`, is refused. `~` and `""` are keys with a text.
- A map or a list that stands inside 128 other maps and lists is refused with `objects and lists are nested too deeply, the maximum is 128 levels`.

## Grammar of a pattern

Go and Rust use different libraries for patterns, and some patterns mean something else in the other library. Each reader therefore reads a pattern with this small grammar first. A reader refuses every form outside of the grammar and names the character where the form starts. The first character has the number 1.

```text
pattern    = branch { "|" branch }
branch     = { "^" | "$" | value [ repetition ] }
repetition = "*" | "+" | "?" | "{" count "}" | "{" count ",}" | "{" count "," count "}"
count      = "0" | a digit from 1 to 9 { digit }
value      = "." | letters | character | class | group
group      = ( "(" | "(?:" | "(?P<" name ">" ) pattern ")"
name       = ( ASCII letter | "_" ) { ASCII letter | digit | "_" }
class      = "[" [ "^" ] [ "-" ] { entry } [ "-" ] "]"
entry      = letters | character | character "-" character
letters    = "\d" | "\D" | "\w" | "\W" | "\s" | "\S"
character  = a character without a special meaning | "\" mark | "\t" | "\n" | "\r"
mark       = one of ! " # $ % & ' ( ) * + , - . / : ; = ? @ [ \ ] ^ _ ` { | } ~
```

- Outside of brackets the characters `\ . ^ $ | ( ) [ ] { } * + ?` need a backslash.
- Inside brackets the characters `\ [ ]` need a backslash. `^` needs a backslash only as the first character. `-` needs a backslash everywhere except at the start and at the end.
- `\d`, `\w` and `\s` know only ASCII characters. `\s` stands for the space, `\t`, `\n`, `\r` and the form feed.
- `^` and `$` stand for the start and the end of the whole text. `.` stands for every character except `\n`.
- Brackets hold at least 1 and at most 100 entries. A range does not end before it starts.
- A group name stands once in a pattern. Groups stand inside each other for at most 100 levels.
- A pattern stands for at most 1000 characters. Each `^`, `$` and `|` counts as one character. Brackets count as one character, and an empty group counts as one character. A repetition multiplies its value with the largest count, so `(a{100}){100}` stands for 10000 characters.

`\p{L}` is not part of the grammar, because the libraries know different versions of Unicode. Write the ranges of the letters in its place, such as `[A-Za-zÀ-ÖØ-öø-ÿ]`.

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
- Settings with `x-spec-of` are not checked when the address is missing or unknown. An unknown address gives one finding at the address. A document without the schema `Spec` gives the finding `the document of engine "ADDRESS" has no schema "Spec"` of the rule `unknown-engine`.
- Each YAML document of a file with several documents is checked. An empty document beside other documents is skipped. A file without any content counts as an empty map.
- `oneOf` with `discriminator` chooses the schema whose name stands in the key. `mapping` replaces the names. `oneOf` without `discriminator` prefers the schemas whose `type` fits the value, and chooses the first schema with the fewest findings among them. A missing or unknown kind ends the check of the object.
- `x-defines` on an object defines each free key. `x-defines` on a text defines the text. `x-refers` works at the same two places.
- A set with a dot takes the name of its owner. `method` in the set `controller.method` below the controller `Menu` gives `Menu.check`.
