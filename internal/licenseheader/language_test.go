//go:build unit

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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testHolder = "Alexandre Mahdhaoui"
	testYear   = 2026
)

const noticeLines = `Copyright 2026 Alexandre Mahdhaoui

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.`

func expectedHeader(open, prefix, closing string) string {
	var header strings.Builder

	header.WriteString(open)
	for _, line := range strings.Split(noticeLines, "\n") {
		header.WriteString(strings.TrimRight(prefix+line, " ") + "\n")
	}
	header.WriteString(closing)

	return header.String()
}

var (
	slashNotice    = expectedHeader("", "// ", "")
	hashNotice     = expectedHeader("", "# ", "")
	dashNotice     = expectedHeader("", "-- ", "")
	cssNotice      = expectedHeader("/*\n", " * ", " */\n")
	htmlNotice     = expectedHeader("<!--\n", "  ", "-->\n")
	templateNotice = expectedHeader("{{- /*\n", "  ", "*/ -}}\n")
)

func TestEveryLanguageGetsItsHeaderAndKeepsTheLinesThatMustStayFirst(t *testing.T) {
	tests := []struct {
		name, path, first, notice, rest string
	}{
		{"go", "a.go", "", slashNotice, "package a\n"},
		{"go with a build tag", "a_test.go", "//go:build unit\n", slashNotice, "package a\n"},
		{"go with both forms of a build tag", "a.go", "//go:build linux\n// +build linux\n", slashNotice, "package a\n"},
		{"go with a comment above the build tag", "a.go", "// Tool.\n\n//go:build linux\n", slashNotice, "// Package a.\npackage a\n"},
		{"rust", "a.rs", "", slashNotice, "//! Crate.\nfn main() {}\n"},
		{"rust with an inner attribute", "a.rs", "", slashNotice, "#![no_std]\n"},
		{"rust with a shebang", "a.rs", "#!/usr/bin/env cargo\n", slashNotice, "fn main() {}\n"},
		{"typescript", "a.ts", "", slashNotice, "export {};\n"},
		{"typescript with jsx", "a.tsx", "", slashNotice, "export {};\n"},
		{"javascript with a shebang", "a.mjs", "#!/usr/bin/env node\n", slashNotice, "\"use strict\";\n"},
		{"javascript with jsx", "a.jsx", "", slashNotice, "export {};\n"},
		{"proto", "a.proto", "", slashNotice, "syntax = \"proto3\";\n"},
		{"python", "a.py", "", hashNotice, "\"\"\"Module.\"\"\"\n"},
		{"python with an encoding", "a.py", "# -*- coding: utf-8 -*-\n", hashNotice, "x = 1\n"},
		{"python with a shebang and an encoding", "a.py", "#!/usr/bin/env python3\n# coding: latin-1\n", hashNotice, "x = 1\n"},
		{"shell with a shebang", "a.sh", "#!/bin/sh\n", hashNotice, "set -eu\n"},
		{"shell without a shebang", "a.bash", "", hashNotice, "set -eu\n"},
		{"a shell script named without an ending", "hooks/pre-push", "#!/usr/bin/env bash\n", hashNotice, "set -eu\n"},
		{"a python script named without an ending", "bin/tool", "#!/usr/bin/env python3\n", hashNotice, "x = 1\n"},
		{"lua", "a.lua", "", dashNotice, "return {}\n"},
		{"lua with a shebang", "a.lua", "#!/usr/bin/env lua\n", dashNotice, "return {}\n"},
		{"sql", "a.sql", "", dashNotice, "SELECT 1;\n"},
		{"css", "a.css", "", cssNotice, "body {}\n"},
		{"css with a charset", "a.css", "@charset \"utf-8\";\n", cssNotice, "body {}\n"},
		{"html", "a.html", "", htmlNotice, "<p>text</p>\n"},
		{"html with a doctype", "a.html", "<!DOCTYPE html>\n", htmlNotice, "<html></html>\n"},
		{"html with an xml line", "a.htm", "<?xml version=\"1.0\"?>\n<!doctype html>\n", htmlNotice, "<html></html>\n"},
		{"yaml", "a.yaml", "", hashNotice, "a: 1\n"},
		{"yaml with a document start", "a.yml", "", hashNotice, "---\na: 1\n"},
		{"yaml for cloud-init", "a.yaml", "#cloud-config\n", hashNotice, "users: []\n"},
		{"yaml that starts with a go template", "a.yaml", "", templateNotice, "{{- if .Values.on -}}\na: 1\n{{- end }}\n"},
		{"toml", "a.toml", "", hashNotice, "[package]\n"},
		{"dockerfile", "Dockerfile", "", hashNotice, "FROM scratch\n"},
		{"dockerfile with directives", "Containerfile", "# syntax=docker/dockerfile:1\n# escape=`\n", hashNotice, "FROM scratch\n"},
		{"dockerfile named for a target", "Dockerfile.dev", "", hashNotice, "FROM scratch\n"},
		{"dockerfile named with a prefix", "app.Containerfile", "", hashNotice, "FROM scratch\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			content := tt.first + tt.rest
			expected := tt.notice + "\n" + tt.rest
			if tt.first != "" {
				expected = tt.first + "\n" + expected
			}

			lang, ok := languageOf(tt.path, []byte(content))
			require.True(t, ok)
			require.False(t, carriesHeader(lang, []byte(content)))

			updated := insertHeader(lang, []byte(content), testHolder, testYear)
			assert.Equal(t, expected, string(updated))
			assert.True(t, carriesHeader(lang, updated))

			withCRLF := []byte(strings.ReplaceAll(content, "\n", "\r\n"))
			updated = insertHeader(lang, withCRLF, testHolder, testYear)
			assert.Equal(t, strings.ReplaceAll(expected, "\n", "\r\n"), string(updated))
			assert.True(t, carriesHeader(lang, updated))
		})
	}
}

