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

package testrunner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fakeForge(t *testing.T, script string) string {
	t.Helper()

	binary := filepath.Join(t.TempDir(), "forge")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}

	return binary
}

func TestAVariableOfOneCaseReachesOnlyThatCase(t *testing.T) {
	binary := fakeForge(t, "echo \"value=$FORGE_CASE_VARIABLE\"\n")
	printed := func(want string) Step {
		return Step{Mode: "cli", Command: "env", Expected: map[string]interface{}{"stdout": want}}
	}

	set := Step{Command: "set-env", Input: map[string]interface{}{"FORGE_CASE_VARIABLE": "one"}}
	if err := RunTestCase(&TemplateData{Binary: binary}, TestCase{Name: "one", Steps: []Step{set, printed("value=one")}}); err != nil {
		t.Fatal(err)
	}

	if err := RunTestCase(&TemplateData{Binary: binary}, TestCase{Name: "two", Steps: []Step{printed("value=")}}); err != nil {
		t.Fatal(err)
	}
}

func TestAnEmptyValueRemovesAVariableForTheCase(t *testing.T) {
	t.Setenv("FORGE_CASE_VARIABLE", "of the machine")

	binary := fakeForge(t, "echo \"value=${FORGE_CASE_VARIABLE-removed}\"\n")

	err := RunTestCase(&TemplateData{Binary: binary}, TestCase{Name: "removed", Steps: []Step{
		{Command: "set-env", Input: map[string]interface{}{"FORGE_CASE_VARIABLE": nil}},
		{Mode: "cli", Command: "env", Expected: map[string]interface{}{"stdout": "value=removed"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAFailedCommandShowsItsErrorOutput(t *testing.T) {
	binary := fakeForge(t, "echo 'the reason' >&2\nexit 1\n")

	err := RunTestCase(&TemplateData{Binary: binary}, TestCase{Name: "failing", Steps: []Step{{Mode: "cli", Command: "build"}}})
	if err == nil || !strings.Contains(err.Error(), "the reason") {
		t.Fatalf("the error must show stderr, got: %v", err)
	}
}

func TestAVariableOfACaseReachesTheServerOfTheCase(t *testing.T) {
	binary := fakeForge(t, `
while read -r line; do
  case "$line" in
    *'"initialize"'*) echo '{"jsonrpc":"2.0","id":1,"result":{}}' ;;
    *notifications/initialized*) ready=yes ;;
    *tools/call*) echo '{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"'"$FORGE_CASE_VARIABLE $ready"'"}]}}' ;;
  esac
done
`)

	err := RunTestCase(&TemplateData{Binary: binary}, TestCase{Name: "server", Steps: []Step{
		{Command: "set-env", Input: map[string]interface{}{"FORGE_CASE_VARIABLE": "one"}},
		{Mode: "mcp", Tool: "build", Expected: map[string]interface{}{"text": "one yes"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestACaseCanCheckTheContentOfAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("hello world"), 0o600); err != nil {
		t.Fatal(err)
	}

	contains := func(text string) TestCase {
		return TestCase{Name: text, Steps: []Step{{
			Command:  "check-file-exists",
			Input:    map[string]interface{}{"path": file},
			Expected: map[string]interface{}{"content": map[string]interface{}{"contains": []interface{}{text}}},
		}}}
	}

	if err := RunTestCase(&TemplateData{}, contains("hello")); err != nil {
		t.Fatal(err)
	}

	if err := RunTestCase(&TemplateData{}, contains("goodbye")); err == nil {
		t.Fatal("a wrong content was accepted")
	}
}

func TestACaseCanCommitItsProject(t *testing.T) {
	workspace := t.TempDir()

	err := RunTestCase(&TemplateData{Workspace: workspace}, TestCase{Name: "commit", Steps: []Step{
		{Command: "write-file", Input: map[string]interface{}{"path": "{{.Workspace}}/a.txt", "content": "x"}},
		{Command: "git-commit"},
	}})
	if err != nil {
		t.Fatal(err)
	}

	show := exec.Command("git", "ls-tree", "--name-only", "HEAD")
	show.Dir = workspace

	files, err := show.Output()
	if err != nil || strings.TrimSpace(string(files)) != "a.txt" {
		t.Fatalf("the commit must hold a.txt, got %q: %v", files, err)
	}
}
