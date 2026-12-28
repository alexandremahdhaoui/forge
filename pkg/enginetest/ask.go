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

package enginetest

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type answer struct {
	isError    bool
	text       string
	structured string
	stderr     string
}

func (a answer) everything() string {
	return strings.Join([]string{a.text, a.structured, a.stderr}, "\n")
}

func start(t *testing.T, engine Engine, dir string) (*mcp.ClientSession, *bytes.Buffer) {
	t.Helper()

	var stderr bytes.Buffer

	cmd := exec.CommandContext(t.Context(), engine.BinaryPath, "--mcp")
	cmd.Dir = dir
	cmd.Env = os.Environ()
	cmd.Stderr = &stderr

	session, err := mcp.NewClient(&mcp.Implementation{Name: "enginetest", Version: "v1"}, nil).
		Connect(t.Context(), mcputil.EngineCommand(cmd), nil)
	require.NoError(t, err, "starting the engine %s", engine.Name)

	return session, &stderr
}

func ask(t *testing.T, engine Engine, dir, tool string, arguments map[string]any) answer {
	t.Helper()

	session, stderr := start(t, engine, dir)
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	_ = session.Close()
	require.NoError(t, err, "calling the tool %s of the engine %s\n%s", tool, engine.Name, stderr)

	structured, err := json.Marshal(result.StructuredContent)
	require.NoError(t, err)

	var text strings.Builder

	for _, content := range result.Content {
		if part, isText := content.(*mcp.TextContent); isText {
			text.WriteString(part.Text)
		}
	}

	return answer{isError: result.IsError, text: text.String(), structured: string(structured), stderr: stderr.String()}
}
