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
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/alexandremahdhaoui/forge/internal/buildtags"
	"github.com/alexandremahdhaoui/forge/internal/golangcilint"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const engineThatFormats = "forge://go-format"

var (
	mistakeLine        = regexp.MustCompile(`(?m)^\S[^\n]*?:\d+(?::\d+)?: .* \(\w+\)$`)
	argumentThatWrites = regexp.MustCompile(`^--($|fix($|=)|output\.[^=]*path($|=)|(cpu-profile|mem-profile|trace)-path($|=))`)
	mistakeOfTheFormat = regexp.MustCompile(`\((gci|gofmt|gofumpt|goimports|golines|swaggo)\)$`)
)

func argumentsOfTheLinter(spec *Spec) ([]string, error) {
	arguments := []string{"run", "--fix=false"}

	if spec == nil {
		return arguments, nil
	}

	if spec.Config != "" {
		arguments = append(arguments, "--config="+spec.Config)
	}

	for index, argument := range spec.Args {
		if argumentThatWrites.MatchString(argument) {
			return nil, fmt.Errorf("spec.args[%d]: go-lint refuses %q, because the linter only reports and writes no file", index, argument)
		}
	}

	return append(arguments, spec.Args...), nil
}

func lint(spec *Spec) (mistakes []string, err error) {
	arguments, err := argumentsOfTheLinter(spec)
	if err != nil {
		return nil, err
	}

	config, err := forge.ReadSpec()
	if err != nil {
		return nil, fmt.Errorf("reading the build tags of the test stages: %w", err)
	}

	tagsOfStages, err := buildtags.OfEveryStage(config.Test)
	if err != nil {
		return nil, err
	}

	mistakes, firstFailure := lintOnce(arguments)

	for _, tags := range tagsOfStages {
		log.Printf("Running the linter again with the build tags %s", tags)

		found, err := lintOnce(append(slices.Clip(arguments), "--build-tags="+tags))
		firstFailure = cmp.Or(firstFailure, err)

		for _, mistake := range found {
			if !slices.Contains(mistakes, mistake) {
				mistakes = append(mistakes, mistake)
			}
		}
	}

	return mistakes, firstFailure
}

func lintOnce(arguments []string) (mistakes []string, err error) {
	cmd, err := golangcilint.Command(arguments...)
	if err != nil {
		return nil, err
	}

	var output bytes.Buffer
	cmd.Stdout = io.MultiWriter(os.Stderr, &output)
	cmd.Stderr = os.Stderr
	err = cmd.Run()

	return mistakeLine.FindAllString(output.String(), -1), err
}

func repairOfTheFormat() string {
	config, err := forge.ReadSpec()
	if err != nil {
		return "a build step with the engine " + engineThatFormats + " repairs the format"
	}

	for _, step := range config.Build {
		if step.Engine == engineThatFormats {
			return fmt.Sprintf("\"forge build %s\" repairs the format", step.Name)
		}
	}

	return "add a step with the engine " + engineThatFormats + " to build in forge.yaml, then \"forge build\" repairs the format"
}

func Run(ctx context.Context, input mcptypes.RunInput, spec *Spec) (*forge.TestReport, error) {
	log.Printf("Running linter: stage=%s, name=%s", input.Stage, input.Name)

	startTime := time.Now()
	mistakes, err := lint(spec)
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
			total = max(1, len(mistakes))
			failed = total
			errorMessage = strings.Join(append([]string{fmt.Sprintf("linting failed with exit code %d", exitErr.ExitCode())}, mistakes...), "\n")

			if slices.ContainsFunc(mistakes, mistakeOfTheFormat.MatchString) {
				errorMessage += "\n" + repairOfTheFormat()
			}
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
