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

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestComputeSourceChecksum(t *testing.T) {
	t.Run("consistent results for same inputs", func(t *testing.T) {
		dir := t.TempDir()

		configPath := filepath.Join(dir, "forge-dev.yaml")
		specPath := filepath.Join(dir, "spec.openapi.yaml")

		configContent := "name: test\nkind: mcp-server\nprofile: builder\n"
		specContent := "openapi: 3.0.3\ninfo:\n  title: Test\n"

		if err := os.WriteFile(configPath, []byte(configContent), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}
		if err := os.WriteFile(specPath, []byte(specContent), 0o644); err != nil {
			t.Fatalf("failed to write spec file: %v", err)
		}

		// Compute checksum twice
		checksum1, err := ComputeSourceChecksum(newCellFiles(nil), configPath, specPath)
		if err != nil {
			t.Fatalf("ComputeSourceChecksum failed: %v", err)
		}

		checksum2, err := ComputeSourceChecksum(newCellFiles(nil), configPath, specPath)
		if err != nil {
			t.Fatalf("ComputeSourceChecksum failed: %v", err)
		}

		if checksum1 != checksum2 {
			t.Errorf("Checksums differ for same inputs: %q != %q", checksum1, checksum2)
		}

		// Verify checksum format
		if !strings.HasPrefix(checksum1, ChecksumPrefix) {
			t.Errorf("Checksum should start with %q, got %q", ChecksumPrefix, checksum1)
		}

		// Verify hex format after prefix (SHA256 = 64 hex chars)
		hexPart := strings.TrimPrefix(checksum1, ChecksumPrefix)
		if len(hexPart) != 64 {
			t.Errorf("Expected 64 hex characters, got %d", len(hexPart))
		}
	})

	t.Run("different results for different inputs", func(t *testing.T) {
		dir := t.TempDir()

		configPath := filepath.Join(dir, "forge-dev.yaml")
		specPath := filepath.Join(dir, "spec.openapi.yaml")

		// First set of inputs
		if err := os.WriteFile(configPath, []byte("name: test1"), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}
		if err := os.WriteFile(specPath, []byte("openapi: 3.0.3"), 0o644); err != nil {
			t.Fatalf("failed to write spec file: %v", err)
		}

		checksum1, err := ComputeSourceChecksum(newCellFiles(nil), configPath, specPath)
		if err != nil {
			t.Fatalf("ComputeSourceChecksum failed: %v", err)
		}

		// Different config content
		if err := os.WriteFile(configPath, []byte("name: test2"), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		checksum2, err := ComputeSourceChecksum(newCellFiles(nil), configPath, specPath)
		if err != nil {
			t.Fatalf("ComputeSourceChecksum failed: %v", err)
		}

		if checksum1 == checksum2 {
			t.Error("Checksums should differ for different config content")
		}

		// Different spec content
		if err := os.WriteFile(configPath, []byte("name: test1"), 0o644); err != nil { // Reset config
			t.Fatalf("failed to write config file: %v", err)
		}
		if err := os.WriteFile(specPath, []byte("openapi: 3.1.0"), 0o644); err != nil {
			t.Fatalf("failed to write spec file: %v", err)
		}

		checksum3, err := ComputeSourceChecksum(newCellFiles(nil), configPath, specPath)
		if err != nil {
			t.Fatalf("ComputeSourceChecksum failed: %v", err)
		}

		if checksum1 == checksum3 {
			t.Error("Checksums should differ for different spec content")
		}
	})

	t.Run("error on missing config file", func(t *testing.T) {
		dir := t.TempDir()
		specPath := filepath.Join(dir, "spec.openapi.yaml")

		if err := os.WriteFile(specPath, []byte("openapi: 3.0.3"), 0o644); err != nil {
			t.Fatalf("failed to write spec file: %v", err)
		}

		_, err := ComputeSourceChecksum(newCellFiles(nil), filepath.Join(dir, "nonexistent.yaml"), specPath)
		if err == nil {
			t.Error("Expected error for missing config file")
		}
	})

	t.Run("error on missing spec file", func(t *testing.T) {
		dir := t.TempDir()
		configPath := filepath.Join(dir, "forge-dev.yaml")

		if err := os.WriteFile(configPath, []byte("name: test"), 0o644); err != nil {
			t.Fatalf("failed to write config file: %v", err)
		}

		_, err := ComputeSourceChecksum(newCellFiles(nil), configPath, filepath.Join(dir, "nonexistent.yaml"))
		if err == nil {
			t.Error("Expected error for missing spec file")
		}
	})
}

func TestChecksumHeader(t *testing.T) {
	checksum := "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	expected := "// SourceChecksum: sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	result := ChecksumHeader(checksum)
	if result != expected {
		t.Errorf("ChecksumHeader(%q) = %q, want %q", checksum, result, expected)
	}
}
