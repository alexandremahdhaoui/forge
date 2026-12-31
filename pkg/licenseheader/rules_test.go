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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newLicensedRepository(t *testing.T, files map[string]string) string {
	t.Helper()

	root := newRepository(t, files)
	if _, ok := files["LICENSE"]; !ok {
		writeFile(t, root, "LICENSE", apacheWith("2026 Alexandre Mahdhaoui"))
	}

	return root
}

func TestTheFullApacheTextOrAnApacheSPDXLineWithTheHolderIsAHeader(t *testing.T) {
	withYear := func(years string) string { return strings.Replace(slashNotice, "2026", years, 1) }

	for name, content := range map[string]string{
		"a.go": slashNotice + "\npackage a\n",
		"b.go": withYear("2019-2024") + "\npackage a\n",
		"c.go": withYear("(c) 2024") + "\npackage a\n",
		"d.go": strings.Replace(slashNotice, "Mahdhaoui", "Mahdhaoui. All rights reserved.", 1) + "\npackage a\n",
		"e.go": strings.Replace(slashNotice, "http://", "https://", 1) + "\npackage a\n",
		"f.go": slashNotice + "// The parser comes from Someone, MIT, see NOTICE\n\npackage a\n",
		"g.go": "// SPDX-License-Identifier: Apache-2.0\n// Copyright 2024 Alexandre Mahdhaoui\npackage a\n",
		"h.go": "// SPDX-FileCopyrightText: 2024 Alexandre Mahdhaoui\n// SPDX-License-Identifier: Apache-2.0\npackage a\n",
		"i.go": "/*\nCopyright 2024 Alexandre Mahdhaoui.\n" + strings.TrimPrefix(noticeLines, "Copyright 2026 Alexandre Mahdhaoui\n") + "\n*/\n\npackage a\n",
		"j.go": slashNotice + "\n//go:build linux\n\npackage a\n",
		"k.s":  "@ SPDX-License-Identifier: Apache-2.0\n@ Copyright 2024 Alexandre Mahdhaoui\n",
		"l.md": "text\n",
	} {
		root := newLicensedRepository(t, map[string]string{name: content})
		assert.Empty(t, lint(t, root).Problems, name)

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added, name)
	}
}

func TestAForeignMarkIsReportedByNameAndTheFileStaysUntouched(t *testing.T) {
	files := map[string]string{
		"a.go":     strings.Replace(slashNotice, "// limitations under the License.\n", "", 1) + "\npackage a\n",
		"b.go":     strings.Replace(slashNotice, testHolder, "Someone", 1) + "\npackage a\n",
		"c.go":     strings.Replace(slashNotice, testHolder, testHolder+" GmbH", 1) + "\npackage a\n",
		"d.go":     strings.Replace(slashNotice, " 2026", "", 1) + "\npackage a\n",
		"e.go":     "// SPDX-License-Identifier: Apache-2.0\npackage a\n",
		"f.go":     "// SPDX-License-Identifier: MIT\n// Copyright 2026 Alexandre Mahdhaoui\npackage a\n",
		"g.go":     "// Copyright 2026 Alexandre Mahdhaoui. All rights reserved.\npackage a\n",
		"h.go":     "// Copyright The Kubernetes Authors.\npackage a\n",
		"i.rs":     "// Ported from Someone/Menu (MIT License).\nfn main() {}\n",
		"j.js":     "/*! jQuery v2.0.0 | (c) 2005, 2013 jQuery Foundation, Inc. | jquery.org/license\n*/\n(function(){})\n",
		"k.js":     "/* @license React */\n",
		"l.css":    "/*!\n * Font Awesome\n * License - https://fontawesome.com/license/free\n */\n.a{}\n",
		"m.py":     "\"\"\"Tool.\n\nLicensed under the terms of the MIT\nlicense.\n\"\"\"\n",
		"n.c":      "/* This program is free software; you can redistribute it. */\nint a;\n",
		"o.sql":    "-- © 2020 Someone\nSELECT 1;\n",
		"p/a.toml": "# Permission is hereby granted, free of charge, to any person\n",
	}

	for path, content := range files {
		root := newLicensedRepository(t, map[string]string{path: content, "own.go": slashNotice + "\npackage a\n"})

		problems := lint(t, root).Problems
		require.Len(t, problems, 1, path)
		assert.Contains(t, problems[0], path+" holds the foreign mark ")
		assert.Contains(t, problems[0], "exclude")
		assert.Empty(t, lint(t, root, path).Problems, path)

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added, path)
		assert.Equal(t, content, readTree(t, root)[path])
	}
}

