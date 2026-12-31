//go:build e2e || unit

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

package testrunner

import (
	"errors"
	"fmt"
	"strings"
)

func RunTestCase(data *TemplateData, tc TestCase) error {
	if data.Steps == nil {
		data.Steps = make(map[string]map[string]interface{})
	}

	err := runSteps(data, "setup step", tc.Setup)
	if err == nil {
		err = runSteps(data, "step", tc.Steps)
	}

	return errors.Join(err, runSteps(data, "teardown step", tc.Teardown))
}

func runSteps(data *TemplateData, kind string, steps []Step) error {
	for i, step := range steps {
		result, err := executeStep(data, step)
		if err != nil {
			return fmt.Errorf("%s %d (%s): %w", kind, i+1, stepName(step), err)
		}

		if err := checkStep(data, step, result); err != nil {
			return fmt.Errorf("%s %d (%s): %w", kind, i+1, stepName(step), err)
		}

		captureResult(data, step, result)
	}

	return nil
}

func checkStep(data *TemplateData, step Step, result map[string]interface{}) error {
	expected, err := RenderMapValues(step.Expected, data)
	if err != nil {
		return fmt.Errorf("rendering expected: %w", err)
	}

	if _, declared := expected["exitCode"]; step.Mode == "cli" && !declared {
		expected["exitCode"] = 0
	}

	if _, declared := expected["isError"]; step.Mode == "mcp" && !declared {
		expected["isError"] = false
	}

	if err := AssertResult(result, expected); err != nil {
		return fmt.Errorf("%w\nstderr: %v", err, result["stderr"])
	}

	return nil
}

func executeStep(data *TemplateData, step Step) (map[string]interface{}, error) {
	if step.Mode == "" {
		return executeHarnessStep(data, step)
	}

	switch step.Mode {
	case "cli":
		return ExecuteCLIStep(data.Binary, step, data)
	case "mcp":
		return ExecuteMCPStep(data.Binary, step, data)
	default:
		return nil, fmt.Errorf("unknown step mode %q", step.Mode)
	}
}

func executeHarnessStep(data *TemplateData, step Step) (map[string]interface{}, error) {
	input, err := RenderMapValues(step.Input, data)
	if err != nil {
		return nil, fmt.Errorf("harness step %q: rendering input: %w", step.Command, err)
	}

	switch step.Command {
	case "write-forge-yaml":
		return nil, writeForgeYAML(data, input)
	case "write-file":
		return nil, writeFile(data, input)
	case "check-file-exists":
		return checkFileExists(data, input)
	case "check-file-absent":
		return nil, checkFileAbsent(data, input)
	case "git-commit":
		return nil, gitCommit(data)
	case "set-env":
		setEnv(data, input)

		return nil, nil
	default:
		return nil, fmt.Errorf("unknown harness command %q", step.Command)
	}
}

func fieldAt(result map[string]interface{}, place string) (interface{}, bool) {
	first, rest, isBelow := strings.Cut(place, ".")

	value, isPresent := result[first]
	if !isBelow || !isPresent {
		return value, isPresent
	}

	below, _ := value.(map[string]interface{})

	return fieldAt(below, rest)
}

func captureResult(data *TemplateData, step Step, result map[string]interface{}) {
	if step.ID == "" || step.Capture == nil || result == nil {
		return
	}

	captured := make(map[string]interface{}, len(step.Capture))
	for varName, fieldName := range step.Capture {
		if val, ok := fieldAt(result, fieldName); ok {
			captured[varName] = val
		}
	}
	data.Steps[step.ID] = captured
}

func stepName(step Step) string {
	if step.ID != "" {
		return step.ID
	}
	if step.Tool != "" {
		return step.Tool
	}
	if step.Command != "" {
		return step.Command
	}
	return "unnamed"
}
