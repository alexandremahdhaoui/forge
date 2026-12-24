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

package forgepath

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParallelStartsOfOneEngineAllRunIt(t *testing.T) {
	forgeDir := fakeForgeCheckout(t)
	pkgDir := filepath.Join(forgeDir, "cmd", "go-build")

	if other, err := os.MkdirTemp("/dev/shm", "forge-other-disk-"); err == nil {
		t.Cleanup(func() { _ = os.RemoveAll(other) })
		t.Setenv("GOTMPDIR", other)
	}

	for round := range 2 {
		source := fmt.Sprintf("package main\n\nimport (\n\t\"fmt\"\n\t\"time\"\n)\n\nfunc main() { fmt.Print(%d); time.Sleep(100 * time.Millisecond) }\n", round)
		require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte(source), 0o600))

		var starts sync.WaitGroup

		for range 12 {
			starts.Go(func() {
				engine, err := BuildEngineFromSource(pkgDir, "go-build")
				if err != nil {
					t.Error(err)

					return
				}

				answer, err := exec.Command(engine).Output()
				if err != nil || string(answer) != fmt.Sprint(round) {
					t.Errorf("round %d answered %q: %v", round, answer, err)
				}
			})
		}

		starts.Wait()
	}
}