func TestAFileWithoutACommentSyntaxHasNoLanguage(t *testing.T) {
	for _, path := range []string{
		"README.md", "SKILL.md", "a.json", "a.ndjson", "a.tsv", "a.csv", "a.ipynb",
		"Cargo.lock", "uv.lock", "pnpm-lock.yaml", "go.mod", "go.sum", "main.go.tmpl", "_helpers.tpl",
		"Dockerfile.dockerignore", ".gitignore", ".envrc.example", "LICENSE",
	} {
		_, ok := languageOf(path, []byte("---\nname: x\n---\n"))
		assert.False(t, ok, path)
	}
}

func TestTheByteOrderMarkStaysTheFirstBytes(t *testing.T) {
	lang, _ := languageOf("a.css", nil)
	content := []byte(byteOrderMark + "body {}\n")

	updated := insertHeader(lang, content, testHolder, testYear)

	assert.Equal(t, byteOrderMark+cssNotice+"\nbody {}\n", string(updated))
	assert.True(t, carriesHeader(lang, updated))
}

func TestALastLineWithoutALineEndGetsOneBeforeTheHeader(t *testing.T) {
	lang, _ := languageOf("a.sh", nil)
	assert.Equal(t, "#!/bin/sh\n\n"+hashNotice, string(insertHeader(lang, []byte("#!/bin/sh"), testHolder, testYear)))

	lang, _ = languageOf("a.html", nil)
	assert.Equal(t,
		"<!doctype html>\n\n"+htmlNotice+"\n<html></html>",
		string(insertHeader(lang, []byte("<!doctype html><html></html>"), testHolder, testYear)),
	)
}

func TestTheHeaderReplacesTheBlankLinesAboveTheCode(t *testing.T) {
	lang, _ := languageOf("a.go", nil)

	assert.Equal(t,
		"//go:build unit\n\n"+slashNotice+"\npackage a\n",
		string(insertHeader(lang, []byte("//go:build unit\n\npackage a\n"), testHolder, testYear)),
	)
}

