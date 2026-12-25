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
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func NewHandlers() Handlers {
	return Handlers{Check: Check}
}

func Check(_ context.Context, input CheckInput) (*CheckOutput, error) {
	if _, err := allowlist.Directory(input.Src); err != nil {
		return nil, fmt.Errorf("forge-dev starts no generator for %s: %w", input.Src, err)
	}

	unsaved := map[string]string{}

	if input.Path != "" {
		path, err := filepath.Abs(input.Path)
		if err != nil {
			return nil, fmt.Errorf("resolving %s: %w", input.Path, err)
		}

		unsaved[path] = input.Text
	}

	files := newCellFiles(unsaved)

	_, err := generateCellInto(files, input.Src)
	if err == nil && len(unsaved) > 0 && !files.unsavedWasRead {
		return nil, fmt.Errorf("the cell %s reads no file %s, so forge-dev cannot check its text", input.Src, input.Path)
	}

	output := &CheckOutput{Findings: []Finding{}}
	for _, finding := range findingsOf(err, filepath.Join(input.Src, ConfigFileName)) {
		output.Findings = append(output.Findings, Finding{
			Path: finding.Path, Line: finding.Line, Column: finding.Column, EndColumn: finding.EndColumn,
			Rule: string(finding.Rule), Message: finding.Message,
		})
	}

	return output, nil
}

func findingsOf(err error, configPath string) []documenttypes.Finding {
	if err == nil {
		return nil
	}

	var refusal *documentcontroller.Refusal
	if errors.As(err, &refusal) {
		return refusal.Findings
	}

	return []documenttypes.Finding{cellDocument{path: configPath}.finding(documenttypes.RuleRefused, err.Error())}
}