func TestAnyWordAboutALicenseAboveTheCodeIsAForeignMark(t *testing.T) {
	for _, comment := range []string{
		"This Source Code Form is subject to the terms of the Mozilla Public\nLicense, v. 2.0. If a copy of the MPL was not distributed with this\nfile, You can obtain one at http://mozilla.org/MPL/2.0/.",
		"GNU General Public License v3.0+ (see COPYING or https://www.gnu.org/licenses/gpl-3.0.txt)",
		"Use of this source code is governed by a BSD-style\nlicense that can be found in the LICENSE file.",
		"Copyright IBM Corp. 2020",
		"jQuery v3.5.1 | jquery.org/license",
		"Select2 4.0.13 | https://github.com/select2/select2/blob/master/LICENSE.md",
		"Placed in the Public Domain by Someone.",
		"Written by Someone and released into the public\ndomain.",
		"Someone GmbH 2020, all rights reserved.",
		"Someone GmbH 2020. All Rights\nReserved.",
		"This text is copyleft.",
		"This file is released under a licence of our own.",
		"See copyright notice in string constant below.",
		"(c) Someone",
	} {
		content := "// " + strings.ReplaceAll(comment, "\n", "\n// ") + "\npackage a\n"
		root := newLicensedRepository(t, map[string]string{"a.go": content})

		problems := lint(t, root).Problems
		require.Len(t, problems, 1, comment)
		assert.Contains(t, problems[0], "a.go holds the foreign mark ", comment)

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added, comment)
	}
}

func TestAGrantBelowTheFirstCodeIsAForeignMark(t *testing.T) {
	for path, content := range map[string]string{
		"a.go":  "package a\n\n// The code in this file is derived from syscall_unix.go,\n// licensed under the MIT license.\n\nvar a int\n",
		"b.go":  "package a\n\n// Permission is hereby granted, free of charge, to any person\n",
		"c.h":   "#ifndef A\n/*\n** The author disclaims copyright to this source code.\n*/\n#endif\n",
		"d.js":  "\"use strict\";\n/*\nThis document is licensed under CC0.\n*/\n",
		"e.cmd": "<# : batch portion\n@REM Licensed to the Apache Software Foundation (ASF) under one\n",
	} {
		root := newLicensedRepository(t, map[string]string{path: content})

		require.Len(t, lint(t, root).Problems, 1, path)
		assert.Contains(t, lint(t, root).Problems[0], path+" holds the foreign mark ")

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added, path)
	}
}

func TestAForeignMarkBelowTheHeaderOfTheHolderIsANoteAndNoProblem(t *testing.T) {
	rewrapped := strings.ReplaceAll(slashNotice, "you may not use this file except in compliance with the License.\n//", "you may not use this file except in compliance with the License.")
	files := map[string]string{
		"noted1.go":   slashNotice + "// The parser: Copyright (c) 2020 Someone, MIT, see NOTICE\n\npackage a\n",
		"noted2.go":   slashNotice + "\npackage a\n\n/*\nReleased under the MIT license\n*/\n",
		"noted3.c":    "/*\n * Copyright 2026 " + testHolder + "\n * SPDX-License-Identifier: Apache-2.0\n */\nint a;\n/* GPLv2 */\n",
		"silent1.go":  slashNotice + "\npackage a\n\n// An ordinary comment.\n",
		"silent2.c":   "/* Copyright 2026 " + testHolder + "\n * SPDX-License-Identifier: Apache-2.0 */\nint a;\nint license;\n",
		"silent3.go":  strings.ReplaceAll(slashNotice, "http://", "https://") + "\npackage a\n",
		"silent4.go":  rewrapped + "\npackage a\n",
		"silent5.xml": "<!-- Copyright 2026 " + testHolder + "\n  SPDX-License-Identifier: Apache-2.0 -->\n<license/>\n",
	}
	root := newLicensedRepository(t, files)
	notes := []string{
		`noted1.go has the header, but below the header stands the foreign mark "The parser: Copyright (c) 2020 Someone, MIT, see NOTICE"`,
		`noted2.go has the header, but below the header stands the foreign mark "Released under the MIT license"`,
		`noted3.c has the header, but below the header stands the foreign mark "GPLv2"`,
	}

	linted := lint(t, root)
	assert.Empty(t, linted.Problems)
	assert.Equal(t, notes, linted.Notes)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
	assert.Equal(t, notes, result.Notes)
}

