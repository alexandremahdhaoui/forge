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
	"encoding/json"
	"encoding/xml"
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
	blankLine     string
}

const (
	shebangLine    = `#![^\[\n][^\n]*(?:\n|\z)`
	jestDocblock   = `/\*\*(?:[^*]|\*+[^*/])*@jest-(?:[^*]|\*+[^*/])*\*+/[^\n]*(?:\n|\z)`
	jupytextHeader = `# ---\r?\n(?:#[^\n]*\n)*?# ---\r?(?:\n|\z)`
	xmlDeclaration = `<\?xml[^>]*\?>`
)

var (
	cBlock       = delimiters{open: "/*", close: "*/"}
	xmlBlock     = delimiters{open: "<!--", close: "-->"}
	slashHeader  = headerStyle{prefix: "// "}
	hashHeader   = headerStyle{prefix: "# "}
	dashHeader   = headerStyle{prefix: "-- "}
	cBlockHeader = headerStyle{open: "/*", prefix: " * ", close: " */"}
	xmlHeader    = headerStyle{open: "<!--", prefix: "  ", close: "-->"}
	shebangFirst = regexp.MustCompile(`\A` + shebangLine)
	markersFirst = regexp.MustCompile(
		`\A(?:##[ \t]*template:[^\n]*(?:\n|\z))?(?:#cloud-[a-z]+\b[^\n]*(?:\n|\z))?` +
			`(?:` + shebangLine + `|#(?:compdef|autoload|[ \t]*yamllint)\b[^\n]*(?:\n|\z))?`,
	)
	charsetFirst = regexp.MustCompile(`\A@charset "[^"\n]*";[ \t]*(?:\r?\n|\z)?`)
)

