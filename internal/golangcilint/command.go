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

package golangcilint

import (
	"cmp"
	"fmt"
	"go/version"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/workdir"
)

const Version = "v2.16.0"

const (
	versionVariable = "GOLANGCI_LINT_VERSION"
	module          = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
)

var writtenVersion = regexp.MustCompile(`has version v?(\S+)(?: built with (go\S+))?`)

func Command(args ...string) (*exec.Cmd, error) {
	chosen := os.Getenv(versionVariable)
	wanted := cmp.Or(chosen, Version)

	path, err := exec.LookPath("golangci-lint")
	if err != nil {
		return download(wanted, args)
	}

	found, builtWith, err := versionOf(path)
	if err != nil {
		return nil, err
	}

	if found != wanted && chosen == "" {
		return nil, fmt.Errorf("golangci-lint %s stands at %s and forge runs %s, install %s with \"go install %s@%s\", or set %s=%s to keep your version",
			found, path, Version, Version, module, Version, versionVariable, found)
	}

	if found != wanted {
		return download(wanted, args)
	}

	if builtWith == "" {
		return exec.Command(path, args...), nil
	}

	needed, err := goOfTheRepository()
	if err != nil {
		return nil, err
	}

	if version.Compare(version.Lang(builtWith), version.Lang(needed)) < 0 {
		return download(wanted, args)
	}

	return exec.Command(path, args...), nil
}

func download(wanted string, args []string) (*exec.Cmd, error) {
	needed, err := goOfTheRepository()
	if err != nil {
		return nil, err
	}

	command := exec.Command("go", append([]string{"run", module + "@" + wanted}, args...)...)
	command.Env = append(os.Environ(), "GOTOOLCHAIN="+needed+"+auto")

	return command, nil
}

func goOfTheRepository() (string, error) {
	answer, err := exec.Command("go", "env", "GOVERSION").Output()
	if err != nil {
		return "", fmt.Errorf("asking go for the version that this repository needs: %w", err)
	}

	return strings.TrimSpace(string(answer)), nil
}

func versionOf(path string) (found, builtWith string, err error) {
	answer, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "", "", fmt.Errorf("asking %s for its version: %w", path, err)
	}

	written := writtenVersion.FindSubmatch(answer)
	if written == nil {
		return "", "", fmt.Errorf("asking %s for its version: the answer %q names no version", path, answer)
	}

	return "v" + string(written[1]), string(written[2]), nil
}

func HasSettings() (bool, error) {
	current, err := workdir.Current()
	if err != nil {
		return false, fmt.Errorf("searching the settings of golangci-lint: %w", err)
	}

	for _, name := range []string{".golangci.yml", ".golangci.yaml", ".golangci.toml", ".golangci.json"} {
		if _, found := current.NearestAbove(workdir.Holds(name)); found {
			return true, nil
		}
	}

	return false, nil
}