func TestTheWholeFileGetsTheSameCheckForForeignMarks(t *testing.T) {
	block := func(open, text, end string) string { return open + "\n" + text + "\n" + end + "\n" }

	for path, content := range map[string]string{
		"block.c":         "#ifndef A\n" + block("/*", "Copyright (c) 2020 Someone", "*/") + "#endif\n",
		"docstring.py":    "x = 1\n\ndef f():\n    \"\"\"Tool.\n\n    Copyright 2020 Someone\n    \"\"\"\n",
		"block.lua":       "local a = 1\n" + block("--[[", "Released under the MIT license", "]]"),
		"trailing.go":     "package a\n\nvar a = 1 // Copyright 2020 Someone\n",
		"trailing2.go":    "package a\n\nvar a = 1 // from a project under the MIT license\n",
		"string.py":       "__copyright__ = \"Copyright 2011 Someone\"\n",
		"footer.html":     "<p>text</p>\n<footer>&copy; Someone</footer>\n",
		"footer2.html":    "<p>text</p>\n<footer>&#169; Someone</footer>\n",
		"footer3.html":    "<p>text</p>\n<footer>2023 © Someone</footer>\n",
		"protocol.xml":    "<protocol>\n  <copyright>\n    Copyright © 2008 Someone\n  </copyright>\n</protocol>\n",
		"mpl.go":          "package a\n\n// This Source Code Form is subject to the terms of the Mozilla Public\n// License, v. 2.0.\n",
		"bsd.go":          "package a\n\n// Use of this source code is governed by a BSD-style\n// license that can be found in the LICENSE file.\n",
		"gpl.sh":          "set -eu\n# GNU General Public License\n",
		"spdx.rs":         "mod a;\n// SPDX-License-Identifier: GPL-2.0\n",
		"text.rs":         "mod a;\n// SPDX-FileCopyrightText: Someone\n",
		"ibm.sql":         "SELECT 1;\n-- Copyright IBM Corp. 2020\n",
		"redistribute.go": "package a\n\n// Redistribution and use in source and binary forms are permitted.\n",
		"microsoft.cmd":   "@echo off\nrem Copyright Microsoft\n",
		"domain.js":       "let a = 1;\n/* Released into the public\n   domain. */\n",
		"minified.js":     "(function(){})();/*! foo.js | example.org/license */\n",
		"name1.go":        "// This code is GPLv2.\npackage a\n",
		"name2.go":        "// MIT/X11\npackage a\n",
		"name3.go":        "// Dual MIT/Apache-2.0\npackage a\n",
		"name4.css":       "/* Bootstrap, MIT */\na {}\n",
		"name5.go":        "package a\n\n// Taken from foo, LGPL-2.1.\n",
		"holder.go":       "// SPDX-FileCopyrightText: 2024 Someone\n// SPDX-License-Identifier: Apache-2.0\npackage a\n",
	} {
		root := newLicensedRepository(t, map[string]string{path: content})

		problems := lint(t, root).Problems
		require.Len(t, problems, 1, path)
		assert.Contains(t, problems[0], path+" holds the foreign mark ")

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added, path)
	}
}

