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

package forge

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func requireFresh(t *testing.T, want bool, dependency ArtifactDependency) {
	t.Helper()

	fresh, err := dependency.IsFresh()
	require.NoError(t, err)
	require.Equal(t, want, fresh)
}

func TestAPatternIsRecordedByTheNamesThatMatch(t *testing.T) {
	directory := t.TempDir()
	file := func(name string) string { return filepath.Join(directory, name) }

	pattern, err := DependencyOf(file("*.go"))
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(file("notes.md"), nil, 0o600))
	requireFresh(t, true, pattern)

	require.NoError(t, os.WriteFile(file("a.go"), nil, 0o600))
	requireFresh(t, false, pattern)

	pattern, err = DependencyOf(file("*.go"))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(file("a.go"), []byte("other"), 0o600))
	requireFresh(t, true, pattern)

	require.NoError(t, os.Remove(file("a.go")))
	requireFresh(t, false, pattern)
}

func TestAFileWhoseNameLooksLikeAPatternIsRecordedByItsContent(t *testing.T) {
	file := filepath.Join(t.TempDir(), "[id].tsx")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	dependency, err := DependencyOf(file)
	require.NoError(t, err)
	requireFresh(t, true, dependency)

	require.NoError(t, os.Remove(file))
	requireFresh(t, false, dependency)
}

func TestTheAbsenceOfAFileIsFreshUntilTheFileExists(t *testing.T) {
	file := filepath.Join(t.TempDir(), "go.work")
	absence := ArtifactDependency{Path: file, Digest: DigestOfNoFile}
	require.NoError(t, absence.Validate())
	requireFresh(t, true, absence)

	require.NoError(t, os.WriteFile(file, nil, 0o600))
	requireFresh(t, false, absence)
}

func TestADeletedFileIsReportedAsMissing(t *testing.T) {
	file := filepath.Join(t.TempDir(), "main.go")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	dependency, err := DependencyOf(file)
	require.NoError(t, err)
	require.NoError(t, os.Remove(file))

	_, err = dependency.IsFresh()
	require.ErrorIs(t, err, fs.ErrNotExist)
}
