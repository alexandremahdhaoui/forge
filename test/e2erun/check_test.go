//go:build e2erun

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

package e2erun

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func TestTheToolCheckAndForgeFactoryGiveTheSameRefusalForForgeFactoryYaml(t *testing.T) {
	u := newUniverse(t)
	valid := factoryYaml(map[string]string{"tool-a": "git@example.com:x/tool-a.git"}, "", false)

	for name, test := range map[string]struct {
		text string
		line int
	}{
		"a valid file":         {valid, 0},
		"an unknown key":       {valid + "\nmembrs: []\n", 1},
		"a broken indentation": {"version: \"1\"\nname: x\n  repos: []\n", 3},
	} {
		dir := filepath.Join(u.root, strings.ReplaceAll(name, " ", "-"))
		u.writeRepo(filepath.Base(dir), map[string]string{"forge-factory.yaml": test.text})

		forge := exec.Command(filepath.Join(u.bin, "forge"), "--mcp")
		forge.Dir = dir
		forge.Env = u.env()

		session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil).
			Connect(context.Background(), &mcp.CommandTransport{Command: forge}, nil)
		require.NoError(t, err)

		answer, err := session.CallTool(context.Background(), &mcp.CallToolParams{
			Name: "check", Arguments: map[string]any{"path": "forge-factory.yaml"},
		})
		require.NoError(t, err)
		require.NoError(t, session.Close())
		require.False(t, answer.IsError, "%s: %+v", name, answer.Content)

		content, err := json.Marshal(answer.StructuredContent)
		require.NoError(t, err)

		var output struct {
			Findings []struct {
				Path    string
				Line    int
				Message string
			}
		}
		require.NoError(t, json.Unmarshal(content, &output))

		validated := u.run(dir, nil, "forge", "factory", "validate")

		if test.line == 0 {
			require.Empty(t, output.Findings, name)
			require.Zero(t, validated.code, validated.stderr)

			continue
		}

		require.Len(t, output.Findings, 1, name)
		require.Equal(t, "forge-factory.yaml", output.Findings[0].Path)
		require.Equal(t, test.line, output.Findings[0].Line, output.Findings[0].Message)
		require.Contains(t, validated.stderr, output.Findings[0].Message, name)
	}
}
