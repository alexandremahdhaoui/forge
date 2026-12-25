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
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const twoEnginesWithSpecs = `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://one
        spec:
          stateDir: /data/one
      - engine: forge://two
        spec:
          stateDir: "{{.Env.ONE}}/two"
          size: 3
test:
  - name: integration
    runner: forge://go-test
    testenv: alias://setup
`

type recordedInputs map[engineCall]map[string]any

func (r recordedInputs) commands(t *testing.T, answers map[engineCall]any) *testenvCommands {
	t.Helper()

	return &testenvCommands{callEngine: func(_ context.Context, engine, tool string, params map[string]any) (any, error) {
		written, err := json.Marshal(params)
		require.NoError(t, err)

		var inputs map[string]any
		require.NoError(t, json.Unmarshal(written, &inputs))
		r[engineCall{engine, tool}] = inputs

		if err, failed := answers[engineCall{engine, tool}].(error); failed {
			return nil, err
		}

		if answer, isComputed := answers[engineCall{engine, tool}].(func(map[string]any) any); isComputed {
			return answer(inputs), nil
		}

		return answers[engineCall{engine, tool}], nil
	}}
}

func answersOfTwoEngines() map[engineCall]any {
	return map[engineCall]any{
		{"forge://one", "create"}: map[string]any{
			"metadata": map[string]any{"cluster": "first"},
			"env":      map[string]any{"ONE": "/tmp/one"},
		},
		{"forge://two", "create"}: map[string]any{
			"metadata": map[string]any{"cluster": "second"},
			"env":      map[string]any{"ONE": "/tmp/changed"},
		},
	}
}

func projectOf(t *testing.T, forgeYAML string) string {
	t.Helper()

	directory, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	t.Chdir(directory)
	require.NoError(t, os.WriteFile("forge.yaml", []byte(forgeYAML), 0o644))

	return directory
}

func TestDeleteReceivesWhatCreateReceivedAndReturned(t *testing.T) {
	directory := projectOf(t, twoEnginesWithSpecs)
	inputs := recordedInputs{}
	commands := inputs.commands(t, answersOfTwoEngines())

	testID, err := commands.cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	require.NoError(t, commands.cmdDelete(testID))

	for engine, cluster := range map[string]string{"forge://one": "first", "forge://two": "second"} {
		want := inputs[engineCall{engine, "create"}]
		assert.Equal(t, directory, want["rootDir"])
		want["metadata"] = map[string]any{"cluster": cluster}
		assert.Equal(t, want, inputs[engineCall{engine, "delete"}], engine)
	}

	assert.Equal(t, map[string]any{"stateDir": "/tmp/one/two", "size": 3.0}, inputs[engineCall{"forge://two", "delete"}]["spec"])
	assert.Equal(t, map[string]any{"ONE": "/tmp/one"}, inputs[engineCall{"forge://two", "delete"}]["env"])
}

func TestDeleteAfterAFailedCreateReceivesWhatCreateReceived(t *testing.T) {
	projectOf(t, twoEnginesWithSpecs)

	answers := answersOfTwoEngines()
	answers[engineCall{"forge://two", "create"}] = errors.New("two broke in the middle")
	answers[engineCall{"forge://two", "delete"}] = errors.New("two refuses at first")

	first := recordedInputs{}
	_, err := first.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.ErrorContains(t, err, "two broke in the middle")
	assert.Equal(t, first[engineCall{"forge://two", "create"}], first[engineCall{"forge://two", "delete"}])

	later := recordedInputs{}
	require.NoError(t, later.commands(t, nil).cmdDelete(singleRecordedEnvironment(t, "artifact-store.yaml").ID))
	assert.Equal(t, first[engineCall{"forge://two", "create"}], later[engineCall{"forge://two", "delete"}])
	assert.NotContains(t, later, engineCall{"forge://one", "delete"})
}

func TestAnEnvironmentThatAnOlderForgeRecordedIsStillDeleted(t *testing.T) {
	projectOf(t, twoEnginesWithSpecs)
	writeRecordedEnvironment(t, "artifact-store.yaml", "old", "    subengines:\n      - forge://one\n      - forge://two\n    metadata:\n      cluster: first\n")

	inputs := recordedInputs{}
	require.NoError(t, inputs.commands(t, nil).cmdDelete("old"))
	assert.Len(t, inputs, 2)
	assert.Equal(t, map[string]any{"cluster": "first"}, inputs[engineCall{"forge://one", "delete"}]["metadata"])
	assertNoRecordedEnvironment(t, "artifact-store.yaml")
}

func TestAnEnvironmentOfAnEngineThatLeftForgeNamesTheOlderForgeAndKeepsItsRecord(t *testing.T) {
	projectOf(t, twoEnginesWithSpecs)
	const engine = "forge://github.com/alexandremahdhaoui/forge/cmd/test-report"

	writeRecordedEnvironment(t, "artifact-store.yaml", "old", "    subengines:\n      - "+engine+"\n")

	err := newTestenvCommands().cmdDelete("old")
	require.ErrorContains(t, err, "the repository forge has no engine test-report")
	require.ErrorContains(t, err, "delete a test environment of an older forge with that older forge first")
	assert.Equal(t, engine, singleRecordedEnvironment(t, "artifact-store.yaml").Subengines[0].Engine)
}

