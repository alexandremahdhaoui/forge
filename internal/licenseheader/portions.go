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

package licenseheader

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

type Portion struct {
	Files  []string
	Notice string
}

var portionLine = regexp.MustCompile(`(?i)^portions\b.*\bcopyright\b`)

func (r repository) matchPortions(portions []Portion, excluded map[string]bool) (map[string][]string, error) {
	notices := make(map[string][]string)

	for index, portion := range portions {
		notice := strings.Join(strings.Fields(portion.Notice), " ")
		if notice == "" {
			return nil, fmt.Errorf("portions[%d].notice is empty: write the line that names the author of the ported code", index)
		}
		if commentText(notice) != notice || holderThatBreaksAComment.MatchString(portion.Notice) {
			return nil, fmt.Errorf("portions[%d].notice %q cannot stand in a comment: give a text on one line without */, -- or }}", index, portion.Notice)
		}
		if len(portion.Files) == 0 {
			return nil, fmt.Errorf("portions[%d].files is empty: list the files that carry the line %q", index, notice)
		}

		for _, entry := range portion.Files {
			matched, err := r.pathsMatching(entry)
			if err != nil {
				return nil, fmt.Errorf("portions[%d].files: reading the entry %q: %w", index, entry, err)
			}
			if len(matched) == 0 {
				return nil, fmt.Errorf("portions[%d].files: the entry %q matches no file of the repository: correct or remove the entry", index, entry)
			}

			for _, path := range matched {
				if excluded[path] {
					return nil, fmt.Errorf("portions[%d].files: %s stands in exclude too: remove the file from one of the two lists", index, path)
				}
				if slices.Contains(notices[path], notice) {
					return nil, fmt.Errorf("portions[%d].files: the entry %q gives %s the line %q again: name each file once", index, entry, path, notice)
				}
				notices[path] = append(notices[path], notice)
			}
		}
	}

	return notices, nil
}

func (r repository) portionProblems() []string {
	var problems []string

	for _, file := range r.files {
		getsNoHeader := file.state == leftOut || file.state == unknownLanguage
		if getsNoHeader && len(r.portions[file.path]) > 0 {
			problems = append(problems, fmt.Sprintf(
				"%s stands in portions, but a file of this kind gets no header: %s", file.path, file.reason,
			))
		}

		if file.state != licensed {
			continue
		}
		for _, line := range r.portionLinesIn(file.lang, file.content) {
			if !slices.Contains(r.portions[file.path], line) {
				problems = append(problems, fmt.Sprintf(
					"%s carries the line %q, but portions does not list the file with this line", file.path, line,
				))
			}
		}
	}

	return problems
}

func (r repository) portionLinesIn(lang language, content []byte) []string {
	var lines []string

	for line := range strings.Lines(lang.textAtTop(content)) {
		line = strings.TrimSpace(line)
		isPortion := portionLine.MatchString(line) || r.isNotice(line)
		if isPortion && !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}

	return lines
}

func (r repository) isNotice(line string) bool {
	for _, notices := range r.portions {
		if slices.Contains(notices, line) {
			return true
		}
	}

	return false
}

func (r repository) missingNotices(file sourceFile, content []byte) []string {
	present := r.portionLinesIn(file.lang, content)

	return slices.DeleteFunc(slices.Clone(r.portions[file.path]), func(notice string) bool {
		return slices.Contains(present, notice)
	})
}

func (l language) insertNotices(content []byte, notices []string) ([]byte, bool) {
	if len(notices) == 0 {
		return content, true
	}

	lines := slices.Collect(strings.Lines(string(content)))
	last := lastHeaderLine(lines)
	if last < 0 {
		return content, false
	}

	raw := strings.TrimRight(lines[last], "\r\n")
	trimmed := strings.TrimSpace(raw)
	prefix := raw[:strings.Index(raw, trimmed)] + commentStart.FindString(trimmed)
	opensOrClosesABlock := commentEnd.FindString(trimmed) != "" ||
		slices.ContainsFunc(l.blockComments, func(block delimiters) bool { return strings.Contains(prefix, block.open) })
	if opensOrClosesABlock {
		return content, false
	}

	lineEnd := lineEndOf(lines[last])
	added := []string{strings.TrimRight(prefix, " ")}
	for _, notice := range notices {
		added = append(added, prefix+notice)
	}

	lines[last] = raw + lineEnd + strings.Join(added, lineEnd) + lineEnd

	return []byte(strings.Join(lines, "")), true
}

func lastHeaderLine(lines []string) int {
	textIs := func(wanted func(string) bool) int {
		return slices.IndexFunc(lines, func(line string) bool { return wanted(commentText(line)) })
	}

	if last := textIs(func(text string) bool { return text == "limitations under the License." }); last >= 0 {
		return last
	}

	spdx := textIs(apacheSPDXLine.MatchString)
	if spdx < 0 {
		return -1
	}

	return max(spdx, textIs(copyrightLineOf("").MatchString))
}

func lineEndOf(line string) string {
	if strings.HasSuffix(line, "\r\n") {
		return "\r\n"
	}

	return "\n"
}
