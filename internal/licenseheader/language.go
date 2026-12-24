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
	"bytes"
	"path/filepath"
	"regexp"
	"strings"
)

type delimiters struct {
	open  string
	close string
}

type headerStyle struct {
	open   string
	prefix string
	close  string
}

type language struct {
	lineComments  []string
	blockComments []delimiters
	header        headerStyle
	staysFirst    *regexp.Regexp
	goTemplates   bool
}

const shebangLine = `#![^\[\n][^\n]*(?:\n|\z)`

var (
	cBlock       = delimiters{open: "/*", close: "*/"}
	slashHeader  = headerStyle{prefix: "// "}
	hashHeader   = headerStyle{prefix: "# "}
	dashHeader   = headerStyle{prefix: "-- "}
	shebangFirst = regexp.MustCompile(`\A` + shebangLine)
)

var (
	slashLanguage = language{
		lineComments:  []string{"//"},
		blockComments: []delimiters{cBlock},
		header:        slashHeader,
		staysFirst:    shebangFirst,
	}
	goLanguage = language{
		lineComments:  []string{"//"},
		blockComments: []delimiters{cBlock},
		header:        slashHeader,
		staysFirst: regexp.MustCompile(
			`\A(?:[ \t\r]*(?://[^\n]*)?\n)*//(?:go:build|[ \t]*\+build)[ \t][^\n]*(?:\n|\z)`,
		),
	}
	shellLanguage = language{
		lineComments: []string{"#"},
		header:       hashHeader,
		staysFirst:   regexp.MustCompile(`\A(?:` + shebangLine + `|#(?:compdef|autoload)\b[^\n]*(?:\n|\z))`),
	}
	pythonLanguage = language{
		lineComments:  []string{"#"},
		blockComments: []delimiters{{open: `"""`, close: `"""`}, {open: `'''`, close: `'''`}},
		header:        hashHeader,
		staysFirst: regexp.MustCompile(
			`\A(?:(?:[ \t\f\r]*(?:#[^\n]*)?\n)?[ \t\f]*#[^\n]*?coding[:=][ \t]*[-\w.]+[^\n]*(?:\n|\z)|` + shebangLine + `)`,
		),
	}
	luaLanguage = language{
		lineComments:  []string{"--"},
		blockComments: []delimiters{{open: "--[[", close: "]]"}},
		header:        dashHeader,
		staysFirst:    shebangFirst,
	}
	sqlLanguage = language{
		lineComments:  []string{"--"},
		blockComments: []delimiters{cBlock},
		header:        dashHeader,
	}
	cssLanguage = language{
		blockComments: []delimiters{cBlock},
		header:        headerStyle{open: "/*", prefix: " * ", close: " */"},
		staysFirst:    regexp.MustCompile(`\A@charset "[^"\n]*";[ \t]*(?:\r?\n|\z)?`),
	}
	htmlLanguage = language{
		blockComments: []delimiters{{open: "<!--", close: "-->"}},
		header:        headerStyle{open: "<!--", prefix: "  ", close: "-->"},
		staysFirst: regexp.MustCompile(
			`(?i)\A\s*(?:<\?xml[^>]*\?>\s*<!doctype[^>]*>|<\?xml[^>]*\?>|<!doctype[^>]*>)[ \t]*(?:\r?\n)?`,
		),
	}
	yamlLanguage = language{
		lineComments:  []string{"#", "---"},
		blockComments: []delimiters{{open: "{{/*", close: "}}"}, {open: "{{- /*", close: "}}"}},
		header:        hashHeader,
		staysFirst:    regexp.MustCompile(`\A#cloud-config\b[^\n]*(?:\n|\z)`),
		goTemplates:   true,
	}
	tomlLanguage = language{
		lineComments: []string{"#"},
		header:       hashHeader,
	}
	dockerfileLanguage = language{
		lineComments: []string{"#"},
		header:       hashHeader,
		staysFirst:   regexp.MustCompile(`(?i)\A(?:#[ \t]*(?:syntax|escape|check)[ \t]*=[^\n]*(?:\n|\z))+`),
	}
)

