//go:build unit

// Copyright 2026 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package forgepath

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEachProjectFindsItsOwnCheckoutOfForge(t *testing.T) {
	t.Setenv("GOWORK", "")
	t.Setenv("GOFLAGS", "")

	for range 2 {
		project, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)

		checkout := filepath.Join(project, "forge")
		require.NoError(t, os.MkdirAll(filepath.Join(checkout, "cmd", "forge"), 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "cmd", "forge", "main.go"), []byte("package main\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(checkout, "go.mod"), []byte("module "+forgeModule+"\n\ngo 1.26\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(project, "go.work"), []byte("go 1.26\n\nuse ./forge\n"), 0o600))
		t.Chdir(project)

		found, err := FindForgeRepo()
		require.NoError(t, err)
		assert.Equal(t, checkout, found)
	}

	assert.True(t, IsForgeWorkspaceMember())
	t.Setenv("GOWORK", "off")
	assert.False(t, IsForgeWorkspaceMember(), "the answer for another GOWORK stays")
}
