//go:build integration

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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestANewGoFileStartsANewBuild(t *testing.T) {
	f := newLazyFixture(t)
	f.build(t)
	f.expectSkipped(t, f.build(t))

	require.NoError(t, os.WriteFile(filepath.Join(f.dir, "cmd", "app", "new.go"), []byte("package main\n"), 0o600))
	f.expectBuilt(t, f.build(t), "a file in "+filepath.Join(f.dir, "cmd", "app")+"/ is new or deleted")
	f.expectSkipped(t, f.build(t))
}

func TestACopyOfARepositoryBuildsItsOwnFiles(t *testing.T) {
	f := newLazyFixture(t)
	f.build(t)

	copied := *f
	copied.dir = filepath.Join(t.TempDir(), "copy")
	require.NoError(t, os.CopyFS(copied.dir, os.DirFS(f.dir)))

	copied.expectBuilt(t, copied.build(t), "the directory of the repository changed")
	copied.expectSkipped(t, copied.build(t))
}

func TestTheSettingsOfTheBuildEntryReachTheRecord(t *testing.T) {
	f := newLazyFixture(t)
	appendTo(t, filepath.Join(f.dir, "forge.yaml"), "    spec:\n      args:\n        - -modfile=alt.mod\n")

	alternative := filepath.Join(f.dir, "alt.mod")
	require.NoError(t, os.WriteFile(alternative, []byte("module example.invalid/lazy\n\ngo 1.24\n"), 0o600))
	f.build(t)

	appendTo(t, alternative, "\ngodebug default=go1.21\n")
	f.expectBuilt(t, f.build(t), "dependency "+alternative+" changed")
	f.expectSkipped(t, f.build(t))
}

func TestChangedSettingsOfABuildEntryStartANewBuild(t *testing.T) {
	f := newLazyFixture(t)
	f.build(t)

	appendTo(t, filepath.Join(f.dir, "forge.yaml"), "    spec:\n      args:\n        - -tags=extra\n")
	f.expectBuilt(t, f.build(t), "its entry in forge.yaml")
	f.expectSkipped(t, f.build(t))
}

func TestAnotherEntryInForgeYamlStartsNoNewBuildOfTheFirstOne(t *testing.T) {
	f := newLazyFixture(t)
	f.build(t)

	appendTo(t, filepath.Join(f.dir, "forge.yaml"), "  - name: second\n    src: ./cmd/app\n    dest: ./build/bin\n    engine: forge://go-build\n")
	f.expectSkipped(t, f.build(t))
}