func TestCodeThatOnlyNamesALicenseIsNoForeignMark(t *testing.T) {
	files := map[string]string{
		"Cargo.toml":     "[package]\nlicense = \"Apache-2.0\"\n",
		"redocly.yaml":   "rules:\n  info-license: off\n",
		"a.go":           "package a\n\nvar pattern = \"src/*.go\"\n\nfunc licenseOf() string { return \"MIT\" }\n",
		"b.py":           "x = f\"\"\"text\"\"\"\nlicense_name = \"none\"\n",
		"c.sh":           "echo \"${a#b}\" https://example.org\nlicense=1\n",
		"d.go":           "package a\n\n// The words EXIT and SUBMIT name no terms.\n",
		"e/openapi.yaml": "info:\n  license:\n    name: Apache 2.0\n",
	}
	root := newLicensedRepository(t, files)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Len(t, result.Added, len(files))
	assert.Empty(t, lint(t, root).Problems)
}

func TestAnEmptyLicenseFileIsAProblemAndItsDirectoryIsStillChecked(t *testing.T) {
	for _, text := range []string{"", " \n\t\n", byteOrderMark} {
		root := newLicensedRepository(t, map[string]string{"src/LICENSE": text, "src/a.go": "package a\n"})

		assert.Equal(t, []string{
			"src/LICENSE is empty. Write the text of the license or delete the file",
			"src/a.go has no license header. Run: forge build license-headers",
		}, lint(t, root).Problems)

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Equal(t, []string{"src/a.go"}, result.Added)
		assert.Equal(t, []string{"src/LICENSE is empty. Write the text of the license or delete the file"}, lint(t, root).Problems)
		assert.Contains(t, result.Notes, "src/LICENSE is empty. Write the text of the license or delete the file")
	}
}

func TestAnExcludeListThatLeavesNoSourceFileIsRefused(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"a.go": "package a\n", "src/b.go": "package b\n", "src/zz_generated.c.go": "package b\n", "README.md": "text\n",
	})

	for _, exclude := range [][]string{{"**/*.*"}, {"**/*.go"}, {"*.go", "src"}, {"a.go", "src/b.go"}} {
		_, err := LintRepository(t.Context(), root, exclude, nil)
		require.ErrorContains(t, err, "the exclude list leaves no source file to check", exclude)
		_, err = add(t, root, exclude...)
		require.ErrorContains(t, err, "the exclude list leaves no source file to check", exclude)
	}

	assert.Len(t, lint(t, root, "src").Problems, 1)

	writeFile(t, root, ".gitignore", hashNotice+"\nout/\n")
	_, err := LintRepository(t.Context(), root, []string{"**/*.go"}, nil)
	require.ErrorContains(t, err, "the exclude list leaves no source file to check")

	ignoreListOnly := newLicensedRepository(t, map[string]string{"README.md": "text\n", ".gitignore": "out/\n"})
	assert.Empty(t, lint(t, ignoreListOnly, ".gitignore").Problems)

	program := newLicensedRepository(t, map[string]string{"README.md": "text\n", "deploy.ignore": "#!/bin/sh\nset -eu\n"})
	_, err = LintRepository(t.Context(), program, []string{"*.ignore"}, nil)
	require.ErrorContains(t, err, "the exclude list leaves no source file to check")

	documents := newLicensedRepository(t, map[string]string{"README.md": "text\n", "vendor/a.go": "package a\n"})
	assert.Empty(t, lint(t, documents, "README.md", "vendor").Problems)
}

func TestASentenceWithAWordAboutALicenseIsAForeignMarkAndNoHeader(t *testing.T) {
	files := map[string]string{
		"a.go": "// Copyright checks live in this package.\npackage a\n",
		"b.go": "// See https://example.com/license for the copyright of the data.\npackage a\n",
		"c.py": "\"\"\"Finds each file that is Licensed under a wrong name.\"\"\"\n",
	}
	root := newLicensedRepository(t, files)

	assert.Len(t, lint(t, root).Problems, len(files))
	for _, problem := range lint(t, root).Problems {
		assert.Contains(t, problem, " holds the foreign mark ")
	}

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
}

