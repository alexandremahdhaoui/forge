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

package cmdutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadEnvFile_NonExistentFile(t *testing.T) {
	envVars, err := LoadEnvFile("/non/existent/file.env")
	if err != nil {
		t.Errorf("Expected no error for non-existent file, got: %v", err)
	}
	if len(envVars) != 0 {
		t.Errorf("Expected empty map, got %d entries", len(envVars))
	}
}

func TestLoadEnvFile_ValidFile(t *testing.T) {
	// Create temporary test file
	tmpDir := t.TempDir()
	envFile := filepath.Join(tmpDir, "test.env")

	content := `# This is a comment
KEY1=value1
KEY2="value with spaces"
export KEY3=value3
KEY4='single quoted'

# Another comment
KEY5=value5
`
	if err := os.WriteFile(envFile, []byte(content), 0o644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	envVars, err := LoadEnvFile(envFile)
	if err != nil {
		t.Fatalf("LoadEnvFile failed: %v", err)
	}

	expected := map[string]string{
		"KEY1": "value1",
		"KEY2": "value with spaces",
		"KEY3": "value3",
		"KEY4": "single quoted",
		"KEY5": "value5",
	}

	if len(envVars) != len(expected) {
		t.Errorf("Expected %d vars, got %d", len(expected), len(envVars))
	}

	for key, expectedValue := range expected {
		if actualValue, ok := envVars[key]; !ok {
			t.Errorf("Missing key: %s", key)
		} else if actualValue != expectedValue {
			t.Errorf("Key %s: expected %q, got %q", key, expectedValue, actualValue)
		}
	}
}

func TestLoadEnvFile_InvalidFormat(t *testing.T) {
	tmpDir := t.TempDir()
	envFile := filepath.Join(tmpDir, "invalid.env")

	content := `KEY1=value1
INVALID_LINE_WITHOUT_EQUALS
KEY2=value2
`
	if err := os.WriteFile(envFile, []byte(content), 0o644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	_, err := LoadEnvFile(envFile)
	if err == nil {
		t.Error("Expected error for invalid format, got nil")
	}
}

func TestLoadEnvFile_EmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	envFile := filepath.Join(tmpDir, "empty.env")

	if err := os.WriteFile(envFile, []byte(""), 0o644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	envVars, err := LoadEnvFile(envFile)
	if err != nil {
		t.Errorf("Expected no error for empty file, got: %v", err)
	}
	if len(envVars) != 0 {
		t.Errorf("Expected empty map, got %d entries", len(envVars))
	}
}

func TestLoadEnvFile_OnlyComments(t *testing.T) {
	tmpDir := t.TempDir()
	envFile := filepath.Join(tmpDir, "comments.env")

	content := `# Comment 1
# Comment 2
# Comment 3
`
	if err := os.WriteFile(envFile, []byte(content), 0o644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	envVars, err := LoadEnvFile(envFile)
	if err != nil {
		t.Errorf("Expected no error for comments-only file, got: %v", err)
	}
	if len(envVars) != 0 {
		t.Errorf("Expected empty map, got %d entries", len(envVars))
	}
}

func TestLoadEnvFile_WhitespaceHandling(t *testing.T) {
	tmpDir := t.TempDir()
	envFile := filepath.Join(tmpDir, "whitespace.env")

	content := `  KEY1  =  value1
KEY2="  spaces inside  "
  export   KEY3  =  value3
`
	if err := os.WriteFile(envFile, []byte(content), 0o644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	envVars, err := LoadEnvFile(envFile)
	if err != nil {
		t.Fatalf("LoadEnvFile failed: %v", err)
	}

	expected := map[string]string{
		"KEY1": "value1",
		"KEY2": "  spaces inside  ",
		"KEY3": "value3",
	}

	for key, expectedValue := range expected {
		if actualValue, ok := envVars[key]; !ok {
			t.Errorf("Missing key: %s", key)
		} else if actualValue != expectedValue {
			t.Errorf("Key %s: expected %q, got %q", key, expectedValue, actualValue)
		}
	}
}

// The variable the CI build lost was exported by a file the env file
// sourced, not by the env file's own text. The import must carry what the
// execution changed, wherever the export line lives.
func TestSourceEnvFile_ImportsWhatASourcedFileExports(t *testing.T) {
	dir := t.TempDir()

	sub := filepath.Join(dir, "sub.env")
	if err := os.WriteFile(sub, []byte("export FROM_SOURCED_FILE=jar-path\n"), 0o644); err != nil {
		t.Fatalf("writing sub file: %v", err)
	}

	envrc := filepath.Join(dir, "envrc")
	content := "export DIRECT=direct-value\n. \"" + sub + "\"\n"
	if err := os.WriteFile(envrc, []byte(content), 0o644); err != nil {
		t.Fatalf("writing env file: %v", err)
	}

	t.Chdir(dir)
	for _, name := range []string{"FROM_SOURCED_FILE", "DIRECT"} {
		t.Setenv(name, "")
		if err := os.Unsetenv(name); err != nil {
			t.Fatalf("removing the variable %s: %v", name, err)
		}
	}

	if err := SourceEnvFile(t.Context(), "envrc"); err != nil {
		t.Fatalf("SourceEnvFile failed: %v", err)
	}

	if got := os.Getenv("FROM_SOURCED_FILE"); got != "jar-path" {
		t.Errorf("FROM_SOURCED_FILE: expected %q, got %q", "jar-path", got)
	}
	if got := os.Getenv("DIRECT"); got != "direct-value" {
		t.Errorf("DIRECT: expected %q, got %q", "direct-value", got)
	}
}

// A variable the env file unsets must leave the process, and one it never
// touches must keep its value.
func TestSourceEnvFile_UnsetLeavesAndUntouchedStays(t *testing.T) {
	dir := t.TempDir()

	envrc := filepath.Join(dir, "envrc")
	if err := os.WriteFile(envrc, []byte("unset DOOMED\n"), 0o644); err != nil {
		t.Fatalf("writing env file: %v", err)
	}

	t.Chdir(dir)
	t.Setenv("DOOMED", "present")
	t.Setenv("UNTOUCHED", "kept")

	if err := SourceEnvFile(t.Context(), "envrc"); err != nil {
		t.Fatalf("SourceEnvFile failed: %v", err)
	}

	if _, ok := os.LookupEnv("DOOMED"); ok {
		t.Errorf("DOOMED should have been unset")
	}
	if got := os.Getenv("UNTOUCHED"); got != "kept" {
		t.Errorf("UNTOUCHED: expected %q, got %q", "kept", got)
	}
}
