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
	batchNotice    = expectedHeader("", "@rem ", "")
	nasmNotice     = expectedHeader("", "; ", "")
	texNotice      = expectedHeader("", "% ", "")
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
		{"hcl", "terragrunt.hcl", "", hashNotice, "include {}\n"},
		{"terraform", "main.tf", "", hashNotice, "/* Network. */\nresource \"a\" \"b\" {}\n"},
		{"terraform variables", "prod.tfvars", "", hashNotice, "a = 1\n"},
		{"scss", "a.scss", "", slashNotice, "// Colors.\n$a: red;\n"},
		{"scss with a charset", "a.scss", "@charset \"utf-8\";\n", slashNotice, "$a: red;\n"},
		{"less", "a.less", "", slashNotice, "@a: red;\n"},
		{"powershell", "a.ps1", "", hashNotice, "Write-Output 1\n"},
		{"powershell with a requires line and parameters", "a.ps1", "", hashNotice, "#requires -Version 5.1\n\nparam([int]$X)\n"},
		{"powershell with help and parameters", "a.ps1", "", hashNotice, "<#\n.SYNOPSIS\nTool.\n#>\nparam([int]$X)\n"},
		{"powershell with a shebang", "a.ps1", "#!/usr/bin/env pwsh\n", hashNotice, "#Requires -Version 7\nparam()\n"},
		{"powershell module", "a.psm1", "", hashNotice, "function A {}\n"},
		{"powershell manifest", "a.psd1", "", hashNotice, "@{}\n"},
		{"makefile", "Makefile", "", hashNotice, ".POSIX:\nall:\n\ttrue\n"},
		{"makefile for gnu make", "GNUmakefile", "", hashNotice, "all: ;\n"},
		{"makefile with a shebang", "makefile", "#!/usr/bin/make -f\n", hashNotice, "all: ;\n"},
		{"makefile that another one includes", "rules.mk", "", hashNotice, "all: ;\n"},
		{"c", "a.c", "", cssNotice, "//go:build ignore\n\nint main(void) { return 0; }\n"},
		{"c header", "a.h", "", cssNotice, "#pragma once\n"},
		{"c++", "a.cpp", "", slashNotice, "int main() {}\n"},
		{"c++ with the ending cc", "a.cc", "", slashNotice, "int main() {}\n"},
		{"c++ with the ending cxx", "a.cxx", "", slashNotice, "int main() {}\n"},
		{"c++ header", "a.hpp", "", slashNotice, "#pragma once\n"},
		{"c++ header with the ending hh", "a.hh", "", slashNotice, "#pragma once\n"},
		{"c++ header with the ending hxx", "a.hxx", "", slashNotice, "#pragma once\n"},
		{"c sharp", "a.cs", "", slashNotice, "#nullable enable\nusing System;\n"},
		{"windows resource script", "a.rc", "", cssNotice, "1 ICON \"a.ico\"\n"},
		{"assembly for the gnu assembler", "a.S", "", cssNotice, "#include \"a.h\"\n.global main\n"},
		{"assembly for nasm", "a.asm", "", nasmNotice, "[BITS 16]\n"},
		{"graphql", "a.gql", "", hashNotice, "type Query { a: Int }\n"},
		{"graphql with the long ending", "a.graphql", "", hashNotice, "type Query { a: Int }\n"},
		{"openfga", "a.fga", "", hashNotice, "model\n  schema 1.1\n"},
		{"batch", "a.bat", "", batchNotice, "@echo off\n"},
		{"batch with the ending cmd", "a.cmd", "", batchNotice, "remove.exe a\n"},
		{"xml", "a.xml", "", htmlNotice, "<a></a>\n"},
		{"svg with an xml line and entities", "a.svg", "<?xml version=\"1.0\"?>\n", htmlNotice, "<!DOCTYPE svg [ <!ENTITY a \"b\"> ]>\n<svg></svg>\n"},
		{"svg with a doctype", "a.svg", "<?xml version=\"1.0\"?>\n<!DOCTYPE svg PUBLIC \"a\" \"b\">\n", htmlNotice, "<svg></svg>\n"},
		{"script for a gamepad", "a.pad", "", hashNotice, "wait 40\n"},
		{"go module", "go.mod", "", slashNotice, "module example.com/a\n"},
		{"go workspace", "go.work", "", slashNotice, "go 1.26\n"},
		{"environment file", ".env", "", hashNotice, "A=1\n"},
		{"environment file for a target", ".env.production", "", hashNotice, "A=1\n"},
		{"environment file named with a prefix", ".example.env", "", hashNotice, "A=1\n"},
		{"a script for ash named without an ending", "bin/init-k3s", "#!/bin/ash\n", hashNotice, "set -eu\n"},
		{"a service of openrc named without an ending", "init/dns", "#!/sbin/openrc-run\n", hashNotice, "command=/bin/dns\n"},
		{"direnv with a shebang", ".envrc", "#!/usr/bin/env bash\n", hashNotice, "export A=1\n"},
		{"example of an environment file", ".envrc.example", "", hashNotice, "export A=1\n"},
		{"backup of a source file", "server.ts.bak", "", slashNotice, "export {};\n"},
		{"shell settings", ".bashrc", "", hashNotice, "alias a=b\n"},
		{"shell settings in chezmoi", "dot_bashrc", "", hashNotice, "alias a=b\n"},
		{"gitignore", ".gitignore", "", hashNotice, "out/\n"},
		{"ignore list named for a dockerfile", "Dockerfile.dockerignore", "", hashNotice, "out/\n"},
		{"ignore list of a tool", ".openapi-generator-ignore", "", hashNotice, "out/\n"},
		{"gitattributes", ".gitattributes", "", hashNotice, "*.png binary\n"},
		{"python requirements", "requirements-dev.txt", "", hashNotice, "pytest\n"},
		{"hosts file", "etc_hosts", "", hashNotice, "127.0.0.1 localhost\n"},
		{"settings of clang-format", ".clang-format", "", hashNotice, "---\nIndentWidth: 4\n"},
		{"configuration file", "nginx.conf", "", hashNotice, "events {}\n"},
		{"configuration file of quagga", "zebra.conf", "", hashNotice, "! Routes.\nhostname a\n"},
		{"configuration file of openwrt", "config/network", "", hashNotice, "config interface 'loopback'\n\toption device 'lo'\n"},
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
			require.False(t, carriesHeader(lang, []byte(content), testHolder))
			require.Empty(t, foreignMarkOf(lang, []byte(content)))

			updated := insertHeader(lang, []byte(content), testHolder, testYear)
			assert.Equal(t, expected, string(updated))
			assert.True(t, carriesHeader(lang, updated, testHolder))

			withCRLF := []byte(strings.ReplaceAll(content, "\n", "\r\n"))
			updated = insertHeader(lang, withCRLF, testHolder, testYear)
			assert.Equal(t, strings.ReplaceAll(expected, "\n", "\r\n"), string(updated))
			assert.True(t, carriesHeader(lang, updated, testHolder))
		})
	}
}

