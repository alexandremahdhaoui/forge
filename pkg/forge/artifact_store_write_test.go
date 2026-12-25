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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryWriteReplacesTheArtifactStoreInOneStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store", "artifact-store.yaml")
	store := ArtifactStore{
		TestEnvironments: map[string]*TestEnvironment{"environment": {ID: "environment"}},
		TestReports:      map[string]*TestReport{"report": {ID: "report"}},
	}
	require.NoError(t, WriteArtifactStore(path, store))

	for name, write := range map[string]func() error{
		"write":                 func() error { return WriteArtifactStore(path, store) },
		"delete an environment": func() error { return AtomicDeleteTestEnvironment(path, "environment") },
		"delete a report":       func() error { return AtomicDeleteTestReport(path, "report") },
	} {
		t.Run(name, func(t *testing.T) {
			require.NoError(t, WriteArtifactStore(path, store))
			require.NoError(t, os.WriteFile(path+".new", []byte("left by a killed write"+strings.Repeat(".", 4096)), 0o600))

			before, err := os.ReadFile(path)
			require.NoError(t, err)

			reader, err := os.Open(path)
			require.NoError(t, err)
			defer func() { _ = reader.Close() }()

			require.NoError(t, write())

			seen := make([]byte, len(before)+1)
			length, err := reader.Read(seen)
			require.NoError(t, err)
			assert.Equal(t, string(before), string(seen[:length]), "a reader saw a file that changed below it")

			info, err := os.Stat(path)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

			after, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.NotContains(t, string(after), "....")

			left, err := filepath.Glob(filepath.Join(filepath.Dir(path), "*.new*"))
			require.NoError(t, err)
			assert.Empty(t, left)
		})
	}
}
