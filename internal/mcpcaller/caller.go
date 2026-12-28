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

package mcpcaller

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func toArguments(params interface{}) (map[string]any, error) {
	switch p := params.(type) {
	case nil:
		return map[string]any{}, nil
	case map[string]any:
		return p, nil
	}

	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}

	out := map[string]any{}

	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}

	return out, nil
}

type RefusedCall struct {
	Message string
}

func (e *RefusedCall) Error() string {
	return "tool call failed: " + e.Message
}

type Caller struct {
	forgeVersion string
}

func NewCaller(forgeVersion string) *Caller {
	return &Caller{forgeVersion: forgeVersion}
}

func (c *Caller) CallMCP(command string, args []string, toolName string, params interface{}) (interface{}, error) {
	cmdArgs := append(args, "--mcp")
	cmd := exec.Command(command, cmdArgs...)
	cmd.Env = os.Environ()
	cmd.Stderr = os.Stderr

	client := mcp.NewClient(&mcp.Implementation{
		Name:    "forge-parallel",
		Version: c.forgeVersion,
	}, nil)

	ctx := context.Background()
	session, err := client.Connect(ctx, mcputil.EngineCommand(cmd), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MCP server %s %v: %w", command, args, err)
	}
	defer func() { _ = session.Close() }()

	arguments, err := toArguments(params)
	if err != nil {
		return nil, fmt.Errorf("encoding arguments for %s: %w", toolName, err)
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
		return nil, &RefusedCall{Message: errMsg}
	}

	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}

	return nil, nil
}

func (c *Caller) ResolveEngine(engineURI string) (string, []string, error) {
	engineType, inv, err := engineresolver.ParseEngineURI(engineURI, c.forgeVersion)
	if err != nil {
		return "", nil, err
	}

	if engineType == engineresolver.EngineTypeAlias {
		return "", nil, fmt.Errorf("alias:// URIs not supported here; use a forge:// URI")
	}

	return inv.Command, inv.Args, nil
}