func TestAnOrdinaryCommentIsNeitherAHeaderNorAForeignMarkNorAGeneratedMark(t *testing.T) {
	files := map[string]string{
		"d.go":   "// DO NOT EDIT\npackage a\n",
		"e.go":   "// Generated by hand.\npackage a\n",
		"f.go":   "// Code generated by hand, please edit.\npackage a\n",
		"g.yaml": "# This manifest was generated by a tool. DO NOT EDIT.\na: 1\n",
	}
	root := newLicensedRepository(t, files)

	assert.Len(t, lint(t, root).Problems, len(files))
	for _, problem := range lint(t, root).Problems {
		assert.Contains(t, problem, "has no license header")
	}

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Len(t, result.Added, len(files))
	assert.Empty(t, lint(t, root).Problems)
}

func TestOnlyTheExactApacheTextWithOneFreeCopyrightLineIsALicense(t *testing.T) {
	apache := apacheWith("2026 Alexandre Mahdhaoui")
	withoutAppendix, _, _ := strings.Cut(apacheLicense, "APPENDIX")

	for name, text := range map[string]string{
		"one line":                   "Copyright 2026 Alexandre Mahdhaoui\n",
		"a stub":                     "Apache License\nVersion 2.0, January 2004\nCopyright 2026 Alexandre Mahdhaoui\n",
		"an appended license":        apache + mitLicense,
		"a changed word":             strings.Replace(apache, "perpetual", "temporary", 1),
		"two holders":                apacheWith("2026 Alexandre Mahdhaoui\n   Copyright 2020 Someone"),
		"no appendix":                withoutAppendix,
		"the MIT License":            mitLicense,
		"nothing":                    "",
		"the notice without holder ": strings.Replace(apacheLicense, "   Copyright [yyyy] [name of copyright owner]\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			root := newRepository(t, map[string]string{"LICENSE": text, "a.go": "package a\n"})
			before := readTree(t, root)

			problems := lint(t, root).Problems
			require.NotEmpty(t, problems)
			assert.Contains(t, problems[0], "LICENSE is not the text of the Apache License 2.0")

			_, err := add(t, root)
			require.ErrorContains(t, err, "LICENSE is not the text of the Apache License 2.0")
			assert.Equal(t, before, readTree(t, root))
		})
	}

	for _, notice := range []string{"2023 Alexandre Mahdhaoui", "(c) 2019-2024 Alexandre Mahdhaoui.", "© 2026 Alexandre Mahdhaoui. All rights reserved."} {
		root := newRepository(t, map[string]string{"LICENSE": strings.ReplaceAll(apacheWith(notice), "\n", "\r\n"), "a.go": slashNotice})
		assert.Empty(t, lint(t, root).Problems, notice)
	}
}

func TestAHolderThatDiffersFromTheLicenseIsRefused(t *testing.T) {
	root := newRepository(t, map[string]string{"LICENSE": apacheWith("2020 Someone"), "a.go": "package a\n", "b.go": slashNotice})
	before := readTree(t, root)

	_, err := add(t, root)
	require.ErrorContains(t, err, `LICENSE names the holder "Someone"`)
	assert.Equal(t, before, readTree(t, root))
	assert.Contains(t, strings.Join(lint(t, root).Problems, "\n"), "b.go holds the foreign mark ")
}

func TestAnExcludeEntryThatMatchesEveryFileIsRefused(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{"a.go": "package a\n", "b/c.go": "package c\n"})

	for _, entry := range []string{"**", "*", "./**", "**/*", "?*"} {
		_, err := LintRepository(t.Context(), root, []string{entry}, nil)
		require.ErrorContains(t, err, "matches every file of the repository", entry)
		_, err = add(t, root, entry)
		require.ErrorContains(t, err, "matches every file of the repository", entry)
	}
}

func TestAFileWithoutAClearEndingGetsNoHeaderWhenItsContentIsData(t *testing.T) {
	files := map[string]string{
		".env.json": "{\"a\": 1}\n", "a.conf": "{\n  \"a\": [1]\n}\n", "b.conf": "[{\"a\": 1}]\n",
		"fonts.conf": "<?xml version=\"1.0\"?>\n<fontconfig></fontconfig>\n", "c.conf": "<a><b/></a>\n",
		"a.xml.tmpl": "<?xml version=\"1.0\"?>\n<a>{{ .B }}</a>\n", "a.txt": "<?xml version=\"1.0\"?>\n<a/>\n",
		"a.expected": "<?xml version=\"1.0\"?>\n<a/>\n", "setup.manifest": "<?xml version=\"1.0\"?>\n<a/>\n",
		"Dockerfile.json": "{}\n", "Dockerfile.tmpl": "FROM {{ .Image }}\n",
	}
	root := newLicensedRepository(t, files)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
	assert.Empty(t, lint(t, root).Problems)

	root = newLicensedRepository(t, map[string]string{
		"httpd.conf": "<VirtualHost *:80>\n</VirtualHost>\n", "sections.conf": "[main]\na = 1\n", ".env.local": "A=1\n",
	})
	result, err = add(t, root)
	require.NoError(t, err)
	assert.Equal(t, []string{".env.local", "httpd.conf", "sections.conf"}, result.Added)
}

