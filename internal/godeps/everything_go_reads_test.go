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

package godeps

import (
	"go/build"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const requiresTheLibrary = "module example.com/app\n\ngo 1.24\n\nrequire example.com/lib v0.0.0\n"

func plantProgram(t *testing.T, more map[string]string) string {
	t.Helper()
	t.Setenv("GOWORK", "")

	root := t.TempDir()
	for name, content := range map[string]string{
		"app/go.mod":                        requiresTheLibrary + "\nreplace example.com/lib => ../replaced\n",
		"app/main.go":                       "package main\n\nimport (\n\t_ \"example.com/app/pages\"\n\t_ \"example.com/lib/sub\"\n)\n\nfunc main() {}\n",
		"app/pages/pages.go":                "package pages\n\nimport \"embed\"\n\n//go:embed *.html \"with space/*/deep.txt\" all:static\nvar files embed.FS\n",
		"app/pages/fast_amd64.s":            "TEXT x(SB), 4, $0\n",
		"app/pages/index.html":              "index",
		"app/pages/notes.md":                "notes",
		"app/pages/static/a/b.css":          "b",
		"app/pages/with space/one/deep.txt": "one",
		"replaced/go.mod":                   "module example.com/lib\n",
		"replaced/lib.go":                   "package lib\n",
		"replaced/sub/sub.go":               "package sub\n",
		"workspace/go.mod":                  "module example.com/lib\n",
		"workspace/sub/sub.go":              "package sub\n",
	} {
		writeBoundaryFixture(t, root, name, content)
	}

	for name, content := range more {
		writeBoundaryFixture(t, root, name, content)
	}

	return root
}

func recordOf(t *testing.T, root string) []mcptypes.Dependency {
	t.Helper()

	return recordWith(t, root, nil)
}

func recordWith(t *testing.T, root string, settings map[string]any) []mcptypes.Dependency {
	t.Helper()

	output, err := DetectDependencies(mcptypes.DetectDependenciesInput{FilePath: filepath.Join(root, "app", "main.go"), FuncName: "main", Spec: settings})
	require.NoError(t, err)

	return output.Dependencies
}

func isFresh(t *testing.T, record []mcptypes.Dependency) bool {
	t.Helper()

	for _, dependency := range record {
		fresh, err := forge.ArtifactDependency(dependency).IsFresh()
		if err != nil || !fresh {
			return false
		}
	}

	return true
}

func TestTheRecordOfAProgramSeesEachChangeOfWhatGoReads(t *testing.T) {
	workspace := map[string]string{"go.work": "go 1.24\n\nuse ./app\nuse ./workspace\n"}

	for name, change := range map[string]struct {
		before     map[string]string
		written    map[string]string
		deleted    string
		staysFresh bool
	}{
		"nothing changed":                           {staysFresh: true},
		"nothing changed in a workspace":            {before: workspace, staysFresh: true},
		"a file that go does not read":              {written: map[string]string{"app/pages/notes.md": "other", "app/pages/more.md": "new", "app/build/bin/app": "new"}, staysFresh: true},
		"a lock file of an editor":                  {written: map[string]string{"app/.#main.go": "new"}, staysFresh: true},
		"a new file in the package main":            {written: map[string]string{"app/new.go": "package main\n"}},
		"a new file in an imported package":         {written: map[string]string{"app/pages/new.go": "package pages\n"}},
		"a new profile for the compiler":            {written: map[string]string{"app/default.pgo": "profile"}},
		"an edited profile for the compiler":        {before: map[string]string{"app/default.pgo": "profile"}, written: map[string]string{"app/default.pgo": "other"}},
		"a deleted file":                            {before: map[string]string{"app/pages/old.go": "package pages\n"}, deleted: "app/pages/old.go"},
		"a build tag that now fits":                 {before: map[string]string{"app/tag.go": "//go:build never\n\npackage main\n"}, written: map[string]string{"app/tag.go": "//go:build !never\n\npackage main\n"}},
		"an edited assembler file":                  {written: map[string]string{"app/pages/fast_amd64.s": "TEXT y(SB), 4, $0\n"}},
		"an edited embedded file":                   {written: map[string]string{"app/pages/index.html": "other"}},
		"a new embedded file":                       {written: map[string]string{"app/pages/new.html": "new"}},
		"a new directory for an embed pattern":      {written: map[string]string{"app/pages/with space/two/deep.txt": "two"}},
		"a new file deep in an embedded directory":  {written: map[string]string{"app/pages/static/a/new/c.css": "c"}},
		"an edited file in an embedded directory":   {written: map[string]string{"app/pages/static/a/b.css": "other"}},
		"a deleted embedded file":                   {before: map[string]string{"app/pages/old.html": "old"}, deleted: "app/pages/old.html"},
		"an edited package below a replaced module": {written: map[string]string{"replaced/sub/sub.go": "package sub\n\nconst X = 1\n"}},
		"a new go.work beside go.mod":               {written: map[string]string{"app/go.work": "go 1.24\n\nuse .\n"}},
		"a new go.work above the repository":        {written: workspace},
		"a deleted go.work":                         {before: workspace, deleted: "go.work"},
		"a new module in go.work":                   {before: map[string]string{"go.work": "go 1.24\n\nuse ./app\n"}, written: workspace},
		"an edited package of a workspace module":   {before: workspace, written: map[string]string{"workspace/sub/sub.go": "package sub\n\nconst X = 1\n"}},
		"a new file in a workspace module":          {before: workspace, written: map[string]string{"workspace/sub/new.go": "package sub\n"}},
		"an edited go.mod of a workspace module":    {before: workspace, written: map[string]string{"workspace/go.mod": "module example.com/lib\n\ngo 1.24\n"}},
		"a module that a workspace module replaces": {before: workspace, written: map[string]string{"replaced/sub/sub.go": "package sub\n\nconst X = 1\n"}, staysFresh: true},
	} {
		t.Run(name, func(t *testing.T) {
			root := plantProgram(t, change.before)
			record := recordOf(t, root)

			for file, content := range change.written {
				writeBoundaryFixture(t, root, file, content)
			}

			if change.deleted != "" {
				require.NoError(t, os.Remove(filepath.Join(root, change.deleted)))
			}

			require.Equal(t, change.staysFresh, isFresh(t, record))
		})
	}
}

const otherSub = "package sub\n\nconst X = 1\n"

func TestAProgramWithoutAWorkspaceIgnoresTheGoWorkAboveIt(t *testing.T) {
	for name, record := range map[string]func(t *testing.T, root string) []mcptypes.Dependency{
		"GOWORK in the shell": func(t *testing.T, root string) []mcptypes.Dependency {
			t.Setenv("GOWORK", "off")

			return recordOf(t, root)
		},
		"GOWORK in the build entry": func(t *testing.T, root string) []mcptypes.Dependency {
			return recordWith(t, root, map[string]any{"env": map[string]string{"GOWORK": "off"}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := plantProgram(t, map[string]string{"go.work": "go 1.24\n\nuse ./app\nuse ./workspace\n"})
			recorded := record(t, root)

			writeBoundaryFixture(t, root, "go.work", "go 1.24\n")
			writeBoundaryFixture(t, root, "workspace/sub/sub.go", otherSub)
			require.True(t, isFresh(t, recorded))

			writeBoundaryFixture(t, root, "replaced/sub/sub.go", otherSub)
			require.False(t, isFresh(t, recorded))
		})
	}
}

func TestTheGoWorkThatTheShellNamesIsRecorded(t *testing.T) {
	workspace := "go 1.24\n\nuse ../app\nuse ../workspace\n"

	for changed, content := range map[string]string{"named/go.work": workspace + "use ../other\n", "workspace/sub/sub.go": otherSub} {
		root := plantProgram(t, map[string]string{"named/go.work": workspace})
		t.Setenv("GOWORK", filepath.Join(root, "named", "go.work"))

		record := recordOf(t, root)
		require.True(t, isFresh(t, record))

		writeBoundaryFixture(t, root, changed, content)
		require.False(t, isFresh(t, record), changed)
	}
}

func TestAReplaceLineOfGoWorkWinsOverTheOneOfGoMod(t *testing.T) {
	root := plantProgram(t, map[string]string{"go.work": "go 1.24\n\nuse ./app\n\nreplace example.com/lib => ./workspace\n"})
	record := recordOf(t, root)

	writeBoundaryFixture(t, root, "replaced/sub/sub.go", otherSub)
	require.True(t, isFresh(t, record))

	writeBoundaryFixture(t, root, "workspace/sub/sub.go", otherSub)
	require.False(t, isFresh(t, record))
}

func TestTheLongestModuleNameHoldsAPackage(t *testing.T) {
	root := plantProgram(t, map[string]string{
		"app/go.mod":     requiresTheLibrary + "require example.com/lib/sub v0.0.0\n\nreplace example.com/lib => ../replaced\n\nreplace example.com/lib/sub => ../nested\n",
		"nested/go.mod":  "module example.com/lib/sub\n",
		"nested/sub.go":  "package sub\n",
		"other/other.go": "package other\n",
	})
	record := recordOf(t, root)

	writeBoundaryFixture(t, root, "replaced/sub/sub.go", otherSub)
	require.True(t, isFresh(t, record))

	writeBoundaryFixture(t, root, "nested/sub.go", otherSub)
	require.False(t, isFresh(t, record))
}

func TestTheModuleFileOfTheBuildEntryIsRecordedInsteadOfGoMod(t *testing.T) {
	alternative := requiresTheLibrary + "\nreplace example.com/lib => ../workspace\n"

	for name, settings := range map[string]map[string]any{
		"one word":    {"args": []string{"-trimpath", "-modfile=alt.mod"}},
		"two words":   {"args": []string{"-modfile", "alt.mod"}},
		"two hyphens": {"args": []string{"--modfile=alt.mod"}},
		"GOFLAGS":     {"env": map[string]string{"GOFLAGS": "-trimpath -modfile=alt.mod"}},
	} {
		for changed, content := range map[string]string{
			"app/alt.mod":          alternative + "\ngodebug default=go1.21\n",
			"app/alt.sum":          "example.com/lib v0.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
			"workspace/sub/sub.go": otherSub,
		} {
			t.Run(name+" "+changed, func(t *testing.T) {
				root := plantProgram(t, map[string]string{"app/alt.mod": alternative})
				t.Setenv("GOWORK", "off")
				t.Chdir(filepath.Join(root, "app"))

				record := recordWith(t, root, settings)
				writeBoundaryFixture(t, root, "replaced/sub/sub.go", otherSub)
				require.True(t, isFresh(t, record))

				writeBoundaryFixture(t, root, changed, content)
				require.False(t, isFresh(t, record))
			})
		}
	}
}

func TestAProgramThatImportsCIsRecorded(t *testing.T) {
	root := plantProgram(t, map[string]string{"app/c.go": "package main\n\nimport \"C\"\n"})
	require.NotEmpty(t, recordOf(t, root))
}

func TestEachGroupOfFilesThatGoListKnowsIsRecorded(t *testing.T) {
	exampleOf := map[string]string{
		"GoFiles": "x.go", "CgoFiles": "x.go", "IgnoredGoFiles": "x_plan9.go", "IgnoredOtherFiles": "x_plan9.s",
		"CFiles": "x.c", "CXXFiles": "x.cpp", "MFiles": "x.m", "HFiles": "x.h", "FFiles": "x.f90", "SFiles": "x.s",
		"SwigFiles": "x.swig", "SwigCXXFiles": "x.swigcxx", "SysoFiles": "x_windows_amd64.syso", "EmbedFiles": "x.html",
	}
	noPartOfAProgram := []string{"CompiledGoFiles", "TestGoFiles", "XTestGoFiles", "TestEmbedFiles", "XTestEmbedFiles"}

	help, err := exec.Command("go", "help", "list").Output()
	require.NoError(t, err)

	groups := regexp.MustCompile(`(?m)^\s+(\w+Files)\s+\[\]string`).FindAllStringSubmatch(string(help), -1)
	require.NotEmpty(t, groups)

	for _, group := range groups {
		if slices.Contains(noPartOfAProgram, group[1]) {
			continue
		}

		t.Run(group[1], func(t *testing.T) {
			require.Contains(t, exampleOf, group[1], "go list knows a new group of files")

			file := "app/pages/" + exampleOf[group[1]]
			root := plantProgram(t, nil)

			record := recordOf(t, root)
			writeBoundaryFixture(t, root, file, "package pages\n")
			require.False(t, isFresh(t, record), "a new file")

			record = recordOf(t, root)
			require.True(t, isFresh(t, record))
			writeBoundaryFixture(t, root, file, "package pages\n\nconst X = 1\n")
			require.False(t, isFresh(t, record), "an edited file")
		})
	}
}

func TestThePatternOfNamesHoldsEachEndingThatGoKnows(t *testing.T) {
	everyFile := build.Context{UseAllFiles: true, OpenFile: func(string) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("package x\n")), nil
	}}

	help, err := exec.Command("go", "help", "list").Output()
	require.NoError(t, err)

	endings := []string{""}
	for _, ending := range regexp.MustCompile(`\s\.(\w+)`).FindAllStringSubmatch(string(help), -1) {
		endings = append(endings, ending[1])
	}

	require.Subset(t, endings, []string{"swigcxx", "syso", "f90"})

	for shorter, length := []string{""}, 1; length <= 3; length++ {
		var longer []string
		for _, start := range shorter {
			for _, letter := range "abcdefghijklmnopqrstuvwxyzCFGHMS0379" {
				longer = append(longer, start+string(letter))
			}
		}

		endings = append(endings, longer...)
		shorter = longer
	}

	for _, ending := range endings {
		for _, name := range []string{"x." + ending, "_x." + ending, ".x." + ending} {
			takesPart, err := everyFile.MatchFile("", name)
			require.NoError(t, err)

			if takesPart != forge.MatchesPattern(namesThatGoReads, name) {
				t.Errorf("go reads %s: %v, but the pattern says the opposite", name, takesPart)
			}
		}
	}
}

func TestAPackageOfAModuleWhoseNameHasNoDotIsRecorded(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOWORK", "off")
	writeBoundaryFixture(t, root, "app/go.mod", "module small\n\ngo 1.24\n")
	writeBoundaryFixture(t, root, "app/main.go", "package main\n\nimport _ \"small/greet\"\n\nfunc main() {}\n")
	writeBoundaryFixture(t, root, "app/greet/greet.go", "package greet\n")

	record := recordOf(t, root)

	writeBoundaryFixture(t, root, "app/greet/greet.go", "package greet\n\nconst X = 1\n")
	require.False(t, isFresh(t, record))
}