var goTemplateHeader = headerStyle{open: "{{- /*", prefix: "  ", close: "*/ -}}"}

var languageByExtension = map[string]language{
	".go":            goLanguage,
	".rs":            slashLanguage,
	".proto":         slashLanguage,
	".ts":            slashLanguage,
	".tsx":           slashLanguage,
	".mts":           slashLanguage,
	".cts":           slashLanguage,
	".js":            slashLanguage,
	".jsx":           slashLanguage,
	".mjs":           slashLanguage,
	".cjs":           slashLanguage,
	".py":            pythonLanguage,
	".pyi":           pythonLanguage,
	".sh":            shellLanguage,
	".bash":          shellLanguage,
	".zsh":           shellLanguage,
	".lua":           luaLanguage,
	".sql":           sqlLanguage,
	".css":           cssLanguage,
	".html":          htmlLanguage,
	".htm":           htmlLanguage,
	".yaml":          yamlLanguage,
	".yml":           yamlLanguage,
	".toml":          tomlLanguage,
	".dockerfile":    dockerfileLanguage,
	".containerfile": dockerfileLanguage,
}

var (
	dockerfileName      = regexp.MustCompile(`^(?:Dockerfile|Containerfile)(?:\.[^.]+)?$`)
	besideADockerfile   = regexp.MustCompile(`\.(?:dockerignore|containerignore|md)$`)
	lockFileName        = regexp.MustCompile(`[.-]lock\.(?:ya?ml|toml)$`)
	shellInterpreter    = regexp.MustCompile(`\A#![^\n]*\b(?:ba|z|da|k)?sh\b`)
	pythonInterpreter   = regexp.MustCompile(`\A#![^\n]*\bpython`)
	scriptInterpreter   = regexp.MustCompile(`\A#![^\n]*\b(?:node|deno|bun|tsx)\b`)
	luaInterpreter      = regexp.MustCompile(`\A#![^\n]*\blua`)
	leadingBlankLines   = regexp.MustCompile(`\A(?:[ \t]*\r?\n)+`)
	firstLineEndsInCRLF = regexp.MustCompile(`\A[^\n]*\r\n`)
)

func languageOf(path string, content []byte) (language, bool) {
	name := filepath.Base(path)
	if lockFileName.MatchString(name) {
		return language{}, false
	}

	if dockerfileName.MatchString(name) && !besideADockerfile.MatchString(name) {
		return dockerfileLanguage, true
	}

	extension := strings.ToLower(filepath.Ext(strings.TrimPrefix(name, ".")))
	if extension != "" {
		found, ok := languageByExtension[extension]
		return found, ok
	}

	return languageOfInterpreter(content)
}

func languageOfInterpreter(content []byte) (language, bool) {
	switch {
	case shellInterpreter.Match(content):
		return shellLanguage, true
	case pythonInterpreter.Match(content):
		return pythonLanguage, true
	case scriptInterpreter.Match(content):
		return slashLanguage, true
	case luaInterpreter.Match(content):
		return luaLanguage, true
	default:
		return language{}, false
	}
}

func (l language) lengthThatStaysFirst(text []byte) int {
	if l.staysFirst == nil {
		return 0
	}

	return len(l.staysFirst.Find(text))
}

func (l language) leadingComments(text []byte) (comments [][]byte, rest []byte) {
	rest = bytes.TrimSpace(text)

	for {
		length := l.commentLength(rest)
		if length == 0 {
			return comments, rest
		}

		comments = append(comments, rest[:length])
		rest = bytes.TrimSpace(rest[length:])
	}
}

func (l language) commentLength(text []byte) int {
	for _, block := range l.blockComments {
		if !bytes.HasPrefix(text, []byte(block.open)) {
			continue
		}

		end := bytes.Index(text[len(block.open):], []byte(block.close))
		if end < 0 {
			return len(text)
		}

		return len(block.open) + end + len(block.close)
	}

	for _, prefix := range l.lineComments {
		if !bytes.HasPrefix(text, []byte(prefix)) {
			continue
		}

		if end := bytes.IndexByte(text, '\n'); end >= 0 {
			return end
		}

		return len(text)
	}

	return 0
}