func TestADirectoryWithItsOwnLicenseIsLeftOut(t *testing.T) {
	for _, name := range []string{"LICENSE", "LICENSE-MIT", "LICENSE.md", "licence.txt", "COPYING", "COPYING.LESSER", "UNLICENSE", "NOTICE"} {
		root := newLicensedRepository(t, map[string]string{
			"ported/lib/" + name: mitLicense, "ported/lib/src/a.go": "package a\n", "ported/b.go": "package b\n",
		})

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Equal(t, []string{"ported/b.go"}, result.Added, name)
		assert.Empty(t, lint(t, root).Problems, name)
	}

	for _, license := range []string{apacheWith("2020 Someone"), apacheLicense} {
		root := newLicensedRepository(t, map[string]string{"ported/LICENSE": license, "ported/a.go": "package a\n"})

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Empty(t, result.Added)
	}
}

func TestADirectoryWithTheLicenseOfTheRepositoryIsNotLeftOut(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"lib/LICENSE": apacheWith("2024 Alexandre Mahdhaoui"), "lib/NOTICE": "Copyright 2024 Alexandre Mahdhaoui\n", "lib/a.go": "package a\n",
	})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, []string{"lib/a.go"}, result.Added)
}

func TestAnExcludedLicenseFileNoLongerLeavesItsDirectoryOut(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"nvim/LICENSE.md": mitLicense, "nvim/init.lua": "return {}\n", "nvim/own.lua": "return {}\n",
	})

	result, err := AddToRepository(t.Context(), root, testHolder, []string{"nvim/LICENSE.md", "nvim/init.lua"}, nil, testYear)
	require.NoError(t, err)
	assert.Equal(t, []string{"nvim/own.lua"}, result.Added)
	assert.Empty(t, lint(t, root, "nvim/LICENSE.md", "nvim/init.lua").Problems)
}

func TestAnotherLicenseBesideTheLicenseIsReportedByName(t *testing.T) {
	for _, name := range []string{"LICENSE-MIT", "LICENSE.md", "COPYING", "UNLICENSE", "NOTICE"} {
		root := newLicensedRepository(t, map[string]string{name: mitLicense})

		problems := lint(t, root).Problems
		require.Len(t, problems, 1, name)
		assert.Contains(t, problems[0], name+" stands beside LICENSE")
		assert.Empty(t, lint(t, root, name).Problems, name)
	}

	for _, name := range []string{"LICENSE-MIT", "COPYING", "UNLICENSE"} {
		root := newRepository(t, map[string]string{name: mitLicense, "a.go": "package a\n"})
		before := readTree(t, root)

		_, err := add(t, root)
		require.ErrorContains(t, err, "the license stands in "+name)
		assert.Equal(t, before, readTree(t, root))
	}
}

func TestAChartTemplateWithoutATemplateActionStaysPlainYAML(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"chart/Chart.yaml":              hashNotice,
		"chart/templates/crds/crd.yaml": "---\nkind: CustomResourceDefinition\n",
		"chart/templates/a.yaml":        "kind: {{ .Values.kind }}\n",
	})

	_, err := add(t, root)
	require.NoError(t, err)

	tree := readTree(t, root)
	assert.Equal(t, hashNotice+"\n---\nkind: CustomResourceDefinition\n", tree["chart/templates/crds/crd.yaml"])
	assert.Equal(t, templateNotice+"\nkind: {{ .Values.kind }}\n", tree["chart/templates/a.yaml"])
}

