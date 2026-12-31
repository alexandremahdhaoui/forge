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

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/alexandremahdhaoui/forge/internal/adapter/engineadapter"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

type questionForARunner struct {
	Path    string         `json:"path"`
	Text    string         `json:"text"`
	RootDir string         `json:"rootDir"`
	Spec    map[string]any `json:"spec"`
}

var askRunner = func(runner string, config *forge.Spec, question questionForARunner) (any, error) {
	command, args, err := resolveEngine(runner, config)
	if err != nil {
		return nil, err
	}

	return callMCPEngine(command, args, "lint", question)
}

func stagesThatRead(file string, config *forge.Spec) []forge.TestSpec {
	return slices.DeleteFunc(slices.Clone(config.Test), func(stage forge.TestSpec) bool {
		return !containsThePath(stage.Spec, file)
	})
}

func containsThePath(value any, file string) bool {
	switch given := value.(type) {
	case string:
		return resolvedPath(given) == file
	case []any:
		return slices.ContainsFunc(given, func(entry any) bool { return containsThePath(entry, file) })
	case map[string]any:
		for _, entry := range given {
			if containsThePath(entry, file) {
				return true
			}
		}
	}

	return false
}

func findingsOfStages(stages []forge.TestSpec, config *forge.Spec, file, text string) (findings []documenttypes.Finding, isLinted bool) {
	project := resolvedPath(".")

	for _, stage := range stages {
		answer, err := askRunner(stage.Runner, config, questionForARunner{Path: file, Text: text, RootDir: project, Spec: stage.Spec})
		if errors.Is(err, engineadapter.ErrNoTool) {
			continue
		}

		var found []documenttypes.Finding
		if err == nil {
			found, err = findingsIn(answer)
		}

		if err != nil {
			found = []documenttypes.Finding{failedLint(file, "test stage "+stage.Name, err)}
		}

		for i, finding := range found {
			if !isInTheProject(project, file, finding.Path) {
				err := fmt.Errorf("the runner %s reports a mistake in %s, which is outside of the project %s", stage.Runner, finding.Path, project)
				found[i] = failedLint(file, "test stage "+stage.Name, err)
			}
		}

		findings, isLinted = append(findings, found...), true
	}

	return findings, isLinted
}

func isInTheProject(project, lintedFile, path string) bool {
	resolved := resolvedPath(path)
	below, err := filepath.Rel(project, resolved)

	return resolved == lintedFile || err == nil && filepath.IsLocal(below)
}

func failedLint(file, reader string, err error) documenttypes.Finding {
	return documenttypes.Finding{
		Path: file, Line: 1, Column: 1, EndColumn: 1, Rule: documenttypes.RuleRefused, Message: fmt.Sprintf("lint failed: the %s: %v", reader, err),
	}
}
