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

package mcpserver_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

const (
	servesVariable = "FORGE_TEST_SERVES"
	servesForge    = "forge"
	servesAgents   = "agents"
)

type words struct {
	Text string `json:"text"`
}

func TestMain(m *testing.M) {
	server := mcpserver.New("echo", "v1")
	mcpserver.RegisterTool(server, &mcp.Tool{Name: "echo", Description: "echo"},
		func(_ context.Context, _ *mcp.CallToolRequest, in words) (*mcp.CallToolResult, any, error) {
			return nil, in, nil
		})

	switch os.Getenv(servesVariable) {
	case servesForge:
		exitWith(server.RunDefault())
	case servesAgents:
		exitWith(server.RunForAgents(context.Background()))
	default:
		os.Exit(m.Run())
	}
}

func exitWith(err error) {
	if err != nil {
		os.Exit(1)
	}

	os.Exit(0)
}

func echo(t *testing.T, serves, text string) (string, string, error) {
	t.Helper()

	var stderr bytes.Buffer

	command := exec.CommandContext(t.Context(), os.Args[0])
	command.Env = append(os.Environ(), servesVariable+"="+serves)
	command.Stderr = &stderr

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "v1"}, nil).
		Connect(t.Context(), mcputil.EngineCommand(command), nil)
	require.NoError(t, err)

	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "echo", Arguments: words{Text: text}})
	_ = session.Close()

	if err != nil {
		return "", stderr.String(), err
	}

	fields, isObject := result.StructuredContent.(map[string]any)
	require.True(t, isObject)

	return fields["text"].(string), stderr.String(), nil
}

func TestAnEngineReadsAndAnswersMoreThanTheMCPLibraryAllowsByDefault(t *testing.T) {
	large := strings.Repeat("a", mcp.DefaultMaxLineLength+1)

	got, stderr, err := echo(t, servesForge, large)
	require.NoError(t, err, stderr)
	require.True(t, got == large, "the engine answered %d of %d bytes", len(got), len(large))
}

func TestAProgramForAgentsRefusesALineAboveTheLimitAndNamesTheLimit(t *testing.T) {
	got, _, err := echo(t, servesAgents, "short")
	require.NoError(t, err)
	require.Equal(t, "short", got)

	_, stderr, err := echo(t, servesAgents, strings.Repeat("a", mcp.DefaultMaxLineLength+1))
	require.Error(t, err)
	require.Contains(t, stderr, "a line of the agent has more than 16777216 bytes: ")
}

func TestAProgramForAgentsNamesTheLimitOnlyForALongLine(t *testing.T) {
	var stderr bytes.Buffer

	command := exec.CommandContext(t.Context(), os.Args[0])
	command.Env = append(os.Environ(), servesVariable+"="+servesAgents)
	command.Stdin, command.Stderr = strings.NewReader("no JSON\n"), &stderr

	require.Error(t, command.Run())
	require.Contains(t, stderr.String(), "MCP server failed: invalid character")
	require.NotContains(t, stderr.String(), "16777216")
}
