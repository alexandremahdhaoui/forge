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

func TestAnErrorThatNoOtherLineShowsNeverDisappears(t *testing.T) {
	for name, failures := range map[string][]string{
		"errors without a line of a file": {"build failed for go-build: exit status 1", "build failed for go-build: exit status 1"},
		"errors of a linker below a repeated line": {
			"build failed for go-build: a: exit status 1\ninternal/x/x.go:3:5: undefined: y",
			"build failed for go-build: b: exit status 1\n# example.com/x/internal/x\ninternal/x/x.go:3:5: undefined: y\ncmd/b/main.go:4: missing return\nld: cannot find -lfoo",
		},
		"two modules with the same relative path": {
			"build failed for generic-builder: one: ./main.go:3:5: undefined: y",
			"build failed for generic-builder: two: ./main.go:3:5: undefined: y",
		},
		"two directories that differ before a space": {
			"Build failed: calling generator forge://example.com/gen: /work/first cake/controllers.yaml:3:5: unknown key",
			"Build failed: calling generator forge://example.com/gen: /work/second cake/controllers.yaml:3:5: unknown key",
		},
	} {
		require.Equal(t, failures, withoutRepeatedMistakes(failures), name)
	}

	repeated := "/cake/x.go:3:5: undefined: y"
	require.Equal(t,
		[]string{"a: " + repeated, "ld: cannot find -lfoo"},
		withoutRepeatedMistakes([]string{"a: " + repeated, repeated + "\nld: cannot find -lfoo"}))
	require.Equal(t, []string{repeated + "\n"}, withoutRepeatedMistakes([]string{repeated + "\n", repeated + "\n"}), "an empty line shows nothing more")
}
