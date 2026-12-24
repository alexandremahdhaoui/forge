// Copyright 2024 Alexandre Mahdhaoui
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

package gitutil

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
)

var settingsThatStartNoProgramOfTheRepository = []string{
	"-c", "core.fsmonitor=false",
	"-c", "core.hooksPath=/dev/null",
	"-c", "safe.bareRepository=explicit",
}

var variablesThatChooseAnotherRepository = []string{
	"GIT_DIR",
	"GIT_WORK_TREE",
	"GIT_COMMON_DIR",
	"GIT_CEILING_DIRECTORIES",
	"GIT_DISCOVERY_ACROSS_FILESYSTEM",
}

func Command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	argv := append([]string{"-C", dir, "--no-pager"}, settingsThatStartNoProgramOfTheRepository...)
	cmd := exec.CommandContext(ctx, "git", append(argv, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")
		return slices.Contains(variablesThatChooseAnotherRepository, name)
	})

	return cmd
}

func GetCurrentCommitSHA() (string, error) {
	output, err := Command(context.Background(), ".", "rev-parse", "HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("reading the current commit: %w", err)
	}

	sha := strings.TrimSpace(string(output))
	if sha == "" {
		return "", fmt.Errorf("empty git commit SHA")
	}

	return sha, nil
}
