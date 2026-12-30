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
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const mitLicense = "MIT License\n\nCopyright (c) 2020 Someone\n\nPermission is hereby granted.\n"

func git(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.Command("git", append([]string{
		"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
	}, args...)...)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
}

func newRepository(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	git(t, root, "init", "-q")
	for path, content := range files {
		writeFile(t, root, path, content)
	}

	return root
}

func readTree(t *testing.T, root string) map[string]string {
	t.Helper()

	tree := make(map[string]string)
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		require.NoError(t, err)
		if entry.IsDir() && entry.Name() == ".git" {
			return filepath.SkipDir
		}
		if entry.Type().IsRegular() {
			content, err := os.ReadFile(path)
			require.NoError(t, err)
			name, err := filepath.Rel(root, path)
			require.NoError(t, err)
			tree[name] = string(content)
		}
		return nil
	}))

	return tree
}

func add(t *testing.T, root string, exclude ...string) (AddResult, error) {
	t.Helper()
	return AddToRepository(t.Context(), root, testHolder, exclude, nil, testYear)
}

func lint(t *testing.T, root string, exclude ...string) LintResult {
	t.Helper()

	result, err := LintRepository(t.Context(), root, exclude, nil)
	require.NoError(t, err)

	return result
}

func apacheWith(notice string) string {
	return strings.Replace(apacheLicense, "[yyyy] [name of copyright owner]", notice, 1)
}

func TestALintFailureIsRepairedByOneRunAndASecondRunChangesNothing(t *testing.T) {
	licensed := strings.Replace(slashNotice, "2026", "2023", 1) + "\nfn main() {}\n"
	root := newRepository(t, map[string]string{
		"a.go":        "package a\n",
		"b/run.sh":    "#!/bin/sh\r\nset -eu\r\n",
		"licensed.rs": licensed,
	})

	assert.Equal(t, []string{
		"LICENSE is missing. Run: forge build license-headers",
		"a.go has no license header. Run: forge build license-headers",
		"b/run.sh has no license header. Run: forge build license-headers",
	}, lint(t, root).Problems)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, AddResult{
		Licensed: 1, Added: []string{"a.go", "b/run.sh"}, License: "written", LeftOut: Counts{}, UnknownLanguage: Counts{},
	}, result)

	first := readTree(t, root)
	assert.Equal(t, apacheWith("2026 Alexandre Mahdhaoui"), first["LICENSE"])
	assert.Contains(t, first["LICENSE"], "   Copyright 2026 Alexandre Mahdhaoui\n")
	assert.Equal(t, licensed, first["licensed.rs"])
	assert.Equal(t, LintResult{Checked: 4, LeftOut: Counts{}, UnknownLanguage: Counts{}}, lint(t, root))

	result, err = AddToRepository(t.Context(), root, testHolder, nil, nil, testYear+1)
	require.NoError(t, err)
	assert.Equal(t, AddResult{Licensed: 3, License: "kept", LeftOut: Counts{}, UnknownLanguage: Counts{}}, result)
	assert.Equal(t, first, readTree(t, root))
}

func TestTheFileModeStaysTheSame(t *testing.T) {
	root := newRepository(t, map[string]string{"run.sh": "#!/bin/sh\n", "a.go": "package a\n"})
	require.NoError(t, os.Chmod(filepath.Join(root, "run.sh"), 0o755))
	require.NoError(t, os.Chmod(filepath.Join(root, "a.go"), 0o600))

	_, err := add(t, root)
	require.NoError(t, err)

	for path, mode := range map[string]fs.FileMode{"run.sh": 0o755, "a.go": 0o600} {
		info, err := os.Stat(filepath.Join(root, path))
		require.NoError(t, err)
		assert.Equal(t, mode, info.Mode().Perm(), path)
	}
}

func TestThePlaceholderOfTheApacheTextGetsYearAndHolder(t *testing.T) {
	for _, placeholder := range []string{"[yyyy] [name of copyright owner]", "{yyyy} {name of copyright owner}"} {
		root := newRepository(t, map[string]string{"LICENSE": apacheWith(placeholder)})
		assert.Equal(t,
			[]string{"LICENSE still holds the placeholder of the copyright holder. Run: forge build license-headers"},
			lint(t, root).Problems,
		)

		result, err := add(t, root)
		require.NoError(t, err)
		assert.Equal(t, "written", result.License)
		assert.Equal(t, apacheWith("2026 Alexandre Mahdhaoui"), readTree(t, root)["LICENSE"])
		assert.Empty(t, lint(t, root).Problems)
	}
}

