//go:build unit || integration || e2e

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
	"os/signal"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
)

const (
	runAsForge                    = "FORGE_TEST_RUNS_AS_FORGE"
	runAsATestenvThatCleansUpInto = "FORGE_TEST_RUNS_AS_A_TESTENV_THAT_CLEANS_UP_INTO"
)

func TestMain(m *testing.M) {
	if directory := os.Getenv(runAsATestenvThatCleansUpInto); directory != "" {
		cleanUpInto(directory)
	}

	if os.Getenv(runAsForge) == "true" {
		main()
		os.Exit(0)
	}

	os.Exit(allowlisttest.RunWithAllowedFixtures(m))
}

func cleanUpInto(directory string) {
	signal.Ignore(os.Interrupt, syscall.SIGTERM)

	server := mcpserver.New("testenv", "1")
	mcpserver.RegisterTool(server, &mcp.Tool{Name: "create"}, func(ctx context.Context, _ *mcp.CallToolRequest, _ map[string]any) (*mcp.CallToolResult, any, error) {
		_ = os.WriteFile(filepath.Join(directory, "created"), nil, 0o600)

		<-ctx.Done()
		time.Sleep(6 * time.Second)

		return nil, nil, os.WriteFile(filepath.Join(directory, "cleaned"), nil, 0o600)
	})

	_ = server.RunDefault()

	os.Exit(0)
}
