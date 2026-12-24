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
	"os"
	"slices"

	"github.com/alexandremahdhaoui/forge/internal/adapter/enginedocumentadapter"
	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var runsToItsEnd = map[string]bool{"create": true, "delete": true}

func callMCPEngine(command string, args []string, toolName string, params interface{}) (interface{}, error) {
	ctx := callInProgress
	if runsToItsEnd[toolName] {
		ctx = context.Background()
	}

	cmd := cmdutil.CommandThatEndsWith(ctx, command, append(slices.Clone(args), "--mcp")...)
	cmd.Env = os.Environ()
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "forge-client",
		Version: "v1.0.0",
	}, nil)

	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MCP server %s %v: %w", command, args, err)
	}
	defer func() { _ = session.Close() }()

	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: params,
	})
	if err != nil {
		return nil, fmt.Errorf("MCP tool call failed: %w", err)
	}

	enginedocumentadapter.Keep(ctx, session, args)

	if result.IsError {
		errMsg := "unknown error"
		if len(result.Content) > 0 {
			if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
				errMsg = textContent.Text
			}
		}
		return nil, fmt.Errorf("build failed: %s", errMsg)
	}

	return result.StructuredContent, nil
}
