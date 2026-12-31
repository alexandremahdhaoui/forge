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
	"errors"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var ErrNoTool = errors.New("the engine has no such tool")

type Refusal struct {
	Text string
}

func (r *Refusal) Error() string { return r.Text }

type Engine struct {
	session *mcp.ClientSession
}

func Connect(ctx context.Context, transport mcp.Transport, forgeVersion string) (*Engine, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "forge", Version: forgeVersion}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, err
	}

	return &Engine{session: session}, nil
}

func (e *Engine) Close() { _ = e.session.Close() }

func (e *Engine) Call(ctx context.Context, tool string, arguments any) (any, error) {
	result, err := e.session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		if _, isOffered, errOfTheList := e.FieldsOf(ctx, tool); errOfTheList == nil && !isOffered {
			err = fmt.Errorf("%w: %w", ErrNoTool, err)
		}

		return nil, fmt.Errorf("MCP tool call failed: %w", err)
	}

	if result.IsError {
		return nil, &Refusal{Text: textOf(result)}
	}

	return result.StructuredContent, nil
}

func (e *Engine) FieldsOf(ctx context.Context, name string) (fields map[string]any, isOffered bool, err error) {
	for tool, err := range e.session.Tools(ctx, nil) {
		if err != nil {
			return nil, false, err
		}

		if tool.Name == name {
			schema, _ := tool.InputSchema.(map[string]any)
			fields, _ = schema["properties"].(map[string]any)

			return fields, true, nil
		}
	}

	return nil, false, nil
}

func textOf(result *mcp.CallToolResult) string {
	if len(result.Content) > 0 {
		if content, isText := result.Content[0].(*mcp.TextContent); isText {
			return content.Text
		}
	}

	return "unknown error"
}