func TestAForeignHeaderCountsAsAHeader(t *testing.T) {
	tests := map[string]string{
		"a.go":     "/*\nCopyright 2023 The Authors\n*/\npackage a\n",
		"b.go":     "//go:build linux\n\n// Copyright 2023 The Authors\npackage a\n",
		"a.rs":     "// SPDX-License-Identifier: MIT\n",
		"a.js":     "#!/usr/bin/env node\n/* @license React */\n",
		"b.js":     "/*! jQuery v2.0.0 | (c) 2005, 2013 jQuery Foundation, Inc. | jquery.org/license\n*/\n(function(){})\n",
		"a.css":    "/*!\n * Font Awesome\n * License - https://fontawesome.com/license/free\n */\n.a{}\n",
		"a.py":     "\"\"\"Tool.\n\nCopyright (c) 2020 Someone\n\"\"\"\n",
		"b.py":     "#!/usr/bin/env python\n# -*- coding: utf-8 -*-\n# Copyright 2020 Someone\n",
		"a.lua":    "--[[\nCopyright 2020 Someone\n]]\nreturn {}\n",
		"a.sql":    "/* Copyright 2020 Someone */\nSELECT 1;\n",
		"a.html":   "<!DOCTYPE html>\n<!-- Copyright 2020 Someone -->\n",
		"b.html":   "<!-- Copyright 2020 Someone -->\n<!DOCTYPE html>\n",
		"a.yaml":   "---\n# Copyright 2020 Someone\na: 1\n",
		"b.yaml":   "{{- /* Copyright 2020 Someone */ -}}\na: 1\n",
		"c.yaml":   "{{/* Copyright 2020 Someone */}}\na: 1\n",
		"a.sh":     "#!/bin/sh\n# Tool.\n\n# MIT License\nset -eu\n",
		"a.proto":  "// Licensed under the Apache License, Version 2.0\nsyntax = \"proto3\";\n",
		"d/a.toml": "# Copyright 2020 Someone\n",
	}

	for path, content := range tests {
		lang, ok := languageOf(path, []byte(content))
		require.True(t, ok, path)
		assert.True(t, carriesHeader(lang, []byte(content)), path)
	}
}

func TestALicenseNamedBelowTheFirstCodeIsNoHeader(t *testing.T) {
	tests := map[string]string{
		"a.go":   "package a\n\n// Copyright 2020 Someone\n",
		"a.py":   "x = 1\n# Copyright 2020 Someone\n",
		"a.html": "<!DOCTYPE html>\n<p></p>\n<!-- Copyright 2020 Someone -->\n",
		"a.css":  "a {}\n/* Copyright 2020 Someone */\n",
	}

	for path, content := range tests {
		lang, _ := languageOf(path, []byte(content))
		assert.False(t, carriesHeader(lang, []byte(content)), path)
	}
}

func TestAGeneratedFileIsKnownByItsMarkInEveryCommentStyleOrByItsName(t *testing.T) {
	tests := map[string]string{
		"src/lib.rs":                          "// Code generated by hexagonal-rust (forge-dev-codegen). DO NOT EDIT.\n",
		"a.yaml":                              "# Code generated by forge-dev. DO NOT EDIT.\na: 1\n",
		"a.css":                               "/* Code generated by site-gen. DO NOT EDIT. */\n",
		"a.html":                              "<!DOCTYPE html>\n<!-- Code generated by site-gen. -->\n",
		"a.sql":                               "-- Code generated by sqlc.\n",
		"a.go":                                "//go:build linux\n\n// Code generated by bpf2go; DO NOT EDIT.\n",
		"b.go":                                "// Package a talks to the server.\n//\n// Code generated by oapi-codegen. DO NOT EDIT.\npackage a\n",
		"notify.yaml":                         "# Tell the factory that forge moved.\n#\n# Generated by forge-ci from spec.watch.\non: push\n",
		"gotk.yaml":                           "---\n# This manifest was generated by flux. DO NOT EDIT.\na: 1\n",
		"zz_generated.a.ts":                   "export {};\n",
		"zz_generated_client/api/__init__.py": "x = 1\n",
	}

	for path, content := range tests {
		lang, ok := languageOf(path, []byte(content))
		require.True(t, ok, path)
		assert.True(t, isGenerated(path, lang, []byte(content)), path)
	}
}

func TestAFileThatTalksAboutGeneratedCodeIsNotGenerated(t *testing.T) {
	tests := map[string]string{
		"a.sh":   "#!/bin/sh\n# Generated code is committed here.\nset -eu\n",
		"a.yaml": "filename: zz_generated.go\n# Code generated by hand\n",
		"a.go":   "// The types are generated from the schema.\npackage a\n",
	}

	for path, content := range tests {
		lang, _ := languageOf(path, []byte(content))
		assert.False(t, isGenerated(path, lang, []byte(content)), path)
	}
}
