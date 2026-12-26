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

package allowlisttest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func WriteConfig(configDir string, entries ...string) error {
	file := filepath.Join(configDir, "forge", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("creating the directory of %s: %w", file, err)
	}

	content := "allow:\n"
	if len(entries) == 0 {
		content = ""
	}

	for _, entry := range entries {
		content += "  - " + entry + "\n"
	}

	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}

	return switchGoTelemetryOff(configDir)
}

func switchGoTelemetryOff(configDir string) error {
	file := filepath.Join(configDir, "go", "telemetry", "mode")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return fmt.Errorf("creating the directory of %s: %w", file, err)
	}

	if err := os.WriteFile(file, []byte("off"), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", file, err)
	}

	return nil
}

func Allow(t *testing.T, entries ...string) string {
	t.Helper()

	dir := t.TempDir()
	if err := WriteConfig(dir, entries...); err != nil {
		t.Fatal(err)
	}

	t.Setenv("XDG_CONFIG_HOME", dir)

	return filepath.Join(dir, "forge", "config.yaml")
}

func RunWithAllowedFixtures(m *testing.M, addresses ...string) int {
	program, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	directoryThatGoTestAlwaysDeletes := filepath.Dir(program)

	configDir, err := os.MkdirTemp(directoryThatGoTestAlwaysDeletes, "forge-allow-list-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	defer func() { _ = os.RemoveAll(configDir) }()

	fixtures := append([]string{strings.TrimSuffix(os.TempDir(), "/"), "example.com"}, addresses...)
	if err := WriteConfig(configDir, fixtures...); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	if err := os.Setenv("XDG_CONFIG_HOME", configDir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return m.Run()
}