func TestACompleteApacheLicenseStaysUntouched(t *testing.T) {
	text := apacheWith("2023 Alexandre Mahdhaoui")
	root := newRepository(t, map[string]string{"LICENSE": text, "a.go": "package a\n"})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, "kept", result.License)
	assert.Equal(t, text, readTree(t, root)["LICENSE"])
}

func TestALicenseUnderAnotherNameIsRefusedByName(t *testing.T) {
	root := newRepository(t, map[string]string{"LICENSE.md": mitLicense, "a.go": "package a\n"})
	before := readTree(t, root)

	_, err := add(t, root)
	require.ErrorContains(t, err, "git mv LICENSE.md LICENSE")
	assert.Equal(t, before, readTree(t, root))
	assert.Contains(t, lint(t, root).Problems[0], "git mv LICENSE.md LICENSE")
}

func TestAnAddendumBesideTheLicenseIsNotAnotherLicense(t *testing.T) {
	root := newRepository(t, map[string]string{"LICENSE-ADDENDUM.md": "# Addendum\n"})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, "written", result.License)
}

func TestALicenseThatGitIgnoresIsRefusedByName(t *testing.T) {
	root := newRepository(t, map[string]string{"LICENSE": mitLicense, ".gitignore": "LICENSE\n"})

	_, err := add(t, root)
	require.ErrorContains(t, err, "git ignores LICENSE")
	_, err = LintRepository(t.Context(), root, nil, nil)
	require.ErrorContains(t, err, "git ignores LICENSE")
}

func TestALicenseThatIsALinkIsRefusedByName(t *testing.T) {
	root := newRepository(t, nil)
	require.NoError(t, os.Symlink("/nowhere", filepath.Join(root, "LICENSE")))

	_, err := add(t, root)
	require.ErrorContains(t, err, filepath.Join(root, "LICENSE")+": the license is not a regular file")
}

func TestAHolderThatCannotStandInACommentIsRefused(t *testing.T) {
	root := newRepository(t, map[string]string{"a.go": "package a\n"})

	for _, holder := range []string{"", "  ", "a\nb", "a */ b", "a -- b", "a }} b"} {
		_, err := AddToRepository(t.Context(), root, holder, nil, nil, testYear)
		require.ErrorContains(t, err, "cannot stand in a comment", holder)
	}
}

func TestADirectoryOutsideAGitRepositoryIsRefused(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))

	_, err := add(t, root)
	require.ErrorContains(t, err, "not a git repository")
	_, err = LintRepository(t.Context(), root, nil, nil)
	require.ErrorContains(t, err, "not a git repository")
}

func TestADirectoryBelowTheRootOfTheRepositoryIsRefused(t *testing.T) {
	root := newRepository(t, map[string]string{"sub/a.go": "package a\n"})

	_, err := add(t, filepath.Join(root, "sub"))
	require.ErrorContains(t, err, "name the root of the repository")
}

func TestAFileInUTF16IsRefusedBeforeAnythingIsWritten(t *testing.T) {
	root := newRepository(t, map[string]string{"a.go": "package a\n", "b.sql": "\xff\xfeS\x00"})
	before := readTree(t, root)

	_, err := add(t, root)
	require.ErrorContains(t, err, "b.sql is UTF-16 text")
	assert.Equal(t, before, readTree(t, root))
	assert.Contains(t, lint(t, root).Problems[2], "b.sql is UTF-16 text")
}

func TestOnlyFilesThatGitTracksOrWouldTrackCount(t *testing.T) {
	root := newRepository(t, map[string]string{
		".gitignore": "out/\n", "out/a.go": "package a\n", "deleted.go": "package a\n",
		"tracked.go": "package a\n", "untracked.go": "package a\n",
	})
	git(t, root, "add", "tracked.go", "deleted.go")
	require.NoError(t, os.Remove(filepath.Join(root, "deleted.go")))
	require.NoError(t, os.Symlink("out/a.go", filepath.Join(root, "link.go")))

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, []string{".gitignore", "tracked.go", "untracked.go"}, result.Added)
	assert.Equal(t, "package a\n", readTree(t, root)["out/a.go"])
}

