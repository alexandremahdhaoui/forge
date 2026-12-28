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
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
	"github.com/alexandremahdhaoui/forge/pkg/process"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var errEngineNotStarted = errors.New("the engine did not start")

type engineInvocation struct {
	command string
	args    []string
	dir     string
}

func callMCPEngine(ctx context.Context, engine engineInvocation, toolName string, params interface{}) (interface{}, error) {
	cmd := process.CommandThatEndsWith(ctx, engine.command, append(slices.Clone(engine.args), "--mcp")...)
	cmd.Env = os.Environ()
	cmd.Dir = engine.dir
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "testenv-client",
		Version: "v1.0.0",
	}, nil)

	session, err := client.Connect(ctx, mcputil.EngineCommand(cmd), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to connect to MCP server %s %v: %w", errEngineNotStarted, engine.command, engine.args, err)
	}
	defer func() { _ = session.Close() }()

	arguments, ok := params.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("calling %s: params must be a map[string]any, got %T", toolName, params)
	}

	if toolName == "delete" {
		arguments, err = argumentsOfDelete(ctx, session, arguments)
		if err != nil {
			return nil, err
		}
	}

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: arguments,
	})
	if err != nil {
		return nil, fmt.Errorf("MCP tool call failed: %w", err)
	}

	if result.IsError {
		errMsg := "unknown error"
		if len(result.Content) > 0 {
			if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
				errMsg = textContent.Text
			}
		}
		return nil, fmt.Errorf("operation failed: %s", errMsg)
	}

	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}

	return nil, nil
}

func argumentsOfDelete(ctx context.Context, session *mcp.ClientSession, arguments map[string]any) (map[string]any, error) {
	accepted := map[string]any{"testID": nil, "metadata": nil}

	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			return nil, fmt.Errorf("asking the engine for the fields of its tool delete: %w", err)
		}

		if schema, ok := tool.InputSchema.(map[string]any); ok && tool.Name == "delete" {
			fields, _ := schema["properties"].(map[string]any)
			maps.Copy(accepted, fields)
		}
	}

	arguments = maps.Clone(arguments)
	maps.DeleteFunc(arguments, func(name string, _ any) bool {
		_, known := accepted[name]
		return !known
	})

	return arguments, nil
}

func resolveEngineURI(engineURI string) (engineInvocation, error) {
	inv, err := engineresolver.ResolveForgeURI(engineURI, getVersion())
	if err != nil {
		return engineInvocation{}, fmt.Errorf("resolving engine %s: %w", engineURI, err)
	}

	return engineInvocation{command: inv.Command, args: inv.Args, dir: inv.Dir}, nil
}

type testenvCommands struct {
	callEngine func(ctx context.Context, engineURI string, toolName string, params map[string]any) (interface{}, error)
}

func newTestenvCommands() *testenvCommands {
	return &testenvCommands{callEngine: invokeEngineTool}
}

func invokeEngineTool(ctx context.Context, engineURI string, toolName string, params map[string]any) (interface{}, error) {
	engine, err := resolveEngineURI(engineURI)
	if err != nil {
		return nil, fmt.Errorf("%w: failed to resolve engine %s: %w", errEngineNotStarted, engineURI, err)
	}

	return callMCPEngine(ctx, engine, toolName, params)
}
