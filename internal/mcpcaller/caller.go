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
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/alexandremahdhaoui/forge/internal/adapter/engineadapter"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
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

	ctx := context.Background()

	engine, err := engineadapter.Connect(ctx, mcputil.EngineCommand(cmd), c.forgeVersion)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MCP server %s %v: %w", command, args, err)
	}
	defer engine.Close()

	arguments, err := toArguments(params)
	if err != nil {
		return nil, fmt.Errorf("encoding arguments for %s: %w", toolName, err)
	}

	answer, err := engine.Call(ctx, toolName, arguments)

	var refusal *engineadapter.Refusal
	if errors.As(err, &refusal) {
		return nil, &RefusedCall{Message: refusal.Text}
	}

	return answer, err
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
