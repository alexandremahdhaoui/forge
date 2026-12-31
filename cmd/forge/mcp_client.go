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
	"math"
	"os"
	"slices"

	"github.com/alexandremahdhaoui/forge/internal/adapter/engineadapter"
	"github.com/alexandremahdhaoui/forge/internal/adapter/enginedocumentadapter"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
	"github.com/alexandremahdhaoui/forge/pkg/process"
)

const asLongAsTheCleanupTakes = math.MaxInt64

func callMCPEngine(command string, args []string, toolName string, params interface{}) (interface{}, error) {
	ctx, endOfTheProgram := callInProgress, callInProgress
	transport := mcputil.EngineCommand(nil)

	switch toolName {
	case "delete":
		ctx, endOfTheProgram = context.Background(), context.Background()
	case "create":
		stoppable, listenNoMore := process.UntilASignal(callInProgress)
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
	default:
		if runsAsACommand := callInProgress.Done() == nil; runsAsACommand {
			defer process.EndWithEveryChildAtASignal()()
		}
	}

	cmd := process.CommandThatEndsWith(endOfTheProgram, command, append(slices.Clone(args), "--mcp")...)
	cmd.Env = os.Environ()
	cmd.Stderr = os.Stderr
	transport.Command = cmd

	engine, err := engineadapter.Connect(ctx, transport, getVersion())
	if err != nil {
		return nil, fmt.Errorf("failed to connect to MCP server %s %v: %w", command, args, err)
	}
	defer engine.Close()

	answer, err := engine.Call(ctx, toolName, params)

	var refusal *engineadapter.Refusal
	if isRefused := errors.As(err, &refusal); err != nil && !isRefused {
		return nil, err
	}

	enginedocumentadapter.Keep(ctx, command, args)

	if refusal != nil {
		return nil, fmt.Errorf("build failed: %w", refusal)
	}

	return answer, nil
}
