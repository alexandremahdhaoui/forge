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

package engineadapter

import (
	"context"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type question struct {
	Stage string `json:"stage"`
}

type answer struct {
	Said string `json:"said"`
}

func connected(t *testing.T) *Engine {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "engine"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "echo"}, func(_ context.Context, _ *mcp.CallToolRequest, asked question) (*mcp.CallToolResult, answer, error) {
		return nil, answer{Said: asked.Stage}, nil
	})
	server.AddTool(&mcp.Tool{Name: "refuse", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: "the reason"}}}, nil
	})
	server.AddTool(&mcp.Tool{Name: "refuse-without-a-text", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{}}, nil
	})

	ofTheServer, ofTheClient := mcp.NewInMemoryTransports()

	session, err := server.Connect(t.Context(), ofTheServer, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })

	engine, err := Connect(t.Context(), ofTheClient, "v1.2.3")
	require.NoError(t, err)
	t.Cleanup(engine.Close)

	return engine
}

func TestACallGivesTheStructuredAnswerOfTheEngine(t *testing.T) {
	engine := connected(t)

	for name, arguments := range map[string]any{"a map": map[string]any{"stage": "unit"}, "a struct": question{Stage: "unit"}} {
		got, err := engine.Call(t.Context(), "echo", arguments)
		require.NoError(t, err, name)
		assert.Equal(t, map[string]any{"said": "unit"}, got, name)
	}
}

func TestARefusalOfAnEngineIsNoFailureOfTheConnection(t *testing.T) {
	engine := connected(t)

	for tool, want := range map[string]string{"refuse": "the reason", "refuse-without-a-text": "unknown error"} {
		_, err := engine.Call(t.Context(), tool, map[string]any{})

		var refusal *Refusal
		require.ErrorAs(t, err, &refusal, tool)
		assert.Equal(t, want, refusal.Text)
	}
}

func TestAMissingToolIsNamedAsMissing(t *testing.T) {
	engine := connected(t)

	_, err := engine.Call(t.Context(), "nope", map[string]any{})
	require.ErrorIs(t, err, ErrNoTool)

	_, err = engine.Call(t.Context(), "echo", map[string]any{"stage": 5})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoTool)
}

func TestTheFieldsOfAToolComeFromItsSchema(t *testing.T) {
	engine := connected(t)

	fields, isOffered, err := engine.FieldsOf(t.Context(), "echo")
	require.NoError(t, err)
	assert.True(t, isOffered)
	assert.Contains(t, fields, "stage")

	_, isOffered, err = engine.FieldsOf(t.Context(), "nope")
	require.NoError(t, err)
	assert.False(t, isOffered)
}