func TestAHeaderBelowATemplateLineIsAHeader(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"chart/Chart.yaml":       hashNotice,
		"chart/templates/a.yaml": "{{- if .Values.on }}\n{{- $a := 1 }}\n" + hashNotice + "kind: A\n{{- end }}\n",
		"b.yaml":                 "{{- if .Values.on }}\n" + hashNotice + "kind: A\n{{- end }}\n",
	})

	assert.Empty(t, lint(t, root).Problems)
	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
}

func TestAFileThatNobodyCanWriteStopsTheRunBeforeTheFirstChange(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes to every file")
	}

	root := newRepository(t, map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	require.NoError(t, os.Chmod(filepath.Join(root, "b.go"), 0o400))
	before := readTree(t, root)

	_, err := add(t, root)
	require.ErrorContains(t, err, "b.go")
	assert.Equal(t, before, readTree(t, root))

	require.NoError(t, os.Remove(filepath.Join(root, "b.go")))
	require.NoError(t, os.Chmod(root, 0o500))
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })

	_, err = add(t, root)
	require.ErrorContains(t, err, "LICENSE")
	assert.Equal(t, "package a\n", readTree(t, root)["a.go"])
}

func TestAHeaderAboveTheLineThatStaysFirstIsAHeader(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{
		"a.go":       slashNotice + "\n//go:build unit\n\npackage a\n",
		"b.sh":       hashNotice + "\n#compdef tool\n",
		"Dockerfile": hashNotice + "\n# check=skip=JSONArgsRecommended\nFROM scratch\n",
	})

	assert.Empty(t, lint(t, root).Problems)
	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
}

func TestALineThatAToolReadsFirstStaysFirst(t *testing.T) {
	tests := []struct{ path, first, notice, rest string }{
		{"a.yaml", "## template: jinja\n#cloud-config\n", hashNotice, "users: []\n"},
		{"b.yaml", "## template:jinja\n", hashNotice, "users: []\n"},
		{"c.yaml", "#cloud-boothook\n", hashNotice, "a: 1\n"},
		{"d.sh", "#cloud-boothook\n", hashNotice, "set -eu\n"},
		{"e.sh", "## template: jinja\n#!/bin/sh\n", hashNotice, "set -eu\n"},
		{"f.yaml", "# yamllint disable-file\n", hashNotice, "a: 1\n"},
		{"g.yaml", "# yamllint disable rule:line-length\n", hashNotice, "---\na: 1\n"},
		{"h.py", "# ---\n# jupyter:\n#   jupytext:\n#     formats: ipynb,py\n# ---\n", hashNotice, "# %%\nx = 1\n"},
		{"i.test.ts", "/**\n * @jest-environment jsdom\n */\n", slashNotice, "test(\"a\", () => {});\n"},
		{"j.test.js", "/** @jest-environment node */\n", slashNotice, "test(\"a\", () => {});\n"},
		{"k.zsh", "#compdef tool\n", hashNotice, "_tool() {}\n"},
		{"l.zsh", "#autoload\n", hashNotice, "_tool() {}\n"},
		{"Dockerfile", "# check=skip=JSONArgsRecommended\n", hashNotice, "FROM scratch\n"},
	}

	for _, tt := range tests {
		root := newLicensedRepository(t, map[string]string{tt.path: tt.first + tt.rest})

		_, err := add(t, root)
		require.NoError(t, err)
		assert.Equal(t, tt.first+"\n"+tt.notice+"\n"+tt.rest, readTree(t, root)[tt.path])
		assert.Empty(t, lint(t, root).Problems, tt.path)
	}

	root := newLicensedRepository(t, map[string]string{"a.test.ts": "/** Adds numbers. */\nexport {};\n"})
	_, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, slashNotice+"\n/** Adds numbers. */\nexport {};\n", readTree(t, root)["a.test.ts"])
}

func TestAFileOfAnsibleVaultIsLeftOut(t *testing.T) {
	root := newLicensedRepository(t, map[string]string{"secrets.yml": "$ANSIBLE_VAULT;1.1;AES256\n6162\n"})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
	assert.Empty(t, lint(t, root).Problems)
}
