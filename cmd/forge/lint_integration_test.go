//go:build integration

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

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

const generatorThatRefusesThePlantedKey = `package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type question struct {
	ID     json.RawMessage ` + "`json:\"id\"`" + `
	Method string          ` + "`json:\"method\"`" + `
	Params struct {
		Arguments map[string]any ` + "`json:\"arguments\"`" + `
	} ` + "`json:\"params\"`" + `
}

func main() {
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(nil, 1<<22)

	for lines.Scan() {
		var asked question
		if json.Unmarshal(lines.Bytes(), &asked) != nil || asked.ID == nil {
			continue
		}

		answer, _ := json.Marshal(answerTo(asked))
		fmt.Printf("{\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":%s}\n", asked.ID, answer)
	}
}

func answerTo(asked question) any {
	if asked.Method != "tools/call" {
		return map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "refuser", "version": "1"}}
	}

	refusals := []any{}

	for _, document := range []string{"wiring", "openapi"} {
		text, _ := asked.Params.Arguments[document+"Spec"].(string)
		if strings.Contains(text, "oldstyle") {
			return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "the key oldstyle is unknown"}}}
		}

		if strings.Contains(text, "planted") {
			refusals = append(refusals, map[string]any{"document": document, "path": []any{"top", "planted"}, "message": "the key planted is unknown"})
		}
	}

	content := map[string]any{"refusals": refusals}
	if len(refusals) == 0 {
		content = map[string]any{"reads": []any{}, "files": []any{map[string]any{"path": "zz_generated_a.rs", "content": "// a\n"}}}
	}

	return map[string]any{"content": []any{}, "structuredContent": content}
}
`

const specOfTheProject = `openapi: 3.0.3
components:
  schemas:
    Spec:
      type: object
`

const stageThatWritesAFile = `test:
  - name: played
    runner: forge://generic-test-runner
    spec:
      command: touch
      args:
        - e2e/cases.yaml
        - the-stage-ran
`

func writeProjectThatNeedsGenerators(t *testing.T) (dir, envrcRan string) {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	envrcRan = filepath.Join(t.TempDir(), "envrc-ran")

	build := ""
	files := map[string]string{
		"go.mod":              "module example.com/project\n\ngo 1.24\n",
		"go.work":             "go 1.24\n\nuse .\n",
		".envrc":              "touch " + envrcRan + "\n",
		"LICENSE":             "Copyright 2026 Somebody\n",
		"cmd/refuser/main.go": generatorThatRefusesThePlantedKey,
		"api/memo.v1.yaml":    specOfTheProject,
	}

	for cell, spec := range map[string]string{
		".":               "wiring.yaml",
		"e2e":             "cases.yaml",
		"src/driver/cli":  "cli.yaml",
		"src/driver/lsp":  "lsp.yaml",
		"src/driver/rest": "../../../api/memo.v1.yaml",
	} {
		document := "wiring"
		if cell == "src/driver/rest" {
			document = "openapi"
		} else {
			files[filepath.Join(cell, spec)] = "top:\n  known: 1\n"
		}

		files[filepath.Join(cell, "docs", "usage.md")] = "# Usage\n"
		files[filepath.Join(cell, "forge-dev.yaml")] = fmt.Sprintf(`name: project
kind: fixture
version: 0.1.0
language: rust
generator: forge://example.com/project/cmd/refuser
%s:
  specPath: %s
generate:
  packageName: main
`, document, spec)
		build += fmt.Sprintf("  - name: %s\n    src: ./%s\n    engine: forge://forge-dev\n", nameOfCell(cell), cell)
	}

	files["forge.yaml"] = "name: project\nartifactStorePath: .forge/artifact-store.yaml\n" + stageThatWritesAFile + "build:\n" + build

	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}

	return dir, envrcRan
}

func nameOfCell(cell string) string {
	if cell == "." {
		return "root"
	}

	return filepath.Base(cell)
}

func forgeIn(t *testing.T, dir string, args ...string) *exec.Cmd {
	t.Helper()

	repoRoot, err := buildForgeOnce()
	require.NoError(t, err)

	cmd := exec.Command(filepath.Join(repoRoot, forgeOfTheLazyTests), args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=", "FORGE_RUN_LOCAL_ENABLED=true", "FORGE_RUN_LOCAL_BASEDIR="+repoRoot)

	return cmd
}

func namesIn(t *testing.T, dir string) []string {
	t.Helper()

	var names []string
	require.NoError(t, filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		names = append(names, path)
		return err
	}))

	return names
}