func TestAnEnvironmentOfAStageThatLeftForgeYAMLIsStillDeletedByItsEngines(t *testing.T) {
	directory := projectOf(t, twoEnginesWithSpecs)
	inputs := recordedInputs{}
	commands := inputs.commands(t, answersOfTwoEngines())

	testID, err := commands.cmdCreate(t.Context(), "integration")
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(directory, "forge.yaml"), []byte("name: test-project\nartifactStorePath: artifact-store.yaml\n"), 0o644))
	require.NoError(t, commands.cmdDelete(testID))
	assert.Contains(t, inputs, engineCall{"forge://one", "delete"})
	assert.Contains(t, inputs, engineCall{"forge://two", "delete"})
}

func TestAWrongSpecOfAnyEngineCreatesNothingAndLeavesNoRecord(t *testing.T) {
	projectOf(t, `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://one
      - engine: forge://two
        spec:
          sise: 3
test:
  - name: integration
    runner: forge://go-test
    testenv: alias://setup
`)

	inputs := recordedInputs{}
	_, err := inputs.commands(t, map[engineCall]any{
		{"forge://two", "config-validate"}: map[string]any{
			"valid":  false,
			"errors": []any{map[string]any{"field": "spec.sise", "message": "unknown key, did you mean size"}},
		},
	}).cmdCreate(t.Context(), "integration")

	require.EqualError(t, err, "the spec of forge://two is wrong, so nothing was created: spec.sise: unknown key, did you mean size")
	assert.NotContains(t, inputs, engineCall{"forge://one", "create"})
	assert.NoFileExists(t, "artifact-store.yaml")
	assert.NoDirExists(t, ".forge")
}

func TestAMistakeInASpecWithATemplateIsReportedByCreateAndNotBefore(t *testing.T) {
	projectOf(t, twoEnginesWithSpecs)

	answers := answersOfTwoEngines()
	answers[engineCall{"forge://two", "config-validate"}] = map[string]any{
		"valid":  false,
		"errors": []any{map[string]any{"field": "spec.stateDir", "message": "a directory starts with a slash"}},
	}

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Contains(t, inputs, engineCall{"forge://two", "create"})
}

func TestAnEngineReceivesOnlyTheFieldsThatItsDeleteNames(t *testing.T) {
	type olderDeleteInput struct {
		TestID   string            `json:"testID"`
		Metadata map[string]string `json:"metadata"`
	}

	arguments := map[string]any{
		"testID":   "a",
		"metadata": map[string]string{},
		"stage":    "integration",
		"tmpDir":   "/tmp",
		"rootDir":  "/",
		"env":      map[string]string{"A": "b"},
		"spec":     map[string]any{"size": 3},
	}

	t.Run("an engine of this version", func(t *testing.T) {
		assert.Equal(t, arguments, argumentsFor[engineframework.DeleteInput](t, arguments))
	})

	t.Run("an engine of an older version", func(t *testing.T) {
		assert.Equal(t, map[string]any{"testID": "a", "metadata": map[string]string{}}, argumentsFor[olderDeleteInput](t, arguments))
	})
}

func argumentsFor[Input any](t *testing.T, arguments map[string]any) map[string]any {
	t.Helper()

	server := mcp.NewServer(&mcp.Implementation{Name: "engine", Version: "v1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "delete"}, func(context.Context, *mcp.CallToolRequest, Input) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{}, nil, nil
	})

	ofTheServer, ofTheClient := mcp.NewInMemoryTransports()
	_, err := server.Connect(t.Context(), ofTheServer, nil)
	require.NoError(t, err)

	session, err := mcp.NewClient(&mcp.Implementation{Name: "forge", Version: "v1"}, nil).Connect(t.Context(), ofTheClient, nil)
	require.NoError(t, err)

	sent, err := argumentsOfDelete(t.Context(), session, arguments)
	require.NoError(t, err)

	answer, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "delete", Arguments: sent})
	require.NoError(t, err)
	assert.False(t, answer.IsError)

	return sent
}

func TestAResourceThatStaysKeepsItsRecordAndFailsTheDelete(t *testing.T) {
	projectOf(t, twoEnginesWithSpecs)

	answers := answersOfTwoEngines()
	testID, err := recordedInputs{}.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)

	env := singleRecordedEnvironment(t, "artifact-store.yaml")
	gone, stays := env.TmpDir, filepath.Join(t.TempDir(), "volume")+"/."
	require.NoError(t, os.Mkdir(filepath.Dir(stays), 0o755))

	env.ManagedResources = []string{stays, gone}
	require.NoError(t, recordEnvironment(forge.Spec{ArtifactStorePath: "artifact-store.yaml"}, env))

	first := recordedInputs{}
	require.ErrorContains(t, first.commands(t, answers).cmdDelete(testID), "removing the resource "+stays)
	assert.Contains(t, first, engineCall{"forge://one", "delete"})
	assert.NoDirExists(t, gone)
	assert.Equal(t, []string{stays}, singleRecordedEnvironment(t, "artifact-store.yaml").ManagedResources)

	second := recordedInputs{}
	require.Error(t, second.commands(t, answers).cmdDelete(testID))
	assert.Empty(t, second)
}
