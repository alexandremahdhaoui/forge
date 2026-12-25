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
	"regexp"
	"slices"
	"strings"
)

var (
	partOfPattern   = regexp.MustCompile(`(?s)\\[pPx]\{[^}]*\}|\\.|\[\^?\]?(\\.|\[:\^?\w+:\]|[^\]\\])*\]|\(\?P?<[^>]*>|\(\?[a-zA-Z-]*[:)]|\{[^}]*\}|.`)
	escapeInPattern = regexp.MustCompile(`(?s)\\.(\{\^)?`)
	escapeOnlyOfGo  = regexp.MustCompile(`^\\([0-9BQE<>]|[pP]\{\^)`)
	repetition      = regexp.MustCompile(`^\{(0|[1-9][0-9]*)(,(0|[1-9][0-9]*)?)?\}$`)
	changeOfFlags   = regexp.MustCompile(`^\(\?[a-zA-Z-]+\)$`)
)

func goAndRustRead(pattern string) bool {
	compiled, err := regexp.Compile(pattern)
	if err != nil || !rustReadsNames(compiled.SubexpNames()) {
		return false
	}

	if slices.ContainsFunc(escapeInPattern.FindAllString(pattern, -1), escapeOnlyOfGo.MatchString) {
		return false
	}

	parts := partOfPattern.FindAllString(pattern, -1)
	for i, part := range parts {
		isClass := len(part) > 1 && part[0] == '['
		repeatsFlags := i > 0 && changeOfFlags.MatchString(parts[i-1]) && strings.Contains("*+?{", part[:1])

		switch {
		case isClass && strings.Contains(escapeInPattern.ReplaceAllString(part, "a"), "--"),
			part[0] == '{' && !repetition.MatchString(part),
			repeatsFlags:
			return false
		}
	}

	return true
}

func rustReadsNames(names []string) bool {
	names = slices.DeleteFunc(slices.Sorted(slices.Values(names)), func(name string) bool { return name == "" })

	return len(slices.Compact(slices.Clone(names))) == len(names) &&
		!slices.ContainsFunc(names, func(name string) bool { return name[0] >= '0' && name[0] <= '9' })
}