func TestTheToolLintAndABuildGiveTheSameRefusalForEachKindOfFile(t *testing.T) {
	t.Parallel()

	dir, envrcRan := writeProjectThatNeedsGenerators(t)
	before := namesIn(t, dir)

	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil)
	session, err := client.Connect(context.Background(), &mcp.CommandTransport{Command: forgeIn(t, dir, "--mcp")}, nil)
	require.NoError(t, err)

	defer func() { _ = session.Close() }()

	linted := func(path string, unsaved ...string) LintOutput {
		arguments := map[string]any{"path": path}
		for _, text := range unsaved {
			arguments["text"] = text
		}

		answer, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "lint", Arguments: arguments})
		require.NoError(t, err)
		require.False(t, answer.IsError, "%+v", answer.Content)

		content, err := json.Marshal(answer.StructuredContent)
		require.NoError(t, err)

		var output LintOutput
		require.NoError(t, json.Unmarshal(content, &output))
		require.Empty(t, output.Warnings)

		return output
	}

	const (
		plantedInYAML = "top:\n  known: 1\n  planted: 2\n"
		planted       = "3:3: the key planted is unknown"
	)

	saved := func(name string) string {
		content, err := os.ReadFile(filepath.Join(dir, name))
		require.NoError(t, err)

		return string(content)
	}

	cases := []struct{ file, entry, text, want string }{
		{"wiring.yaml", "root", plantedInYAML, planted},
		{"e2e/cases.yaml", "e2e", plantedInYAML, planted},
		{"src/driver/cli/cli.yaml", "cli", plantedInYAML, planted},
		{"src/driver/lsp/lsp.yaml", "lsp", plantedInYAML, planted},
		{"src/driver/lsp/lsp.yaml", "lsp", "top:\n  oldstyle: 1\n", "1:1: the key oldstyle is unknown"},
		{"api/memo.v1.yaml", "rest", specOfTheProject + "top:\n  planted: 2\n", "7:3: the key planted is unknown"},
		{"api/memo.v1.yaml", "rest", specOfTheProject + "      nott: {}\n", `6:7: unsupported keyword "nott"`},
		{"src/driver/cli/forge-dev.yaml", "cli", saved("src/driver/cli/forge-dev.yaml") + "  packageNam: x\n", `10:3: unknown key "packageNam"`},
		{"forge.yaml", "cli", saved("forge.yaml") + "    planted: 1\n", `27:5: unknown key "planted"`},
	}

	for _, name := range []string{"wiring.yaml", "e2e/cases.yaml", "api/memo.v1.yaml", "src/driver/cli/forge-dev.yaml", "forge.yaml"} {
		require.Empty(t, linted(name, saved(name)).Findings, name)
	}

	onlyFinding := func(file string, output LintOutput) string {
		require.Len(t, output.Findings, 1, file)
		require.Equal(t, file, output.Findings[0].Path)

		return fmt.Sprintf("%d:%d: %s", output.Findings[0].Line, output.Findings[0].Column, output.Findings[0].Message)
	}

	for _, test := range cases {
		require.Contains(t, onlyFinding(test.file, linted(test.file, test.text)), test.want, test.file)
	}

	require.Equal(t, before, namesIn(t, dir), "the tool lint writes nothing and never runs a test stage")
	require.NoFileExists(t, envrcRan, "the tool lint never runs .envrc")

	const wrongByte = "# \xff\n"

	for _, file := range []string{"api/memo.v1.yaml", "src/driver/rest/forge-dev.yaml"} {
		want := fmt.Sprintf("%d:1: yaml: invalid leading UTF-8 octet", strings.Count(saved(file), "\n")+1)
		cases = append(cases, struct{ file, entry, text, want string }{file, "rest", saved(file) + wrongByte, want})
	}

	for _, test := range cases {
		original := saved(test.file)
		require.NoError(t, os.WriteFile(filepath.Join(dir, test.file), []byte(test.text), 0o600))

		found := onlyFinding(test.file, linted(test.file))
		require.Contains(t, found, test.want, "%s after a save", test.file)

		output, err := forgeIn(t, dir, "build", test.entry).CombinedOutput()
		require.Error(t, err)
		require.Contains(t, string(output), test.file+":"+found)
		require.NoError(t, os.WriteFile(filepath.Join(dir, test.file), []byte(original), 0o600))
	}

	output, err := forgeIn(t, dir, "build").CombinedOutput()
	require.NoError(t, err, "%s", output)
}
