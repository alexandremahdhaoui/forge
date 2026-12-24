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
	"os"
	"os/exec"
	"regexp"

	"github.com/alexandremahdhaoui/forge/internal/workdir"
)

const (
	defaultVersion  = "v2.13.1"
	versionVariable = "GOLANGCI_LINT_VERSION"
	module          = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
)

var writtenVersion = regexp.MustCompile(`has version v?(\S+)`)

func Command(args ...string) (*exec.Cmd, error) {
	wanted := os.Getenv(versionVariable)
	download := exec.Command("go", append([]string{"run", module + "@" + cmp.Or(wanted, defaultVersion)}, args...)...)

	path, err := exec.LookPath("golangci-lint")
	if err != nil {
		return download, nil
	}

	found, err := versionOf(path)
	if err != nil {
		return nil, err
	}

	switch {
	case found == cmp.Or(wanted, defaultVersion):
		return exec.Command(path, args...), nil
	case wanted != "":
		return download, nil
	default:
		return nil, fmt.Errorf("golangci-lint %s stands at %s and forge runs %s, install %s with \"go install %s@%s\", or set %s=%s to keep your version",
			found, path, defaultVersion, defaultVersion, module, defaultVersion, versionVariable, found)
	}
}

func versionOf(path string) (string, error) {
	answer, err := exec.Command(path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("asking %s for its version: %w", path, err)
	}

	version := writtenVersion.FindSubmatch(answer)
	if version == nil {
		return "", fmt.Errorf("asking %s for its version: the answer %q names no version", path, answer)
	}

	return "v" + string(version[1]), nil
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
