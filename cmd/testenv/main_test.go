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
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
)

const (
	runAsAnEngineThatDies         = "TESTENV_TEST_RUNS_AS_AN_ENGINE_THAT_DIES"
	runAsAnEngineThatAnswersAfter = "TESTENV_TEST_RUNS_AS_AN_ENGINE_THAT_ANSWERS_AFTER"
	runAsAnEngineThatHangsIn      = "TESTENV_TEST_RUNS_AS_AN_ENGINE_THAT_HANGS_IN"
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(runAsAnEngineThatDies) == "true":
		dieDuringTheCreate()
	case os.Getenv(runAsAnEngineThatAnswersAfter) != "":
		pause, _ := time.ParseDuration(os.Getenv(runAsAnEngineThatAnswersAfter))
		runEngine(func() { time.Sleep(pause) }, func() {})
	case os.Getenv(runAsAnEngineThatHangsIn) != "":
		directory := os.Getenv(runAsAnEngineThatHangsIn)
		runEngine(func() { hangWithAChild(directory) }, func() {
			_ = os.WriteFile(filepath.Join(directory, "deleted"), nil, 0o600)
		})
	}

	os.Exit(allowlisttest.RunWithAllowedFixtures(m))
}

func runEngine(create, remove func()) {
	server := mcpserver.New("engine", "1")

	for name, act := range map[string]func(){"config-validate": func() {}, "create": create, "delete": remove} {
		mcpserver.RegisterTool(server, &mcp.Tool{Name: name}, func(context.Context, *mcp.CallToolRequest, map[string]any) (*mcp.CallToolResult, any, error) {
			act()
			return nil, map[string]any{"valid": true}, nil
		})
	}

	_ = server.RunDefault()

	os.Exit(0)
}

func hangWithAChild(directory string) {
	child := exec.Command("sleep", "300")
	if err := child.Start(); err != nil {
		os.Exit(1)
	}

	unfinished := filepath.Join(directory, "unfinished")
	_ = os.WriteFile(unfinished, []byte(strconv.Itoa(child.Process.Pid)), 0o600)
	_ = os.Rename(unfinished, filepath.Join(directory, "child"))
	_ = child.Wait()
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