var (
	slashLanguage = language{
		lineComments:  []string{"//"},
		blockComments: []delimiters{cBlock},
		header:        slashHeader,
		staysFirst:    regexp.MustCompile(`\A(?:` + shebangLine + `|` + jestDocblock + `)`),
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
		staysFirst:   markersFirst,
	}
	pythonLanguage = language{
		lineComments:  []string{"#"},
		blockComments: []delimiters{{open: `"""`, close: `"""`}, {open: `'''`, close: `'''`}},
		header:        hashHeader,
		staysFirst: regexp.MustCompile(
			`\A(?:(?:[ \t\f\r]*(?:#[^\n]*)?\n)?[ \t\f]*#[^\n]*?coding[:=][ \t]*[-\w.]+[^\n]*(?:\n|\z)|` + shebangLine + `|` + jupytextHeader + `)`,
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
		header:        cBlockHeader,
		staysFirst:    charsetFirst,
	}
	scssLanguage = language{
		lineComments:  []string{"//"},
		blockComments: []delimiters{cBlock},
		header:        slashHeader,
		staysFirst:    charsetFirst,
	}
	cLanguage = language{
		lineComments:  []string{"//"},
		blockComments: []delimiters{cBlock},
		header:        cBlockHeader,
	}
	htmlLanguage = language{
		blockComments: []delimiters{xmlBlock},
		header:        xmlHeader,
		staysFirst: regexp.MustCompile(
			`(?i)\A\s*(?:<\?xml[^>]*\?>\s*<!doctype[^>]*>|<\?xml[^>]*\?>|<!doctype[^>]*>)[ \t]*(?:\r?\n)?`,
		),
	}
	xmlLanguage = language{
		blockComments: []delimiters{xmlBlock},
		header:        xmlHeader,
		staysFirst: regexp.MustCompile(
			`\A(?:(?:` + xmlDeclaration + `\s*)?<!DOCTYPE[^>\[]*>|` + xmlDeclaration + `)[ \t]*(?:\r?\n)?`,
		),
	}
	yamlLanguage = language{
		lineComments:  []string{"#", "---"},
		blockComments: []delimiters{{open: "{{/*", close: "}}"}, {open: "{{- /*", close: "}}"}},
		header:        hashHeader,
		staysFirst:    markersFirst,
		goTemplates:   true,
	}
	dockerfileLanguage = language{
		lineComments: []string{"#"},
		header:       hashHeader,
		staysFirst:   regexp.MustCompile(`(?i)\A(?:#[ \t]*(?:syntax|escape|check)[ \t]*=[^\n]*(?:\n|\z))+`),
	}
	hclLanguage = language{
		lineComments:  []string{"#", "//"},
		blockComments: []delimiters{cBlock},
		header:        hashHeader,
	}
	hashLanguage = language{
		lineComments: []string{"#"},
		header:       hashHeader,
		staysFirst:   shebangFirst,
	}
	powershellLanguage = language{
		lineComments:  []string{"#"},
		blockComments: []delimiters{{open: "<#", close: "#>"}},
		header:        hashHeader,
		staysFirst:    shebangFirst,
	}
	batchLanguage = language{
		lineComments: []string{"@rem", "@REM", "rem ", "REM ", "::"},
		header:       headerStyle{prefix: "@rem "},
	}
	assemblyLanguage = language{
		lineComments:  []string{"//", "#", "@", ";"},
		blockComments: []delimiters{cBlock},
		header:        cBlockHeader,
	}
	nasmLanguage = language{
		lineComments: []string{";"},
		header:       headerStyle{prefix: "; "},
	}
	texLanguage = language{
		lineComments: []string{"%"},
		header:       headerStyle{prefix: "% "},
		staysFirst:   regexp.MustCompile(`(?i)\A(?:%(?:&|[ \t]*!TEX)[^\n]*(?:\n|\z))+`),
		blankLine:    "%",
	}
	confLanguage = language{
		lineComments: []string{"#", "!"},
		header:       hashHeader,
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
	".toml":          hashLanguage,
	".dockerfile":    dockerfileLanguage,
	".containerfile": dockerfileLanguage,
	".hcl":           hclLanguage,
	".tf":            hclLanguage,
	".tfvars":        hclLanguage,
	".scss":          scssLanguage,
	".less":          scssLanguage,
	".ps1":           powershellLanguage,
	".psm1":          powershellLanguage,
	".psd1":          powershellLanguage,
	".mk":            hashLanguage,
	".c":             cLanguage,
	".h":             cLanguage,
	".rc":            cLanguage,
	".s":             assemblyLanguage,
	".cc":            slashLanguage,
	".cpp":           slashLanguage,
	".cxx":           slashLanguage,
	".hh":            slashLanguage,
	".hpp":           slashLanguage,
	".hxx":           slashLanguage,
	".cs":            slashLanguage,
	".asm":           nasmLanguage,
	".gql":           hashLanguage,
	".graphql":       hashLanguage,
	".fga":           hashLanguage,
	".tex":           texLanguage,
	".bib":           texLanguage,
	".bat":           batchLanguage,
	".cmd":           batchLanguage,
	".xml":           xmlLanguage,
	".svg":           xmlLanguage,
	".pad":           hashLanguage,
}

var languageByName = []struct {
	name *regexp.Regexp
	lang language
}{
	{regexp.MustCompile(`^go\.(?:mod|work)$`), slashLanguage},
	{regexp.MustCompile(`^(?:GNUmakefile|[Mm]akefile)$`), hashLanguage},
	{regexp.MustCompile(`^\.env(?:rc|\.(?:local|dev|development|prod|production|test|testing|stage|staging|ci|docker))?$|\.env$|^\.(?:bashrc|bash_profile|profile|zshrc|zshenv)$`), shellLanguage},
	{ignoreListName, hashLanguage},
	{regexp.MustCompile(`^\.gitattributes$`), hashLanguage},
	{regexp.MustCompile(`^requirements?(?:[-_.].*)?\.txt$|^(?:etc_)?hosts$`), hashLanguage},
	{regexp.MustCompile(`^\.clang-(?:format|tidy)$`), yamlLanguage},
	{regexp.MustCompile(`\.conf$`), confLanguage},
}

var (
	dockerfileName      = regexp.MustCompile(`^(?:Dockerfile|Containerfile)(?:\.[^.]+)?$`)
	besideADockerfile   = regexp.MustCompile(`\.(?:dockerignore|containerignore|md|json|txt|xml|tmpl|tpl|gotpl)$`)
	ignoreListName      = regexp.MustCompile(`\.[a-z-]*ignore$`)
	lockFileName        = regexp.MustCompile(`[.-]lock\.(?:ya?ml|toml|hcl)$`)
	copyOfAFile         = regexp.MustCompile(`(?:\.(?:example|sample|bak))+$`)
	chezmoiDot          = regexp.MustCompile(`^dot_`)
	openWrtConfig       = regexp.MustCompile(`\A(?:[ \t\r]*(?:#[^\n]*)?\n)*config [\w-]+(?:[ \t]+['"]?[\w-]+['"]?)?[ \t\r]*\n[ \t]+(?:option|list) `)
	shellInterpreter    = regexp.MustCompile(`\A#![^\n]*\b(?:(?:ba|z|da|k|a)?sh|openrc-run)\b`)
	pythonInterpreter   = regexp.MustCompile(`\A#![^\n]*\bpython`)
	scriptInterpreter   = regexp.MustCompile(`\A#![^\n]*\b(?:node|deno|bun|tsx)\b`)
	luaInterpreter      = regexp.MustCompile(`\A#![^\n]*\blua`)
	leadingBlankLines   = regexp.MustCompile(`\A(?:[ \t]*\r?\n)+`)
	firstLineEndsInCRLF = regexp.MustCompile(`\A[^\n]*\r\n`)
)

func languageOf(path string, content []byte) (language, bool) {
	name := chezmoiDot.ReplaceAllString(copyOfAFile.ReplaceAllString(filepath.Base(path), ""), ".")
	if lockFileName.MatchString(name) {
		return language{}, false
	}

	if dockerfileName.MatchString(name) && !besideADockerfile.MatchString(name) {
		return dockerfileLanguage, true
	}

	extension := extensionOf(name)
	if found, ok := languageByExtension[extension]; ok {
		return found, true
	}

	if isData(content) {
		return language{}, false
	}

	for _, known := range languageByName {
		if known.name.MatchString(name) {
			return known.lang, true
		}
	}

	if extension != "" {
		return language{}, false
	}

	return languageOfContent(content)
}

func isData(content []byte) bool {
	content = bytes.TrimSpace(withoutByteOrderMark(content))

	return bytes.HasPrefix(content, []byte("{")) && json.Valid(content) ||
		bytes.HasPrefix(content, []byte("[")) && json.Valid(content) ||
		bytes.HasPrefix(content, []byte("<?xml")) ||
		bytes.HasPrefix(content, []byte("<")) && xml.Unmarshal(content, new(struct{})) == nil
}

func extensionOf(name string) string {
	return strings.ToLower(filepath.Ext(strings.TrimPrefix(name, ".")))
}

func languageOfContent(content []byte) (language, bool) {
	switch {
	case openWrtConfig.Match(content):
		return hashLanguage, true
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