func TestAnEmptyFileAndABinaryFileAreLeftOut(t *testing.T) {
	root := newRepository(t, map[string]string{
		"empty/__init__.py": "", "blank.py": " \n\n", "mark.py": byteOrderMark, "video.ts": "G\x00\x01",
	})
	before := readTree(t, root)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, Counts{asEmptyOrBinary: 4}, result.LeftOut)

	delete(before, "LICENSE")
	after := readTree(t, root)
	delete(after, "LICENSE")
	assert.Equal(t, before, after)
}

func TestFilesWithoutACommentSyntaxStayAsTheyAre(t *testing.T) {
	files := map[string]string{
		"SKILL.md": "---\nname: x\n---\n# X\n", "a.json": "{}\n", "a.ndjson": "{}\n", "a.tsv": "a\tb\n",
		"a.csv": "a,b\n", "a.ipynb": "{}\n", "main.go.tmpl": "package {{ .Name }}\n", "pnpm-lock.yaml": "a: 1\n",
	}
	root := newRepository(t, files)

	_, err := add(t, root)
	require.NoError(t, err)

	after := readTree(t, root)
	delete(after, "LICENSE")
	assert.Equal(t, files, after)
}

func TestTheDefaultSkipsAreCountedByName(t *testing.T) {
	root := newRepository(t, map[string]string{
		"vendor/x/a.go": "package x\n", "web/node_modules/a.js": "x\n", "target/a.rs": "x\n",
		"testdata/a.yaml": "a: 1\n", "cmd/testdata/b.yaml": "a: 1\n", "testdata/a.json": "{}\n",
		"gen/templates/main.rs": "fn main() {}\n", "zz_generated.go": "package a\n",
	})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)

	linted := lint(t, root)
	assert.Equal(t, 1, linted.Checked)
	assert.Equal(t, result.LeftOut, linted.LeftOut)
	assert.Equal(t,
		"generated files 1, node_modules 1, target 1, templates 1, testdata 3, vendor 1",
		linted.LeftOut.String(),
	)
	assert.Empty(t, linted.UnknownLanguage)
	assert.Equal(t, "nothing", Counts{}.String())
}

func TestEveryFileOfAnUnknownLanguageIsCountedByItsEnding(t *testing.T) {
	root := newRepository(t, map[string]string{
		"LICENSE": apacheWith("2026 Alexandre Mahdhaoui"),
		"a.xyz":   "x\n", "b/C.XYZ": "x\n", "b/d.xyz": "\xff\xfex\x00", "notes": "x\n", ".hidden": "x\n",
		"pnpm-lock.yaml": "a: 1\n", ".terraform.lock.hcl": "x = 1\n", "Cargo.lock": "x = 1\n",
		"icon.png": "\x89PNG\x00", "zz_generated.xyz": "x\n", "testdata/a.xyz": "x\n",
	})
	before := readTree(t, root)

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, before, readTree(t, root))
	assert.Equal(t, Counts{
		".hidden": 1, ".lock": 1, ".terraform.lock.hcl": 1, ".xyz": 3, "notes": 1, "pnpm-lock.yaml": 1,
	}, result.UnknownLanguage)
	assert.Equal(t, []string{
		"no header, unknown language: .hidden",
		"no header, unknown language: .terraform.lock.hcl",
		"no header, unknown language: Cargo.lock",
		"no header, unknown language: a.xyz",
		"no header, unknown language: b/C.XYZ",
		"no header, unknown language: b/d.xyz",
		"no header, unknown language: notes",
		"no header, unknown language: pnpm-lock.yaml",
	}, result.Notes)
	assert.Equal(t, Counts{asEmptyOrBinary: 1, asGenerated: 1, "testdata": 1}, result.LeftOut)

	linted := lint(t, root)
	assert.Empty(t, linted.Problems)
	assert.Equal(t, 1, linted.Checked)
	assert.Equal(t, result.UnknownLanguage, linted.UnknownLanguage)
	assert.Equal(t, result.LeftOut, linted.LeftOut)
	assert.Equal(t, result.Notes, linted.Notes)

	for number := range unknownOnlyCountedFrom - 9 {
		writeFile(t, root, fmt.Sprintf("more/%d.xyz", number), "x\n")
	}
	assert.Len(t, lint(t, root).Notes, unknownOnlyCountedFrom-1)

	writeFile(t, root, "one-more.xyz", "x\n")
	assert.Empty(t, lint(t, root).Notes)
}

