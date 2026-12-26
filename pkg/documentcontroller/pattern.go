// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package documentcontroller

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	mostCharactersOfAPattern = 1000
	mostEntriesOfAClass      = 100
	deepestGroup             = 100
	digitsOfARepetition      = 4
	classLetters             = "dDwWsS"
	controlLetters           = "tnr"
)

var (
	repetition = regexp.MustCompile(`^\{(0|[1-9][0-9]*)(?:(,)(0|[1-9][0-9]*)?)?\}`)
	startGroup = regexp.MustCompile(`^\((?:\?:|\?P<([A-Za-z_][0-9A-Za-z_]*)>)?`)
)

type refusedPattern struct {
	character int
	reason    string
}

func (r refusedPattern) Error() string {
	return fmt.Sprintf("at character %d, %s", r.character, r.reason)
}

type patternReader struct {
	letters []rune
	at      int
	names   []string
}

func readPattern(pattern string) error {
	reader := &patternReader{letters: []rune(pattern)}
	if _, err := reader.branches(0); err != nil {
		return err
	}

	if reader.at < len(reader.letters) {
		return reader.escapeOf(reader.at)
	}

	if _, err := regexp.Compile(pattern); err != nil {
		return reader.refuse(0, "the library of Go cannot read the pattern")
	}

	return nil
}

func (r *patternReader) refuse(at int, format string, words ...any) error {
	return refusedPattern{character: at + 1, reason: fmt.Sprintf(format, words...)}
}

func (r *patternReader) escapeOf(at int) error {
	return r.refuse(at, `escape %c as \%c`, r.letters[at], r.letters[at])
}

func (r *patternReader) next(after int) rune {
	if r.at+after >= len(r.letters) {
		return -1
	}

	return r.letters[r.at+after]
}

func (r *patternReader) rest() string {
	return string(r.letters[r.at:])
}

func (r *patternReader) branches(depth int) (characters int, err error) {
	repeatable := 0

	for {
		start := r.at

		switch letter := r.next(0); letter {
		case -1, ')':
			return characters, nil
		case '|', '^', '$':
			r.at++
			characters++
			repeatable = 0
		case '*', '+', '?', '{':
			times, err := r.repetition(repeatable > 0)
			if err != nil {
				return 0, err
			}

			characters += repeatable * (times - 1)
			repeatable = 0
		default:
			if repeatable, err = r.value(depth); err != nil {
				return 0, err
			}

			characters += repeatable
		}

		if characters > mostCharactersOfAPattern {
			return 0, r.refuse(start, "the pattern expands to more than %d characters", mostCharactersOfAPattern)
		}
	}
}

func (r *patternReader) repetition(hasValue bool) (times int, err error) {
	if letter := r.next(0); letter != '{' {
		if !hasValue {
			return 0, r.refuse(r.at, "%c has nothing to repeat", letter)
		}

		r.at++

		return 1, nil
	}

	found := repetition.FindStringSubmatch(r.rest())
	if found == nil || !hasValue {
		return 0, r.refuse(r.at, `escape { as \{, or write a repetition such as a{2}, a{2,} or a{2,5}`)
	}

	least, most := found[1], found[1]
	if found[3] != "" {
		most = found[3]
	}

	if len(least) > digitsOfARepetition || len(most) > digitsOfARepetition {
		return 0, r.refuse(r.at, "the pattern expands to more than %d characters", mostCharactersOfAPattern)
	}

	from, _ := strconv.Atoi(least)
	to, _ := strconv.Atoi(most)

	if to < from {
		return 0, r.refuse(r.at, "the maximum in %s is below the minimum", found[0])
	}

	r.at += len(found[0])

	return max(to, 1), nil
}

func (r *patternReader) value(depth int) (characters int, err error) {
	switch letter := r.next(0); letter {
	case '(':
		return r.group(depth)
	case '[':
		return 1, r.class()
	case ']', '}':
		return 0, r.escapeOf(r.at)
	default:
		if !r.takeClassLetter() {
			_, err = r.character()
		}

		return 1, err
	}
}

func (r *patternReader) group(depth int) (characters int, err error) {
	start := r.at
	found := startGroup.FindStringSubmatch(r.rest())

	switch name := found[1]; {
	case found[0] == "(" && r.next(1) == '?':
		return 0, r.refuse(start, "a group must start with (, (?: or (?P<name>")
	case depth == deepestGroup:
		return 0, r.refuse(start, "groups are nested too deeply, the maximum is %d levels", deepestGroup)
	case name != "" && slices.Contains(r.names, name):
		return 0, r.refuse(start, "duplicate group name %s", quoted(name))
	case name != "":
		r.names = append(r.names, name)
	}

	r.at += len(found[0])

	characters, err = r.branches(depth + 1)
	if err == nil && r.next(0) != ')' {
		err = r.refuse(start, "missing ) at the end of the group")
	}

	r.at++

	return max(characters, 1), err
}

func (r *patternReader) class() error {
	start := r.at
	r.at++

	if r.next(0) == '^' {
		r.at++
	}

	for entries := 0; ; entries++ {
		letter, isLast := r.next(0), r.next(1) == ']'

		switch {
		case letter == -1:
			return r.refuse(start, "missing ] at the end of the brackets")
		case letter == ']' && entries > 0:
			r.at++

			return nil
		case letter == ']' || letter == '[' || letter == '-' && entries > 0 && !isLast:
			return r.escapeOf(r.at)
		case entries == mostEntriesOfAClass:
			return r.refuse(r.at, "the brackets contain more than %d entries", mostEntriesOfAClass)
		case letter == '-':
			r.at++
		default:
			if err := r.entryOfClass(); err != nil {
				return err
			}
		}
	}
}

func (r *patternReader) entryOfClass() error {
	start := r.at

	var first rune

	isClass := r.takeClassLetter()
	if !isClass {
		var err error
		if first, err = r.character(); err != nil {
			return err
		}
	}

	if after := r.next(1); r.next(0) != '-' || after == ']' || after == -1 {
		return nil
	}

	r.at++

	if letter := r.next(0); letter == '[' || letter == '-' {
		return r.escapeOf(r.at)
	}

	if isClass || r.takeClassLetter() {
		return r.refuse(start, "a range must start and end with a single character")
	}

	last, err := r.character()
	if err == nil && last < first {
		return r.refuse(start, "the end of the range %s is before its start", string(r.letters[start:r.at]))
	}

	return err
}

func (r *patternReader) takeClassLetter() bool {
	if r.next(0) != '\\' || r.next(1) == -1 || !strings.ContainsRune(classLetters, r.next(1)) {
		return false
	}

	r.at += 2

	return true
}

func (r *patternReader) character() (rune, error) {
	letter := r.next(0)
	r.at++

	if letter != '\\' {
		return letter, nil
	}

	escaped := r.next(0)
	r.at++

	switch {
	case escaped == -1:
		return 0, r.refuse(r.at-2, `escape \ as \\`)
	case strings.ContainsRune(controlLetters, escaped):
		return map[rune]rune{'t': '\t', 'n': '\n', 'r': '\r'}[escaped], nil
	case isEscapedMark(escaped):
		return escaped, nil
	default:
		return 0, r.refuse(r.at-2, `unsupported escape \%c`, escaped)
	}
}

func isEscapedMark(letter rune) bool {
	return strings.ContainsRune("!\"#$%&'()*+,-./:;=?@[\\]^_`{|}~", letter)
}
