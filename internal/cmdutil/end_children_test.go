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
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheProgramsBelowAProcessEndAlsoWhenTheirParentEndsFirst(t *testing.T) {
	parent := exec.Command("/bin/bash", "-c", "(trap '' TERM; echo $BASHPID; while :; do sleep 0.05; done) & wait")
	output, err := parent.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, parent.Start())

	line := make([]byte, 32)
	length, err := output.Read(line)
	require.NoError(t, err)

	child, err := strconv.Atoi(strings.TrimSpace(string(line[:length])))
	require.NoError(t, err)
	assert.Contains(t, programsBelow(parent.Process.Pid), child)

	started := time.Now()
	endPrograms([]int{parent.Process.Pid, child})
	_ = parent.Wait()

	assert.GreaterOrEqual(t, time.Since(started), timeToEndAfterACancel)
	assert.Eventually(t, func() bool { return !Runs(child) }, 5*time.Second, 20*time.Millisecond)
}