func TestTheOutputNamesWhatIsLeftOutForItsContent(t *testing.T) {
	root := newRepository(t, map[string]string{
		"LICENSE": apacheWith("2026 Alexandre Mahdhaoui"), "NOTICE": "Copyright 2020 Someone\n",
		"ported/lib/LICENSE-MIT": mitLicense, "ported/lib/a.go": "package a\n", "ported/lib/b.go": "package a\n",
		"secrets.yml": ansibleVaultMark + "1.1;AES256\n61\n", "foreign.go": "// Copyright 2020 Someone\npackage a\n",
	})

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"NOTICE stands beside LICENSE and names another license or another holder. Add NOTICE to exclude after you checked both files",
		`foreign.go holds the foreign mark "Copyright 2020 Someone" and not the complete Apache header of the holder in LICENSE. ` +
			"A foreign file belongs into exclude. In your own file, write the complete header by hand, or delete the mark and run: forge build license-headers",
		"left out, another license stands in ported/lib/LICENSE-MIT: ported/lib",
		"left out, encrypted by Ansible Vault: secrets.yml",
		"no header, unknown language: NOTICE",
	}, result.Notes)
	assert.Equal(t, Counts{asOwnLicense: 3, asAnsibleVault: 1}, result.LeftOut)

	linted := lint(t, root)
	assert.Equal(t, result.Notes[:2], linted.Problems)
	assert.Equal(t, result.Notes[2:], linted.Notes)
}

func TestAWriteThatFailsNamesWhatIsChangedAndWhatIsNot(t *testing.T) {
	root := t.TempDir()

	err := write(root, []change{
		{"a.go", []byte("a"), 0o644}, {"gone/b.go", []byte("b"), 0o644}, {"c.go", []byte("c"), 0o644}, {"LICENSE", []byte("d"), 0o644},
	})
	require.ErrorContains(t, err, "writing gone/b.go: ")
	require.ErrorContains(t, err, "Changed: a.go. Not changed: gone/b.go, c.go, LICENSE")
	assert.Equal(t, map[string]string{"a.go": "a"}, readTree(t, root))

	require.ErrorContains(t, write(root, []change{{"gone/b.go", nil, 0o644}}), "Changed: nothing. Not changed: gone/b.go")
}

func TestAMakefileGivesTheSameTargetsWithAHeader(t *testing.T) {
	makefile := "#!/usr/bin/make -f\n\n.POSIX:\n.DEFAULT_GOAL := second\ninclude rules.mk\n\n" +
		"first: ## Runs first.\n\t@echo first\n\nsecond: first ## Runs second.\n\t@echo $(NAME) $(MAKEFILE_LIST)\n"
	root := newRepository(t, map[string]string{"Makefile": makefile, "rules.mk": "NAME := second\nthird:\n\t@echo third\n"})

	run := func(args ...string) string {
		cmd := exec.Command("make", append([]string{"--no-print-directory", "-C", root}, args...)...)
		output, err := cmd.CombinedOutput()
		require.NoError(t, err, string(output))
		return string(output)
	}
	before := []string{run(), run("first", "second", "third")}
	require.Equal(t, "first\nsecond Makefile rules.mk\n", before[0])

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Equal(t, []string{"Makefile", "rules.mk"}, result.Added)
	assert.Equal(t, before, []string{run(), run("first", "second", "third")})
}

func TestTheHeaderOfAChartTemplateNeverReachesTheRenderedOutput(t *testing.T) {
	root := newRepository(t, map[string]string{
		"chart/Chart.yaml": "name: x\n", "chart/templates/sub/a.yaml": "kind: {{ .Values.kind }}\n",
	})

	_, err := add(t, root)
	require.NoError(t, err)

	tree := readTree(t, root)
	assert.Equal(t, templateNotice+"\nkind: {{ .Values.kind }}\n", tree["chart/templates/sub/a.yaml"])
	assert.Equal(t, hashNotice+"\nname: x\n", tree["chart/Chart.yaml"])
	assert.Empty(t, lint(t, root).Problems)
}

