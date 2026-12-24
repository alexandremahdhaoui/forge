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

func TestAHelmRepositoryNeverReachesTheSettingsOfTheUser(t *testing.T) {
	directory := t.TempDir()
	calls := filepath.Join(directory, "calls")
	script := `#!/bin/sh
echo "$HELM_REPOSITORY_CONFIG|$HELM_REPOSITORY_CACHE|$*" >> ` + calls + "\n"
	if err := os.WriteFile(filepath.Join(directory, "helm"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing fake helm: %v", err)
	}

	t.Setenv("PATH", directory+":"+os.Getenv("PATH"))

	if err := installChart(ChartSpec{
		Name:       "web",
		SourceType: "helm-repo",
		Url:        "https://example.com/charts",
		ChartName:  "podinfo",
	}, "kubeconfig"); err != nil {
		t.Fatalf("installChart() error = %v", err)
	}

	content, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("reading calls: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 2 {
		t.Fatalf("calls = %q, want one repo add and one install", lines)
	}

	add, install := strings.Split(lines[0], "|"), strings.Split(lines[1], "|")
	if add[2] != "repo add source https://example.com/charts" || !strings.HasPrefix(install[2], "install web source/podinfo ") {
		t.Errorf("calls = %q, want repo add and install of the same repository", lines)
	}

	if add[0] == "" || add[0] != install[0] || add[1] != install[1] {
		t.Errorf("settings of the calls = %q and %q, want the same private files", add[:2], install[:2])
	}

	if _, err := os.Stat(add[1]); !os.IsNotExist(err) {
		t.Errorf("private directory %s is still there", add[1])
	}
}
