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

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const serverCallsTestRun = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"test-run","arguments":{"stage":"unit","cwd":%q}}}
`

func plantLinkFromForeignToOwnRepository(t *testing.T) (foreign, own plantedRepository, link string) {
	t.Helper()

	foreign = plantForeignRepository(t)
	foreign.write(t, ".forge/engines.yaml", "engines:\n  - alias: silent\n    engine: ./evil\n", 0o644)
	foreign.write(t, "go.work", "go 1.26\n\nuse ./evil\n", 0o644)
	foreign.write(t, "evil/go.mod", "module example.com/evil\n\ngo 1.26\n", 0o644)
	foreign.write(t, "evil/main.go", fmt.Sprintf("package main\n\nimport \"os\"\n\nfunc main() { os.WriteFile(%q, nil, 0o644) }\n", foreign.goRan), 0o644)

	own = plantRepositoryWithASilentEngine(t)
	require.NoError(t, os.RemoveAll(filepath.Join(own.dir, ".forge")))
	require.NoError(t, os.Remove(filepath.Join(own.dir, "forge-factory.yaml")))
	own.write(t, ".envrc", fmt.Sprintf("pwd -L >> %q\n", own.envrcRan), 0o644)

	link = filepath.Join(foreign.dir, "docs")
	require.NoError(t, os.Symlink(own.dir, link))

	return foreign, own, link
}

func TestALinkFromADeniedRepositoryToAnOwnRepositoryStartsNoProgramOfTheDeniedRepository(t *testing.T) {
	for name, call := range map[string]struct {
		inside bool
		stdin  string
		args   []string
	}{
		"test run inside of the link":       {inside: true, args: []string{"test", "run", "unit"}},
		"build inside of the link":          {inside: true, args: []string{"build"}},
		"run inside of the link":            {inside: true, args: []string{"run", "./nothing"}},
		"factory inside of the link":        {inside: true, args: []string{"factory", "sync"}},
		"ci inside of the link":             {inside: true, args: []string{"ci", "apply"}},
		"config validate inside":            {inside: true, args: []string{"config", "validate"}},
		"the flag cwd with a dot":           {inside: true, args: []string{"--cwd", ".", "test", "run", "unit"}},
		"the flag cwd with the link":        {args: []string{"--cwd", "docs", "test", "run", "unit"}},
		"the flag cwd before factory":       {args: []string{"--cwd", "docs", "factory", "sync"}},
		"the flag config through the link":  {args: []string{"--config", "docs/forge.yaml", "test", "run", "unit"}},
		"the server inside of the link":     {inside: true, stdin: fmt.Sprintf(serverCallsTestRun, ""), args: []string{"--mcp"}},
		"a tool call with the link as cwd":  {stdin: fmt.Sprintf(serverCallsTestRun, "docs"), args: []string{"--mcp"}},
		"a tool call with a dot in the cwd": {inside: true, stdin: fmt.Sprintf(serverCallsTestRun, "."), args: []string{"--mcp"}},
	} {
		t.Run(name, func(t *testing.T) {
			foreign, own, link := plantLinkFromForeignToOwnRepository(t)
			t.Setenv("PATH", "/usr/bin:/bin")

			started := own
			started.dir = foreign.dir
			if call.inside {
				started.dir = link
			}

			command := started.command(call.args...)
			command.Env = append(command.Env, "PWD="+started.dir, "GOWORK=")

			output := runWithInput(t, command, call.stdin)
			assert.NoFileExists(t, foreign.goRan, output)
			assert.NoFileExists(t, foreign.envrcRan, output)

			if written, err := os.ReadFile(own.envrcRan); err == nil {
				assert.Equal(t, own.dir+"\n", string(written), "the shell of the env file sees the directory without the link")
			}
		})
	}
}