func TestTheExcludeListMeansTheSameInBothEngines(t *testing.T) {
	files := map[string]string{
		"proto/google/api/http.proto": "x\n", "proto/openfga/a.proto": "x\n", "proto/mine.proto": "x\n",
		"src/menu/input.rs": "x\n", "src/menu/mine.rs": "x\n",
		"tests/upstream_a.rs": "x\n", "tests/deep/upstream_b.rs": "x\n", "tests/mine.rs": "x\n",
	}

	tests := []struct {
		name    string
		exclude []string
		leaves  []string
	}{
		{"a file", []string{"src/menu/input.rs"}, []string{"src/menu/input.rs"}},
		{"a directory", []string{"proto/google"}, []string{"proto/google/api/http.proto"}},
		{"a directory with a slash", []string{"./proto/google/"}, []string{"proto/google/api/http.proto"}},
		{"everything below a directory", []string{"proto/google/**"}, []string{"proto/google/api/http.proto"}},
		{"a wildcard in one directory", []string{"tests/upstream_*.rs"}, []string{"tests/upstream_a.rs"}},
		{"a wildcard in every directory", []string{"tests/**/upstream_?.rs"}, []string{"tests/deep/upstream_b.rs", "tests/upstream_a.rs"}},
		{"several entries", []string{"src/menu/input.rs", "proto/*/**"}, []string{
			"proto/google/api/http.proto", "proto/openfga/a.proto", "src/menu/input.rs",
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := newRepository(t, files)

			result, err := add(t, root, tt.exclude...)
			require.NoError(t, err)
			assert.Equal(t, Counts{byExcludeList: len(tt.leaves)}, result.LeftOut)

			var untouched []string
			for path, content := range readTree(t, root) {
				if content == "x\n" {
					untouched = append(untouched, path)
				}
			}
			assert.ElementsMatch(t, tt.leaves, untouched)

			linted := lint(t, root, tt.exclude...)
			assert.Empty(t, linted.Problems)
			assert.Equal(t, result.LeftOut, linted.LeftOut)
			assert.Len(t, lint(t, root).Problems, len(tt.leaves))
		})
	}
}

func TestAnExcludeEntryThatMatchesNoFileIsRefusedByName(t *testing.T) {
	root := newRepository(t, map[string]string{"a.go": "package a\n"})
	before := readTree(t, root)

	for _, entry := range []string{"gone/**", "a", "", "/a.go", "../a.go"} {
		_, err := add(t, root, "a.go", entry)
		require.ErrorContains(t, err, "matches no file of the repository", entry)
		_, err = LintRepository(t.Context(), root, []string{entry}, nil)
		require.ErrorContains(t, err, "matches no file of the repository", entry)
	}
	assert.Equal(t, before, readTree(t, root))
}

func TestANestedGitRepositoryIsNeverEntered(t *testing.T) {
	root := newRepository(t, map[string]string{
		"reference/foreign/a.go": "package a\n", "empty/b.go": "package b\n", "both/deep/c.go": "package c\n",
	})
	git(t, filepath.Join(root, "reference/foreign"), "init", "-q")
	git(t, filepath.Join(root, "reference/foreign"), "add", ".")
	git(t, filepath.Join(root, "reference/foreign"), "commit", "-qm", "x")
	git(t, filepath.Join(root, "empty"), "init", "-q")
	git(t, root, "add", "both")
	git(t, filepath.Join(root, "both"), "init", "-q")

	result, err := add(t, root)
	require.NoError(t, err)
	assert.Empty(t, result.Added)
	assert.Equal(t, Counts{asNestedGitRepos: 3}, result.LeftOut)

	after := readTree(t, root)
	assert.Equal(t, "package a\n", after["reference/foreign/a.go"])
	assert.Equal(t, "package b\n", after["empty/b.go"])
	assert.Equal(t, "package c\n", after["both/deep/c.go"])
}
