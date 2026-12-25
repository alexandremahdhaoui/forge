//go:build unit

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
	"fmt"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

func TestAMistakeThatFourCellsReportStandsOnceInTheErrorsOfABuild(t *testing.T) {
	failures := make([]string, 4)
	for i := range failures {
		failures[i] = fmt.Sprintf(`Build failed: calling generator forge://example.com/gen-%d: /cake/controllers.yaml:3:5: unknown key "layrs"`, i)
	}

	ownMistake := `/cake/cli.yaml:1:1: unknown key "comands"`
	failures[2] += "\n" + ownMistake

	batch, _ := mcputil.FormatBatchResult("artifacts", nil, failures[:2])
	oneBatch := "build failed for forge://forge-dev: " + batch.Content[0].(*mcp.TextContent).Text

	require.Equal(t,
		[]string{"build failed for forge://forge-dev: Batch build completed with errors:\n" + failures[0], ownMistake},
		withoutRepeatedMistakes([]string{oneBatch, failures[2], failures[3]}))
}

func TestErrorsWithoutALineOfAFileAllStay(t *testing.T) {
	failures := []string{"build failed for go-build: exit status 1", "build failed for go-build: exit status 1"}
	require.Equal(t, failures, withoutRepeatedMistakes(failures))
}
