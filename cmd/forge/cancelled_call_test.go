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
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
)

func runWithInput(t *testing.T, command *exec.Cmd, input string) string {
	t.Helper()

	reader, writer, err := os.Pipe()
	require.NoError(t, err)
	command.Stdin = reader

	var output strings.Builder
	command.Stdout, command.Stderr = &output, &output
	require.NoError(t, command.Start())
	require.NoError(t, reader.Close())

	_, err = writer.WriteString(input)
	require.NoError(t, err)

	if input != "" {
		time.Sleep(2 * time.Second)
	}

	require.NoError(t, writer.Close())
	_ = command.Wait()

	return output.String()
}

func plantRepositoryWithAnEngineThatHangs(t *testing.T) (repository plantedRepository, grandchild string) {
	t.Helper()

	repository = plantRepositoryWithASilentEngine(t)
	grandchild = filepath.Join(filepath.Dir(repository.dir), "grandchild")

	repository.write(t, "engine/main.go", fmt.Sprintf(`package main

import (
	"os"
	"os/exec"
	"strconv"
)

func main() {
	child := exec.Command("sleep", "300")
	if err := child.Start(); err != nil {
		panic(err)
	}

	if err := os.WriteFile(%q, []byte(strconv.Itoa(child.Process.Pid)), 0o644); err != nil {
		panic(err)
	}

	_ = child.Wait()
}
`, grandchild), 0o644)

	return repository, grandchild
}

func processOf(t *testing.T, file string) int {
	t.Helper()

	var pid int

	require.Eventually(t, func() bool {
		text, err := os.ReadFile(file)
		if err != nil {
			return false
		}

		pid, err = strconv.Atoi(string(text))

		return err == nil
	}, 90*time.Second, 20*time.Millisecond, "the engine never started its child")

	return pid
}

func ended(pid int) func() bool {
	return func() bool { return !cmdutil.Runs(pid) }
}

func TestACancelledToolCallStopsEveryProgramItStartedAndFreesTheServer(t *testing.T) {
	repository, grandchild := plantRepositoryWithAnEngineThatHangs(t)
	t.Setenv("XDG_CONFIG_HOME", repository.configDir)
	t.Setenv("GOWORK", "off")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})

	go func() {
		defer close(done)

		_, _, _ = handleTestRunTool(ctx, nil, TestRunInput{Stage: "unit", CWD: repository.dir})
	}()

	pid := processOf(t, grandchild)
	cancel()

	select {
	case <-done:
	case <-time.After(20 * time.Second):
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatal("the cancelled call still runs")
	}

	assert.Eventually(t, ended(pid), 5*time.Second, 20*time.Millisecond, "the child of the engine still runs")

	_, _, err := handleListTool(context.Background(), nil, ListInput{CWD: repository.dir})
	assert.NoError(t, err)
}

func TestACancelledCallThatWaitsForItsTurnNeverStarts(t *testing.T) {
	leave, err := setupCWD(context.Background(), "")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	answer := make(chan error)

	go func() {
		leave, err := setupCWD(ctx, "")
		if err == nil {
			leave()
		}

		answer <- err
	}()

	cancel()
	leave()

	assert.ErrorIs(t, <-answer, context.Canceled)
}

func TestACancelledCallStartsNoFurtherEngineAndStillDeletesItsTestEnvironment(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	leave, err := setupCWD(ctx, "")
	require.NoError(t, err)

	defer leave()
	cancel()

	for tool, starts := range map[string]bool{"build": false, "run": false, "create": false, "delete": true} {
		mark := filepath.Join(t.TempDir(), tool)
		_, err := callMCPEngine("/bin/sh", []string{"-c", "touch " + mark}, tool, map[string]any{})
		assert.Error(t, err)

		if starts {
			assert.FileExists(t, mark)
		} else {
			assert.NoFileExists(t, mark)
		}
	}
}

func TestAStopDuringACreateWaitsForTheCleanup(t *testing.T) {
	for name, stop := range map[string]func(cancel func()) error{
		"a cancelled call": func(cancel func()) error { cancel(); return nil },
		"Ctrl-C":           func(func()) error { return syscall.Kill(os.Getpid(), syscall.SIGINT) },
	} {
		t.Run(name, func(t *testing.T) {
			directory := t.TempDir()
			t.Setenv(runAsATestenvThatCleansUpInto, directory)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			leave, err := setupCWD(ctx, "")
			require.NoError(t, err)

			defer leave()

			answer := make(chan error, 1)
			go func() {
				_, err := callMCPEngine(os.Args[0], nil, "create", map[string]any{})
				answer <- err
			}()

			require.Eventually(t, func() bool {
				_, err := os.Stat(filepath.Join(directory, "created"))
				return err == nil
			}, 30*time.Second, 10*time.Millisecond)
			require.NoError(t, stop(cancel))

			select {
			case err := <-answer:
				require.ErrorIs(t, err, context.Canceled)
				assert.FileExists(t, filepath.Join(directory, "cleaned"))
			case <-time.After(30 * time.Second):
				t.Fatal("the create still runs")
			}
		})
	}
}

func TestAStopOfTheServerEndsTheRunningStep(t *testing.T) {
	for _, stop := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(stop.String(), func(t *testing.T) {
			repository, grandchild := plantRepositoryWithAnEngineThatHangs(t)

			server := repository.command("--mcp")
			stdin, err := server.StdinPipe()
			require.NoError(t, err)
			require.NoError(t, server.Start())

			for _, message := range []string{
				`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
				`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
				`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"test-run","arguments":{"stage":"unit"}}}`,
			} {
				_, err := stdin.Write([]byte(message + "\n"))
				require.NoError(t, err)
			}

			pid := processOf(t, grandchild)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			require.NoError(t, server.Process.Signal(stop))

			gone := make(chan struct{})

			go func() {
				defer close(gone)

				_ = server.Wait()
			}()

			select {
			case <-gone:
			case <-time.After(20 * time.Second):
				_ = server.Process.Kill()
				t.Fatal("the server still runs")
			}

			assert.Eventually(t, ended(pid), 5*time.Second, 20*time.Millisecond, "the child of the engine still runs")
		})
	}
}

func TestAStopOfForgeAloneEndsEveryProgramThatTheStepStarted(t *testing.T) {
	for _, stop := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(stop.String(), func(t *testing.T) {
			repository, grandchild := plantRepositoryWithAnEngineThatHangs(t)

			step := repository.command("test", "run", "unit")
			require.NoError(t, step.Start())

			pid := processOf(t, grandchild)
			t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
			require.NoError(t, step.Process.Signal(stop))

			var exit *exec.ExitError
			require.ErrorAs(t, step.Wait(), &exit)
			assert.Equal(t, stop, exit.Sys().(syscall.WaitStatus).Signal(), "forge reports another end than the signal")
			assert.False(t, cmdutil.Runs(pid), "the child of the engine still runs")
		})
	}
}
