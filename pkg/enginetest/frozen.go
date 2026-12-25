// Copyright 2024 Alexandre Mahdhaoui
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

package enginetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const (
	moduleOfTheFixture = "module probe\n\ngo 1.24\n\nrequire sigs.k8s.io/yaml v1.6.0\n"

	programOfTheFixture = `package main

import (
	"fmt"

	"sigs.k8s.io/yaml"
)

func main() {
	out, _ := yaml.Marshal(map[string]string{"probe": "lockfile"})
	fmt.Print(string(out))
}
`
)

func TestAFrozenBuild(t *testing.T, engine Engine, spec map[string]any) {
	t.Helper()

	t.Run("it builds and never writes a lockfile", func(t *testing.T) {
		got := buildWithoutWritingALockfile(t, engine, spec)
		require.False(t, got.isError, got.everything())
	})

	t.Run("it refuses a stale lockfile and never repairs it", func(t *testing.T) {
		dir := goFixture(t)
		sum := filepath.Join(dir, "go.sum")
		stale := withoutTheModule(readFile(t, sum), "sigs.k8s.io/yaml ")
		require.NoError(t, os.WriteFile(sum, []byte(stale), 0o600))

		got := buildFixture(t, engine, dir, spec, true)

		require.True(t, got.isError, got.everything())
		require.Contains(t, got.everything(), "go.sum")
		require.Equal(t, stale, readFile(t, sum))
	})
}

func buildWithoutWritingALockfile(t *testing.T, engine Engine, spec map[string]any) answer {
	t.Helper()

	dir := goFixture(t)
	mod, sum := readFile(t, filepath.Join(dir, "go.mod")), readFile(t, filepath.Join(dir, "go.sum"))

	got := buildFixture(t, engine, dir, spec, false)

	require.Equal(t, mod, readFile(t, filepath.Join(dir, "go.mod")))
	require.Equal(t, sum, readFile(t, filepath.Join(dir, "go.sum")))

	return got
}

func buildFixture(t *testing.T, engine Engine, dir string, spec map[string]any, frozen bool) answer {
	t.Helper()

	return ask(t, engine, dir, "build", map[string]any{
		"name":      "probe",
		"engine":    "forge://" + engine.Name,
		"src":       ".",
		"dest":      filepath.Join(dir, "bin"),
		"context":   dir,
		"rootDir":   dir,
		"platforms": []string{runtime.GOOS + "/" + runtime.GOARCH},
		"frozen":    frozen,
		"spec":      spec,
	})
}

func goFixture(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(moduleOfTheFixture), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "main.go"), []byte(programOfTheFixture), 0o600))

	tidy := exec.CommandContext(t.Context(), "go", "mod", "tidy")
	tidy.Dir = dir
	tidy.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")

	if output, err := tidy.CombinedOutput(); err != nil {
		t.Skipf("the module cache cannot serve the module of the fixture: %v\n%s", err, output)
	}

	for _, arguments := range [][]string{
		{"init", "-q"},
		{"add", "."},
		{"-c", "user.name=probe", "-c", "user.email=probe@example.invalid", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture"},
	} {
		git := exec.CommandContext(t.Context(), "git", arguments...)
		git.Dir = dir
		output, err := git.CombinedOutput()
		require.NoError(t, err, "git %v\n%s", arguments, output)
	}

	return dir
}

func withoutTheModule(sum, module string) string {
	var kept strings.Builder

	for line := range strings.Lines(sum) {
		if !strings.HasPrefix(line, module) {
			kept.WriteString(line)
		}
	}

	return kept.String()
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	text, err := os.ReadFile(path)
	require.NoError(t, err)

	return string(text)
}
