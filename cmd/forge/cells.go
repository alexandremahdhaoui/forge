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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"sigs.k8s.io/yaml"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const cellFileName = "forge-dev.yaml"

type cellOfFile struct {
	Src  string `json:"src"`
	Path string `json:"path,omitempty"`
	Text string `json:"text,omitempty"`

	generator string
	isWiring  bool
}

type cellDeclaration struct {
	Generator string     `json:"generator"`
	OpenAPI   specOfCell `json:"openapi"`
	Proto     specOfCell `json:"proto"`
	Wiring    specOfCell `json:"wiring"`
}

type specOfCell struct {
	SpecPath string `json:"specPath"`
}

var askForgeDev = func(cell cellOfFile) (any, error) {
	command, args, err := resolveEngine("forge://forge-dev", nil)
	if err != nil {
		return nil, err
	}

	return callMCPEngine(command, args, "lint", cell)
}

func cellsThatRead(file string, config *forge.Spec) ([]cellOfFile, []string) {
	var (
		cells    []cellOfFile
		warnings []string
	)

	seen := map[string]bool{}

	for _, entry := range config.Build {
		src := resolvedPath(entry.Src)
		if seen[src] {
			continue
		}

		seen[src] = true

		declared, err := readCell(src)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("forge does not know the files of the cell %s: %v", src, err))
			continue
		}

		if cell, reads := declared.reading(src, file); reads {
			cells = append(cells, cell)
		}
	}

	dir := filepath.Dir(file)
	if beside, err := readCell(dir); len(cells) == 0 && err == nil && beside != nil {
		cells = append(cells, cellOfFile{Src: dir, generator: beside.Generator})
	}

	return cells, warnings
}

func readCell(src string) (*cellDeclaration, error) {
	content, err := os.ReadFile(filepath.Join(src, cellFileName))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var declared cellDeclaration
	if err := yaml.Unmarshal(content, &declared); err != nil {
		return nil, fmt.Errorf("reading %s: %w", cellFileName, err)
	}

	return &declared, nil
}

func (d *cellDeclaration) reading(src, file string) (cellOfFile, bool) {
	if d == nil {
		return cellOfFile{}, false
	}

	for _, spec := range []specOfCell{d.Wiring, d.Proto, d.OpenAPI} {
		if spec.SpecPath == "" {
			continue
		}

		if path := filepath.Join(src, spec.SpecPath); resolvedPath(path) == file {
			return cellOfFile{Src: src, Path: path, generator: d.Generator, isWiring: spec == d.Wiring}, true
		}
	}

	return cellOfFile{}, false
}

func resolvedPath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}

	if whole, err := filepath.EvalSymlinks(absolute); err == nil {
		return whole
	}

	if dir, err := filepath.EvalSymlinks(filepath.Dir(absolute)); err == nil {
		return filepath.Join(dir, filepath.Base(absolute))
	}

	return absolute
}

func lintCells(path string, unsaved *string) (LintOutput, error) {
	output := LintOutput{Findings: []documenttypes.Finding{}}
	nobodyLints := fmt.Sprintf("no build entry and no test stage can lint %s", path)
	file := resolvedPath(path)
	cells, stages := []cellOfFile{{Src: filepath.Dir(file), Path: file}}, []forge.TestSpec{}

	var config *forge.Spec

	if filepath.Base(file) != cellFileName {
		read, err := loadConfig()
		if err != nil {
			output.Warnings = []string{fmt.Sprintf("forge finds the cell of %s through the build entries, and reading them failed: %v", path, err)}

			return output, nil
		}

		config = &read
		cells, output.Warnings = cellsThatRead(file, config)
		stages = stagesThatRead(file, config)
	}

	if len(cells)+len(stages) == 0 {
		output.Warnings = append(output.Warnings, nobodyLints)

		return output, nil
	}

	if err := errors.Join(checkEnginesMayStart(path), installEngineRegistry()); err != nil {
		output.Warnings = append(output.Warnings, fmt.Sprintf("forge starts no engine here, so it lints nothing: %v", err))

		return output, nil
	}

	ofStages, isLintedByAStage, err := findingsOfStages(stages, config, file, unsaved)
	if err != nil {
		return output, fmt.Errorf("linting %s with %w", path, err)
	}

	if len(cells) == 0 && !isLintedByAStage {
		output.Warnings = append(output.Warnings, nobodyLints)
	}

	output.Findings = append(output.Findings, ofStages...)

	for _, cell := range cells {
		question := cellOfFile{Src: cell.Src}

		switch {
		case unsaved == nil:
		case cell.Path != "":
			question.Path, question.Text = cell.Path, *unsaved
		case !isSaved(path, *unsaved):
			output.Warnings = append(output.Warnings, fmt.Sprintf("forge linted the saved text of %s, save the file to lint your changes", path))
		}

		findings, err := findingsOfCell(question)
		if err != nil {
			return output, fmt.Errorf("linting the cell %s with forge-dev: %w", cell.Src, err)
		}

		output.Findings = append(output.Findings, findings...)
	}

	for i := range output.Findings {
		if resolvedPath(output.Findings[i].Path) == file {
			output.Findings[i].Path = path
		}
	}

	output.Findings = documentcontroller.Sorted(output.Findings)

	return output, nil
}

func isSaved(path, text string) bool {
	saved, err := os.ReadFile(path)

	return err == nil && string(saved) == text
}

func findingsOfCell(cell cellOfFile) ([]documenttypes.Finding, error) {
	answer, err := askForgeDev(cell)
	if err != nil {
		return nil, err
	}

	return findingsIn(answer)
}

func findingsIn(answer any) ([]documenttypes.Finding, error) {
	content, err := json.Marshal(answer)
	if err != nil {
		return nil, fmt.Errorf("reading the answer: %w", err)
	}

	var output LintOutput
	if err := json.Unmarshal(content, &output); err != nil {
		return nil, fmt.Errorf("reading the answer: %w", err)
	}

	return slices.Clip(output.Findings), nil
}
