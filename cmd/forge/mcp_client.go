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
	"fmt"
	"math"
	"os"
	"slices"

	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const asLongAsTheCleanupTakes = math.MaxInt64

func callMCPEngine(command string, args []string, toolName string, params interface{}) (interface{}, error) {
	ctx, endOfTheProgram := callInProgress, callInProgress
	transport := &mcp.CommandTransport{}

	switch toolName {
	case "delete":
		ctx, endOfTheProgram = context.Background(), context.Background()
	case "create":
		stoppable, listenNoMore := cmdutil.UntilASignal(callInProgress)
		defer listenNoMore()

		if err := stoppable.Err(); err != nil {
			return nil, fmt.Errorf("creating the test environment: %w", err)
		}

		explainNoMore := context.AfterFunc(stoppable, func() {
			listenNoMore()
			fmt.Fprintln(os.Stderr, "Forge stops and deletes the unfinished test environment. A second Ctrl-C ends forge at once and leaves the rest for forge test delete-env.")
		})
		defer explainNoMore()

		ctx, endOfTheProgram = stoppable, context.Background()
		transport.TerminateDuration = asLongAsTheCleanupTakes
	}

	cmd := cmdutil.CommandThatEndsWith(endOfTheProgram, command, append(slices.Clone(args), "--mcp")...)
	cmd.Env = os.Environ()
	cmd.Stderr = os.Stderr
	transport.Command = cmd

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "forge-client",
		Version: "v1.0.0",
	}, nil)

	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MCP server %s %v: %w", command, args, err)
	}
	defer func() { _ = session.Close() }()

	// Convert params to map[string]any for CallTool
	var arguments map[string]any
	switch p := params.(type) {
	case map[string]any:
		arguments = p
	default:
		// If params is a struct, we need to convert it
		// For now, assume it's already in the right format
		arguments = params.(map[string]any)
	}

	// Call the tool
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: arguments,
	})
	if err != nil {
		return nil, fmt.Errorf("MCP tool call failed: %w", err)
	}

	// Check if result indicates an error
	if result.IsError {
		errMsg := "unknown error"
		if len(result.Content) > 0 {
			if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
				errMsg = textContent.Text
			}
		}
		return nil, fmt.Errorf("build failed: %s", errMsg)
	}

	// Return the structured content if available
	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}

	// If no structured content, return nil (caller should handle this)
	// This avoids returning the raw mcp.CallToolResult which would print as "&{...}"
	return nil, nil
}