func TestAFileWithoutACommentSyntaxHasNoLanguage(t *testing.T) {
	for _, path := range []string{
		"README.md", "SKILL.md", "a.json", "a.ndjson", "a.tsv", "a.csv", "a.ipynb",
		"Cargo.lock", "uv.lock", "pnpm-lock.yaml", ".terraform.lock.hcl", "go.sum", "main.go.tmpl", "_helpers.tpl",
		"LICENSE", "notes.txt", "a.patch", "a.mdx", "a.inc", "network",
	} {
		_, ok := languageOf(path, []byte("---\nname: x\n---\n"))
		assert.False(t, ok, path)
	}
}

func TestTheByteOrderMarkStaysTheFirstBytes(t *testing.T) {
	tests := []struct{ path, first, notice, rest string }{
		{"a.css", "", cssNotice, "body {}\n"},
		{"a.ps1", "", hashNotice, "#requires -Version 5.1\nparam([int]$X)\n"},
		{"a.cs", "", slashNotice, "using System;\n"},
		{"a.xml", "<?xml version=\"1.0\"?>\n", htmlNotice, "<assembly></assembly>\n"},
	}

	for _, tt := range tests {
		content := []byte(byteOrderMark + tt.first + tt.rest)
		lang, ok := languageOf(tt.path, content)
		require.True(t, ok, tt.path)

		expected := byteOrderMark + tt.notice + "\n" + tt.rest
		if tt.first != "" {
			expected = byteOrderMark + tt.first + "\n" + tt.notice + "\n" + tt.rest
		}

		updated := insertHeader(lang, content, testHolder, testYear)
		assert.Equal(t, expected, string(updated))
		assert.True(t, carriesHeader(lang, updated, testHolder))
	}
}

