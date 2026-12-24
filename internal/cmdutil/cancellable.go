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
	"os/exec"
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
		if syscall.Kill(-leader, 0) != nil {
			return nil
		}
	}

	_ = syscall.Kill(-leader, syscall.SIGKILL)

	return nil
}
