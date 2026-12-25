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

package godeps

import (
	"go/ast"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func embedPatterns(file *ast.File) []string {
	var patterns []string

	for _, group := range file.Comments {
		for _, comment := range group.List {
			rest, isEmbed := strings.CutPrefix(comment.Text, "//go:embed")
			if !isEmbed {
				continue
			}

			for rest = strings.TrimSpace(rest); rest != ""; rest = strings.TrimSpace(rest) {
				var pattern string

				if quoted, err := strconv.QuotedPrefix(rest); err == nil {
					pattern, _ = strconv.Unquote(quoted)
					rest = rest[len(quoted):]
				} else {
					end := strings.IndexFunc(rest+" ", unicode.IsSpace)
					pattern, rest = rest[:end], rest[end:]
				}

				patterns = append(patterns, strings.TrimPrefix(pattern, "all:"))
			}
		}
	}

	return patterns
}

func (t *dependencyTracker) recordEmbedded(dir string, segments []string) {
	if len(segments) == 0 {
		t.recordTree(dir)

		return
	}

	next := filepath.Join(dir, segments[0])
	if !forge.HasPattern(segments[0]) {
		t.recordEmbedded(next, segments[1:])

		return
	}

	t.record(next)

	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if matches, _ := filepath.Match(segments[0], entry.Name()); matches {
			t.recordEmbedded(filepath.Join(dir, entry.Name()), segments[1:])
		}
	}
}

func (t *dependencyTracker) recordTree(path string) {
	t.record(path)

	entries, err := os.ReadDir(path)
	if err != nil {
		return
	}

	for _, entry := range entries {
		switch inside := filepath.Join(path, entry.Name()); {
		case entry.IsDir():
			t.recordTree(inside)
		case entry.Type().IsRegular():
			t.record(inside)
		}
	}
}