func TestATexFileGetsNoNewBlankLineBecauseABlankLineStartsAParagraph(t *testing.T) {
	tests := map[string]string{
		"\\hline\na & b \\\\\n":                         texNotice + "%\n\\hline\na & b \\\\\n",
		"\nText.\n":                                     texNotice + "%\n\nText.\n",
		"%!TEX root = main.tex\n\\section{A}\n":         "%!TEX root = main.tex\n%\n" + texNotice + "%\n\\section{A}\n",
		"%&pdflatex\n% !TeX program = lualatex\nText\n": "%&pdflatex\n% !TeX program = lualatex\n%\n" + texNotice + "%\nText\n",
	}

	for content, expected := range tests {
		lang, ok := languageOf("a.tex", []byte(content))
		require.True(t, ok)

		updated := insertHeader(lang, []byte(content), testHolder, testYear)
		assert.Equal(t, expected, string(updated))
		assert.True(t, carriesHeader(lang, updated, testHolder))
	}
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

func TestAForeignMarkIsFoundInEveryCommentStyle(t *testing.T) {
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
		"a.tf":     "/*\nCopyright 2020 Someone\n*/\n",
		"a.scss":   "// Copyright 2020 Someone\n",
		"a.ps1":    "#Requires -Version 7\n<#\nCopyright 2020 Someone\n#>\nparam()\n",
		"a.h":      "// SPDX-License-Identifier: GPL-2.0\n",
		"a.s":      "@ Copyright 2020 Someone\n",
		"b.s":      "# Copyright 2020 Someone\n",
		"a.asm":    "; Copyright 2020 Someone\n",
		"a.bat":    "REM Copyright 2020 Someone\n@echo off\n",
		"a.cmd":    ":: Copyright 2020 Someone\n@echo off\n",
		"a.tex":    "% Copyright 2020 Someone\n",
		"a.svg":    "<?xml version=\"1.0\"?>\n<!DOCTYPE svg>\n<!-- Copyright 2020 Someone -->\n",
		"a.conf":   "! Copyright 2020 Someone\n",
	}

	for path, content := range tests {
		lang, ok := languageOf(path, []byte(content))
		require.True(t, ok, path)
		assert.False(t, carriesHeader(lang, []byte(content), testHolder), path)
		assert.NotEmpty(t, foreignMarkOf(lang, []byte(content)), path)
	}
}

func TestACopyrightLineInsideAStringIsAForeignMark(t *testing.T) {
	lang, _ := languageOf("a.go", nil)

	assert.NotEmpty(t, foreignMarkOf(lang, []byte("package a\n\nconst a = \"// Copyright 2020 Someone\"\n")))
}

func TestACopyrightLineBelowTheFirstCodeIsAForeignMarkAndNoHeader(t *testing.T) {
	tests := map[string]string{
		"a.go":   "package a\n\n// Copyright 2020 Someone\n",
		"a.py":   "x = 1\n# Copyright 2020 Someone\n",
		"a.html": "<!DOCTYPE html>\n<p></p>\n<!-- Copyright 2020 Someone -->\n",
		"a.css":  "a {}\n/* Copyright 2020 Someone */\n",
	}

	for path, content := range tests {
		lang, _ := languageOf(path, []byte(content))
		assert.False(t, carriesHeader(lang, []byte(content), testHolder), path)
		assert.Equal(t, "Copyright 2020 Someone", foreignMarkOf(lang, []byte(content)), path)
	}
}

func TestAGeneratedFileIsKnownByItsMarkInEveryCommentStyleOrByItsName(t *testing.T) {
	tests := map[string]string{
		"src/lib.rs":                          "// Code generated by hexagonal-rust (forge-dev-codegen). DO NOT EDIT.\n",
		"a.yaml":                              "# Code generated by forge-dev. DO NOT EDIT.\na: 1\n",
		"a.css":                               "/* Code generated by site-gen. DO NOT EDIT. */\n",
		"a.html":                              "<!DOCTYPE html>\n<!-- Code generated by docgen. DO NOT EDIT. Source: a.yaml -->\n",
		"a.sql":                               "-- Code generated by sqlc. DO NOT EDIT.\n",
		"a.go":                                "//go:build linux\n\n// Code generated by bpf2go; DO NOT EDIT.\n",
		"b.go":                                "// Package a talks to the server.\n//\n// Code generated by oapi-codegen. DO NOT EDIT.\npackage a\n",
		"notify.yaml":                         "# Tell the factory that forge moved.\n#\n# Generated by forge-ci from spec.watch.\non: push\n",
		"go.mod":                              "// Generated by forge-factory. DO NOT EDIT. Source: forge-factory.yaml\n\nmodule a\n",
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
