//go:build unit || integration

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

package main

import (
	"context"
	"os"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
)

const runAsAnEngineThatDies = "TESTENV_TEST_RUNS_AS_AN_ENGINE_THAT_DIES"

func TestMain(m *testing.M) {
	if os.Getenv(runAsAnEngineThatDies) == "true" {
		dieDuringTheCreate()
	}

	os.Exit(allowlisttest.RunWithAllowedFixtures(m))
}

func dieDuringTheCreate() {
	server := mcpserver.New("dies", "1")
	mcpserver.RegisterTool(server, &mcp.Tool{Name: "create"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		os.Exit(1)
		return nil, nil, nil
	})

	_ = server.RunDefault()

	os.Exit(1)
}
