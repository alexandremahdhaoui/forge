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
	"bufio"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func loadOne(t *testing.T, content string) ([]TestFile, error) {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cases.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	files, _, err := LoadTestFiles(dir)

	return files, err
}

func TestAFileWithAMistakeIsRefusedByName(t *testing.T) {
	for name, tc := range map[string]struct{ content, want string }{
		"a wrong key of a step": {
			"testCases:\n  - name: a\n    steps:\n      - mode: cli\n        command: version\n        expectd:\n          exitCode: 0\n",
			"field expectd not found",
		},
		"a wrong key of a case": {
			"testCases:\n  - name: a\n    step: []\n",
			"field step not found",
		},
		"a file without a case": {
			"testCases: []\n",
			"holds no case",
		},
		"a case without a name": {
			"testCases:\n  - steps:\n      - mode: cli\n        command: version\n        expected:\n          exitCode: 0\n",
			"case 1 has no name",
		},
		"a case without a step": {
			"testCases:\n  - name: a\n",
			`case "a" has no steps`,
		},
		"a wrong check of a text": {
			"testCases:\n  - name: a\n    steps:\n      - mode: cli\n        command: version\n        expected:\n          stdout:\n            contain:\n              - a\n",
			`case "a", step 1: stdout holds the unknown check "contain"`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := loadOne(t, tc.content)
			if err == nil {
				t.Fatal("the file was accepted")
			}

			if !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "cases.yaml") {
				t.Fatalf("the error must name the file and say %q, got: %v", tc.want, err)
			}
		})
	}
}

func TestEveryCheckOfATextCounts(t *testing.T) {
	actual := map[string]interface{}{"stdout": "forge version"}
	expected := map[string]interface{}{"stdout": map[string]interface{}{
		"contains": []interface{}{"forge"},
		"matches":  "this text is not there",
	}}

	if err := AssertResult(actual, expected); err == nil {
		t.Fatal("matches was ignored beside contains")
	}
}

func TestTheTeardownRunsAfterAFailedStep(t *testing.T) {
	workspace := t.TempDir()
	marker := filepath.Join(workspace, "cleaned")

	err := RunTestCase(&TemplateData{Workspace: workspace}, TestCase{
		Name:     "failing",
		Steps:    []Step{{Command: "check-file-exists", Input: map[string]interface{}{"path": filepath.Join(workspace, "missing")}}},
		Teardown: []Step{{Command: "write-file", Input: map[string]interface{}{"path": marker, "content": "x"}}},
	})
	if err == nil {
		t.Fatal("the missing file must fail the case")
	}

	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("the teardown did not run: %v", err)
	}
}

func TestAFailedTeardownFailsTheCase(t *testing.T) {
	workspace := t.TempDir()

	err := RunTestCase(&TemplateData{Workspace: workspace}, TestCase{
		Name:     "leaving something behind",
		Steps:    []Step{{Command: "write-file", Input: map[string]interface{}{"path": filepath.Join(workspace, "a"), "content": "x"}}},
		Teardown: []Step{{Command: "check-file-absent", Input: map[string]interface{}{"path": filepath.Join(workspace, "a")}}},
	})
	if err == nil {
		t.Fatal("a failed teardown was only logged")
	}
}

func TestARefusedToolCallIsVisible(t *testing.T) {
	result, err := extractMCPResult([]byte(`{"isError":true,"content":[{"type":"text","text":"no artifact found"}]}`), "build")
	if err != nil {
		t.Fatal(err)
	}

	if result["isError"] != true || result["text"] != "no artifact found" {
		t.Fatalf("the refusal is lost: %v", result)
	}
}

func TestALaterStepReadsAFieldOfTheStructuredAnswer(t *testing.T) {
	result, err := extractMCPResult([]byte(`{"content":[{"type":"text","text":"done"}],"structuredContent":{"id":"a1","stats":{"total":2}}}`), "test-run")
	if err != nil {
		t.Fatal(err)
	}

	data := &TemplateData{Steps: map[string]map[string]interface{}{}}
	captureResult(data, Step{ID: "ran", Capture: map[string]string{"report": "structured.id", "missing": "structured.name.first"}}, result)

	if captured := data.Steps["ran"]; len(captured) != 1 || captured["report"] != "a1" {
		t.Errorf("the step keeps %v", captured)
	}

	expected := map[string]interface{}{"structured": map[string]interface{}{"stats": map[string]interface{}{"total": 3}}}
	if err := AssertResult(result, expected); err == nil {
		t.Error("a wrong number in the structured answer passes")
	}
}

func TestATextBetweenTheMessagesOfTheProtocolFailsTheStep(t *testing.T) {
	const message = `{"jsonrpc":"2.0","id":2,"result":{}}` + "\n"

	if _, err := readResponse(bufio.NewReader(strings.NewReader(message))); err != nil {
		t.Errorf("a message of the protocol is refused: %v", err)
	}

	_, err := readResponse(bufio.NewReader(strings.NewReader("Running tests: stage=unit\n" + message)))
	if err == nil || !strings.Contains(err.Error(), "Running tests: stage=unit") {
		t.Errorf("want an error that names the text, got %v", err)
	}
}

func TestAFailureThatNoStepExpectsFailsTheCase(t *testing.T) {
	refused := map[string]interface{}{"isError": true, "text": "Successfully built nothing"}
	accepted := map[string]interface{}{"isError": false, "text": "Successfully built 1"}
	failed := map[string]interface{}{"exitCode": float64(1), "stdout": "x"}
	text := map[string]interface{}{"text": map[string]interface{}{"contains": []interface{}{"Successfully built"}}}

	for name, tc := range map[string]struct {
		step   Step
		result map[string]interface{}
		passes bool
	}{
		"a refused tool call":             {Step{Mode: "mcp", Expected: text}, refused, false},
		"a refused tool call by contract": {Step{Mode: "mcp", Expected: map[string]interface{}{"isError": true}}, refused, true},
		"an accepted tool call":           {Step{Mode: "mcp", Expected: text}, accepted, true},
		"an exit code of 1":               {Step{Mode: "cli"}, failed, false},
		"an exit code of 1 by contract":   {Step{Mode: "cli", Expected: map[string]interface{}{"exitCode": 1}}, failed, true},
	} {
		t.Run(name, func(t *testing.T) {
			err := checkStep(&TemplateData{}, tc.step, tc.result)
			if (err == nil) != tc.passes {
				t.Fatalf("passes must be %v, got the error %v", tc.passes, err)
			}
		})
	}
}
