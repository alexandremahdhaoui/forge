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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAStopDuringTheCreateOfAnEngineLeavesThisEngineOnTheRecordForTheDelete(t *testing.T) {
	for _, test := range []struct {
		name, testenv, stoppedIn string
		deleted                  []engineCall
	}{
		{
			"the second engine of an alias", "alias://setup", "forge://two",
			[]engineCall{{engine: "forge://two", tool: "delete"}, {engine: "forge://one", tool: "delete"}},
		},
		{
			"the first engine of an alias", "alias://setup", "forge://one",
			[]engineCall{{engine: "forge://one", tool: "delete"}},
		},
		{
			"an engine without an alias", "forge://one", "forge://one",
			[]engineCall{{engine: "forge://one", tool: "delete"}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			workDir := t.TempDir()
			t.Chdir(workDir)

			storePath := filepath.Join(workDir, "artifact-store.yaml")
			writeForgeSpec(t, workDir, storePath, test.testenv, "forge://one", "forge://two")

			var storeAtTheStop []byte
			stopped := &testenvCommands{callEngine: func(_ context.Context, engine, tool string, _ map[string]any) (any, error) {
				if engine == test.stoppedIn && tool == "create" {
					var err error
					storeAtTheStop, err = os.ReadFile(storePath)
					require.NoError(t, err)
				}

				return map[string]any{}, nil
			}}

			_, err := stopped.cmdCreate(t.Context(), "integration")
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(storePath, storeAtTheStop, 0o644))

			registry, commands := installFakeEngineRegistry(t, nil)
			require.NoError(t, commands.cmdDelete(singleRecordedEnvironment(t, storePath).ID))

			assert.Equal(t, test.deleted, registry.calls)
			assertNoRecordedEnvironment(t, storePath)
		})
	}
}

func TestAnEngineThatNeverStartedIsNotDeleted(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	storePath := filepath.Join(workDir, "artifact-store.yaml")
	writeForgeSpec(t, workDir, storePath, "alias://setup", "forge://one", "forge://two")

	registry, commands := installFakeEngineRegistry(t, map[engineCall]error{
		{engine: "forge://two", tool: "create"}: fmt.Errorf("resolving forge://two: %w", errEngineNotStarted),
	})

	_, err := commands.cmdCreate(t.Context(), "integration")
	require.ErrorIs(t, err, errEngineNotStarted)
	assert.Equal(t, []engineCall{
		{engine: "forge://one", tool: "create"},
		{engine: "forge://two", tool: "create"},
		{engine: "forge://one", tool: "delete"},
	}, registry.calls)
	assert.Empty(t, singleRecordedEnvironment(t, storePath).Subengines)
}

func TestAProgramThatIsNoEngineNeverStarted(t *testing.T) {
	_, err := callMCPEngine(t.Context(), engineInvocation{command: "true"}, "create", map[string]any{})
	require.ErrorIs(t, err, errEngineNotStarted)
	assert.ErrorContains(t, err, "true")
}

func TestAnEngineThatDiesDuringItsCreateStarted(t *testing.T) {
	t.Setenv(runAsAnEngineThatDies, "true")

	_, err := callMCPEngine(t.Context(), engineInvocation{command: os.Args[0]}, "create", map[string]any{})
	require.ErrorContains(t, err, "MCP tool call failed")
	assert.NotErrorIs(t, err, errEngineNotStarted)
}

func TestAnEngineThatDiedDuringItsCreateIsDeletedAgainUntilItsDeleteSucceeds(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	storePath := filepath.Join(workDir, "artifact-store.yaml")
	writeForgeSpec(t, workDir, storePath, "alias://setup", "forge://one", "forge://two")

	_, commands := installFakeEngineRegistry(t, map[engineCall]error{
		{engine: "forge://two", tool: "create"}: errors.New("connection closed"),
		{engine: "forge://two", tool: "delete"}: errors.New("the rollback failed"),
	})

	_, err := commands.cmdCreate(t.Context(), "integration")
	require.ErrorContains(t, err, "connection closed")
	require.ErrorContains(t, err, "the rollback failed")

	recorded := singleRecordedEnvironment(t, storePath)
	assertSubenginesEqual(t, recorded.Subengines, []string{"forge://two"})

	registry, commands := installFakeEngineRegistry(t, map[engineCall]error{
		{engine: "forge://two", tool: "delete"}: errors.New("still fails"),
	})
	require.ErrorContains(t, commands.cmdDelete(recorded.ID), "still fails")
	assert.Equal(t, []engineCall{{engine: "forge://two", tool: "delete"}}, registry.calls)
	assertSubenginesEqual(t, singleRecordedEnvironment(t, storePath).Subengines, []string{"forge://two"})

	registry, commands = installFakeEngineRegistry(t, nil)
	require.NoError(t, commands.cmdDelete(recorded.ID))
	assert.Equal(t, []engineCall{{engine: "forge://two", tool: "delete"}}, registry.calls)
	assertNoRecordedEnvironment(t, storePath)
}
