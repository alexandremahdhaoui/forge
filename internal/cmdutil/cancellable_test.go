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

package cmdutil

import (
	"context"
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
)

func startAndCancel(t *testing.T, script string) (directory string) {
	t.Helper()

	directory = t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cmd := CommandThatEndsWith(ctx, "/bin/bash", "-c", script)
	cmd.Dir = directory
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })

	require.Eventually(t, func() bool {
		_, err := os.Stat(filepath.Join(directory, "child"))
		return err == nil
	}, 30*time.Second, 10*time.Millisecond, "the child never started")

	cancel()
	assert.Error(t, cmd.Wait())

	return directory
}

func runs(t *testing.T, directory string) bool {
	t.Helper()

	text, err := os.ReadFile(filepath.Join(directory, "child"))
	require.NoError(t, err)

	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	require.NoError(t, err)

	return Runs(pid)
}

func TestAGroupWithOnlyAZombieHasEnded(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	leader := CommandThatEndsWith(ctx, "sleep", "300")
	require.NoError(t, leader.Start())

	zombie := exec.Command("sleep", "300")
	zombie.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: leader.Process.Pid}
	require.NoError(t, zombie.Start())
	t.Cleanup(func() {
		_ = zombie.Process.Kill()
		_ = zombie.Wait()
	})

	assert.True(t, Runs(zombie.Process.Pid))
	assert.True(t, Runs(-leader.Process.Pid))

	cancelled := time.Now()
	cancel()
	require.Error(t, leader.Wait())
	assert.Less(t, time.Since(cancelled), timeToEndAfterACancel)

	assert.NoError(t, syscall.Kill(zombie.Process.Pid, 0), "the process is no zombie, so the test proves nothing")
	assert.False(t, Runs(zombie.Process.Pid))
	assert.False(t, Runs(-leader.Process.Pid))
}

func TestACancelAsksEveryProcessOfTheGroupToEnd(t *testing.T) {
	directory := startAndCancel(t, "(trap 'touch asked; exit' TERM; echo $BASHPID > new; mv new child; while :; do sleep 0.05; done) & wait")

	assert.FileExists(t, filepath.Join(directory, "asked"))
	assert.False(t, runs(t, directory))
}

func TestACancelEndsAProcessThatIgnoresTheRequest(t *testing.T) {
	directory := startAndCancel(t, "trap '' TERM; (echo $BASHPID > new; mv new child; while :; do sleep 0.05; done) & wait")

	assert.Eventually(t, func() bool { return !runs(t, directory) }, 5*time.Second, 20*time.Millisecond)
}
