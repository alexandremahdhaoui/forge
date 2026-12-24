//go:build unit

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

package userconfigadapter

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeConfig(t *testing.T, content string) {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "forge"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge", "config.yaml"), []byte(content), 0o644))
}

func TestTheConfigurationCarriesTheAllowListAndTheTools(t *testing.T) {
	writeConfig(t, "allow:\n  - example.com/tools\ntools:\n  cu: /bin/cu\n  ws: /bin/ws\n  ui: /bin/ui\n")

	config, err := Read()
	require.NoError(t, err)
	assert.Equal(t, Config{Allow: []string{"example.com/tools"}, Tools: Tools{CU: "/bin/cu", WS: "/bin/ws", UI: "/bin/ui"}}, config)
}

func TestAMissingFileIsAnEmptyConfiguration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	config, err := Read()
	require.NoError(t, err)
	assert.Empty(t, config)
}

func TestAMachineWithoutAHomeDirectoryHasAnEmptyConfiguration(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")

	config, err := Read()
	require.NoError(t, err)
	assert.Empty(t, config)
}

func TestABrokenFileAndAnUnknownKeyAreRefused(t *testing.T) {
	for _, content := range []string{"tools:\n  cu: [broken\n", "alow:\n  - example.com/tools\n"} {
		writeConfig(t, content)

		_, err := Read()
		assert.ErrorContains(t, err, "config.yaml", content)
	}
}
