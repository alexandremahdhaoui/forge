//go:build e2e || unit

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

package testrunner

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
)

type jsonRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      int         `json:"id"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params"`
}

type jsonRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonRPCError   `json:"error,omitempty"`
}

type jsonRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type callToolResult struct {
	Content    []callToolContent `json:"content"`
	Structured map[string]any    `json:"structuredContent"`
	IsError    bool              `json:"isError"`
}

type callToolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func ExecuteMCPStep(binary string, step Step, data *TemplateData) (map[string]interface{}, error) {
	var renderedInput map[string]interface{}
	if step.Input != nil {
		var err error
		renderedInput, err = RenderMapValues(step.Input, data)
		if err != nil {
			return nil, fmt.Errorf("mcp step %q: rendering input: %w", step.Tool, err)
		}
	}

	cmd := exec.Command(binary, "--mcp")
	cmd.Env = environmentOf(data)
	if data.CWD != "" {
		cmd.Dir = data.CWD
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp step %q: creating stdin pipe: %w", step.Tool, err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("mcp step %q: creating stdout pipe: %w", step.Tool, err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("mcp step %q: starting subprocess: %w", step.Tool, err)
	}

	reader := bufio.NewReader(stdout)

	initReq := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      1,
		Method:  "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"clientInfo": map[string]interface{}{
				"name":    "forge-e2e-test",
				"version": "1.0.0",
			},
		},
	}

	if err := sendRequest(stdin, initReq); err != nil {
		cleanupProcess(stdin, cmd)
		return nil, fmt.Errorf("mcp step %q: sending initialize: %w", step.Tool, err)
	}

	if _, err := readResponse(reader); err != nil {
		cleanupProcess(stdin, cmd)
		return nil, fmt.Errorf("mcp step %q: reading initialize response: %w", step.Tool, err)
	}

	if _, err := io.WriteString(stdin, `{"jsonrpc":"2.0","method":"notifications/initialized"}`+"\n"); err != nil {
		cleanupProcess(stdin, cmd)
		return nil, fmt.Errorf("mcp step %q: sending initialized: %w", step.Tool, err)
	}

	callReq := jsonRPCRequest{
		JSONRPC: "2.0",
		ID:      2,
		Method:  "tools/call",
		Params: map[string]interface{}{
			"name":      step.Tool,
			"arguments": renderedInput,
		},
	}

	if err := sendRequest(stdin, callReq); err != nil {
		cleanupProcess(stdin, cmd)
		return nil, fmt.Errorf("mcp step %q: sending tools/call: %w", step.Tool, err)
	}

	resp, err := readResponse(reader)
	if err != nil {
		cleanupProcess(stdin, cmd)
		return nil, fmt.Errorf("mcp step %q: reading tools/call response: %w", step.Tool, err)
	}

	_ = stdin.Close()
	_ = cmd.Wait()

	if resp.Error != nil {
		return nil, fmt.Errorf("mcp step %q: JSON-RPC error %d: %s",
			step.Tool, resp.Error.Code, resp.Error.Message)
	}

	return extractMCPResult(resp.Result, step.Tool)
}

func sendRequest(w io.Writer, req jsonRPCRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshaling request: %w", err)
	}
	data = append(data, '\n')
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("writing request: %w", err)
	}
	return nil
}

func readResponse(r *bufio.Reader) (*jsonRPCResponse, error) {
	line, err := r.ReadBytes('\n')
	if err != nil {
		return nil, fmt.Errorf("reading response line: %w", err)
	}

	var resp jsonRPCResponse
	if err := json.Unmarshal(line, &resp); err != nil {
		return nil, fmt.Errorf("a line between the messages is no message of the protocol: %q: %w", line, err)
	}

	return &resp, nil
}

func extractMCPResult(raw json.RawMessage, tool string) (map[string]interface{}, error) {
	var tr callToolResult
	if err := json.Unmarshal(raw, &tr); err != nil {
		return nil, fmt.Errorf("mcp step %q: parsing tool result: %w", tool, err)
	}

	result := map[string]interface{}{}

	for _, c := range tr.Content {
		if c.Type != "text" {
			continue
		}

		var parsed map[string]interface{}
		if err := json.Unmarshal([]byte(c.Text), &parsed); err != nil || parsed == nil {
			parsed = map[string]interface{}{"text": c.Text}
		}

		result = parsed

		break
	}

	result["isError"] = tr.IsError
	result["structured"] = tr.Structured

	return result, nil
}

func cleanupProcess(stdin io.WriteCloser, cmd *exec.Cmd) {
	_ = stdin.Close()
	_ = cmd.Wait()
}
