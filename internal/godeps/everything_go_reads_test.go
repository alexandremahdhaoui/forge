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
	"os"
	"path/filepath"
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

	output, err := DetectDependencies(mcptypes.DetectDependenciesInput{FilePath: filepath.Join(root, "app", "main.go"), FuncName: "main"})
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

func TestAProgramWithoutAWorkspaceIgnoresTheGoWorkAboveIt(t *testing.T) {
	root := plantProgram(t, map[string]string{"go.work": "go 1.24\n\nuse ./app\nuse ./workspace\n"})
	t.Setenv("GOWORK", "off")

	record := recordOf(t, root)

	writeBoundaryFixture(t, root, "go.work", "go 1.24\n")
	writeBoundaryFixture(t, root, "workspace/sub/sub.go", "package sub\n\nconst X = 1\n")
	require.True(t, isFresh(t, record))

	writeBoundaryFixture(t, root, "replaced/sub/sub.go", "package sub\n\nconst X = 1\n")
	require.False(t, isFresh(t, record))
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
