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

package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"time"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const (
	defaultVersion  = "v2.13.1"
	versionVariable = "GOLANGCI_LINT_VERSION"
	module          = "github.com/golangci/golangci-lint/v2/cmd/golangci-lint"
)

var writtenVersion = regexp.MustCompile(`has version v?(\S+)`)

func linter() ([]string, error) {
	wanted := os.Getenv(versionVariable)
	download := []string{"go", "run", module + "@" + cmp.Or(wanted, defaultVersion)}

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
		return []string{path}, nil
	case wanted != "":
		return download, nil
	default:
		return nil, fmt.Errorf("golangci-lint %s stands at %s and go-lint runs %s, install %s with \"go install %s@%s\", or set %s=%s to keep your version",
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

func lint() error {
	command, err := linter()
	if err != nil {
		return err
	}

	cmd := exec.Command(command[0], append(command[1:], "run", "--fix")...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	return cmd.Run()
}

func Run(ctx context.Context, input mcptypes.RunInput, spec *Spec) (*forge.TestReport, error) {
	log.Printf("Running linter: stage=%s, name=%s", input.Stage, input.Name)

	startTime := time.Now()
	err := lint()
	duration := time.Since(startTime)

	status := "passed"
	errorMessage := ""
	total := 0
	passed := 1
	failed := 0

	if err != nil {
		status = "failed"
		failed = 1
		passed = 0
		if exitErr, ok := err.(*exec.ExitError); ok {
			total = 1
			errorMessage = fmt.Sprintf("linting failed with exit code %d", exitErr.ExitCode())
		} else {
			errorMessage = fmt.Sprintf("failed to execute linter: %v", err)
		}
	}

	return &forge.TestReport{
		ID:           input.ID,
		Stage:        input.Stage,
		Status:       status,
		ErrorMessage: errorMessage,
		StartTime:    startTime,
		Duration:     duration.Seconds(),
		TestStats: forge.TestStats{
			Total:  total,
			Passed: passed,
			Failed: failed,
		},
		Coverage: forge.Coverage{
			Percentage: 0.0,
		},
	}, nil
}
