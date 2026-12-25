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

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/require"
)

type recordedProject struct {
	dir     string
	goCalls string
}

func newRecordedProject(t *testing.T) recordedProject {
	t.Helper()

	dir := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":            "module example.com/small\n\ngo 1.24\n",
		"go.sum":            "",
		"cmd/app/main.go":   "package main\n\nimport \"example.com/small/greet\"\n\nfunc main() { println(greet.Word) }\n",
		"greet/greet.go":    "package greet\n\nconst Word = \"hello\"\n",
		"unused/unused.go":  "package unused\n",
		"cmd/other/main.go": "package main\n\nfunc main() {}\n",
	} {
		file := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o750))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}

	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "-A"},
		{"-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "first"},
	} {
		git := exec.Command("git", args...)
		git.Dir = dir
		out, err := git.CombinedOutput()
		require.NoError(t, err, string(out))
	}

	realGo, err := exec.LookPath("go")
	require.NoError(t, err)

	bin := t.TempDir()
	goCalls := filepath.Join(bin, "calls.txt")
	recorder := "#!/bin/sh\necho \"$*\" >> '" + goCalls + "'\nexec '" + realGo + "' \"$@\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte(recorder), 0o700))

	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GOWORK", "off")
	t.Chdir(dir)

	return recordedProject{dir: dir, goCalls: goCalls}
}

func (p recordedProject) build(t *testing.T, name string) []forge.Artifact {
	t.Helper()

	artifacts, err := Build(context.Background(), mcptypes.BuildInput{
		Name:      name,
		Src:       "./cmd/" + name,
		Platforms: []string{engineframework.HostPlatform()},
		Frozen:    true,
	}, &Spec{})
	require.NoError(t, err)

	return artifacts
}

func (p recordedProject) callsWithPrefix(t *testing.T, prefix string) int {
	t.Helper()

	content, err := os.ReadFile(p.goCalls)
	require.NoError(t, err)

	calls := 0
	for _, call := range strings.Split(string(content), "\n") {
		if strings.HasPrefix(call, prefix) {
			calls++
		}
	}

	return calls
}

func TestABuildRecordsTheFilesOfTheProgramWithoutStartingAnotherProgram(t *testing.T) {
	project := newRecordedProject(t)

	artifacts := project.build(t, "app")
	require.Len(t, artifacts, 1)

	files := []string{}
	for _, dependency := range artifacts[0].Dependencies {
		require.NotEmpty(t, dependency.Digest)
		file, err := filepath.Rel(project.dir, dependency.Path)
		require.NoError(t, err)
		name, _, _ := strings.Cut(file, "|")
		files = append(files, name)
	}

	require.ElementsMatch(t, []string{
		"go.mod", "go.sum", "cmd/app/main.go", "greet/greet.go",
		"cmd/app/[^._]*.go", "greet/[^._]*.go", "cmd/app/default.pgo",
	}, files)
	require.Equal(t, 1, project.callsWithPrefix(t, "build "))
	require.Zero(t, project.callsWithPrefix(t, "run "))
}

func TestTwoFrozenBuildsOfOneLockfileCheckTheModuleCacheOnce(t *testing.T) {
	project := newRecordedProject(t)

	project.build(t, "app")
	project.build(t, "other")

	require.Equal(t, 1, project.callsWithPrefix(t, "mod verify"))
}

func TestAChangedLockfileChecksTheModuleCacheAgain(t *testing.T) {
	project := newRecordedProject(t)

	project.build(t, "app")

	file, err := os.OpenFile("go.sum", os.O_APPEND|os.O_WRONLY, 0o600)
	require.NoError(t, err)
	_, err = file.WriteString("golang.org/x/mod v0.1.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")
	require.NoError(t, err)
	require.NoError(t, file.Close())

	project.build(t, "other")

	require.Equal(t, 2, project.callsWithPrefix(t, "mod verify"))
}

func TestAFileThatChangesDuringTheBuildIsRecordedWithTheContentThatWasBuilt(t *testing.T) {
	project := newRecordedProject(t)
	source := filepath.Join(project.dir, "greet", "greet.go")

	built, err := forge.DigestFile(source)
	require.NoError(t, err)

	recorder, err := exec.LookPath("go")
	require.NoError(t, err)

	bin := t.TempDir()
	changesTheSource := "#!/bin/sh\n'" + recorder + "' \"$@\" || exit 1\n[ \"$1\" != build ] || echo '// later' >> '" + source + "'\n"
	require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte(changesTheSource), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, dependency := range project.build(t, "app")[0].Dependencies {
		if filepath.Base(dependency.Path) == "greet.go" {
			require.Equal(t, built, dependency.Digest)
			return
		}
	}

	t.Fatal("the build recorded no greet.go")
}

func TestAProgramThatDoesNotCompileFailsWithTheMessageOfTheCompiler(t *testing.T) {
	project := newRecordedProject(t)
	require.NoError(t, os.WriteFile(filepath.Join(project.dir, "cmd", "app", "main.go"), []byte("package main\n\nfunc main() {\n"), 0o600))

	_, err := Build(context.Background(), mcptypes.BuildInput{
		Name: "app", Src: "./cmd/app", Platforms: []string{engineframework.HostPlatform()},
	}, &Spec{})
	require.ErrorContains(t, err, "go build for ")
}
