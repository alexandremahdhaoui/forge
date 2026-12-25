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
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
)

func realEngine(ctx context.Context, _, tool string, params map[string]any) (any, error) {
	return callMCPEngine(ctx, engineInvocation{command: os.Args[0]}, tool, params)
}

func TestACreateHasNoTimeLimit(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	t.Setenv(runAsAnEngineThatAnswersAfter, "300ms")
	writeForgeSpec(t, workDir, filepath.Join(workDir, "artifact-store.yaml"), "alias://setup", "forge://one")

	commands := &testenvCommands{callEngine: func(ctx context.Context, engine, tool string, params map[string]any) (any, error) {
		_, limited := ctx.Deadline()
		assert.False(t, limited, tool)

		return realEngine(ctx, engine, tool, params)
	}}

	_, err := commands.cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
}

func TestAStopEndsAHangingEngineAtOnceAndDeletesWhatItCreated(t *testing.T) {
	for _, stop := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(stop.String(), func(t *testing.T) {
			workDir := t.TempDir()
			t.Chdir(workDir)
			t.Setenv(runAsAnEngineThatHangsIn, workDir)

			storePath := filepath.Join(workDir, "artifact-store.yaml")
			writeForgeSpec(t, workDir, storePath, "alias://setup", "forge://one")

			answer := make(chan error, 1)
			go func() {
				_, err := (&testenvCommands{callEngine: realEngine}).cmdCreate(t.Context(), "integration")
				answer <- err
			}()

			child := 0
			require.Eventually(t, func() bool {
				text, err := os.ReadFile(filepath.Join(workDir, "child"))
				if err == nil {
					child, err = strconv.Atoi(string(text))
				}

				return err == nil
			}, 30*time.Second, 10*time.Millisecond)
			t.Cleanup(func() { _ = syscall.Kill(child, syscall.SIGKILL) })

			stopped := time.Now()
			require.NoError(t, syscall.Kill(os.Getpid(), stop))

			select {
			case err := <-answer:
				require.ErrorContains(t, err, "failed to create with forge://one")
			case <-time.After(30 * time.Second):
				t.Fatal("the create still runs")
			}

			assert.Less(t, time.Since(stopped), 15*time.Second)
			assert.Eventually(t, func() bool { return !cmdutil.Runs(child) }, 5*time.Second, 10*time.Millisecond, "the child of the engine still runs")
			assert.FileExists(t, filepath.Join(workDir, "deleted"))
			assert.Empty(t, singleRecordedEnvironment(t, storePath).Subengines)
		})
	}
}

func TestAStopBetweenTwoEnginesDeletesTheFirstOne(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)

	storePath := filepath.Join(workDir, "artifact-store.yaml")
	writeForgeSpec(t, workDir, storePath, "alias://setup", "forge://one")

	ctx, stop := context.WithCancel(t.Context())
	registry, commands := installFakeEngineRegistry(t, nil)
	commands.callEngine = func(ctx context.Context, engine, tool string, params map[string]any) (any, error) {
		answer, err := registry.call(ctx, engine, tool, params)
		if tool == "create" {
			stop()
		}

		return answer, err
	}

	_, err := commands.cmdCreate(ctx, "integration")
	require.ErrorIs(t, err, context.Canceled)
	assert.Equal(t, []engineCall{{engine: "forge://one", tool: "create"}, {engine: "forge://one", tool: "delete"}}, registry.calls)
	assert.Empty(t, singleRecordedEnvironment(t, storePath).Subengines)
}
