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
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"time"
)

const (
	timeToEndAfterACancel   = 3 * time.Second
	pauseBetweenTwoLooks    = 20 * time.Millisecond
	timeForTheOutputToClose = 5 * time.Second
)

func CommandThatEndsWith(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	if ctx.Done() == nil {
		return cmd
	}

	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = timeForTheOutputToClose
	cmd.Cancel = func() error {
		return endProcessGroup(cmd.Process.Pid)
	}

	return cmd
}

func endProcessGroup(leader int) error {
	if err := syscall.Kill(-leader, syscall.SIGTERM); err != nil {
		return err
	}

	for limit := time.Now().Add(timeToEndAfterACancel); time.Now().Before(limit); time.Sleep(pauseBetweenTwoLooks) {
		if !Runs(-leader) {
			break
		}
	}

	_ = syscall.Kill(-leader, syscall.SIGKILL)

	return nil
}

func Runs(processOrNegativeGroup int) bool {
	if syscall.Kill(processOrNegativeGroup, 0) != nil {
		return false
	}

	descriptions, _ := filepath.Glob("/proc/[0-9]*/stat")

	return len(descriptions) == 0 || slices.ContainsFunc(descriptions, func(description string) bool {
		found := readProcess(description)

		return !found.ended && (found.id == processOrNegativeGroup || found.group == -processOrNegativeGroup)
	})
}

type process struct {
	id, parent, group int
	ended             bool
}

func readProcess(description string) process {
	text, err := os.ReadFile(description)
	if err != nil {
		return process{ended: true}
	}

	var (
		read  process
		state string
	)

	_, _ = fmt.Sscan(string(text), &read.id)
	_, _ = fmt.Sscan(string(text[bytes.LastIndexByte(text, ')')+1:]), &state, &read.parent, &read.group)
	read.ended = state == "Z" || state == "X"

	return read
}
