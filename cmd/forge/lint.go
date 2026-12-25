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
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type LintInput struct {
	Path string  `json:"path,omitempty" jsonschema:"Path of the file, for example forge.yaml, forge-dev.yaml, forge-factory.yaml, forge-ci.yaml or a spec file of a cell. Defaults to forge.yaml in the project directory."`
	Text *string `json:"text,omitempty" jsonschema:"Unsaved text of the file. forge reads the file when the text is absent."`
	CWD  string  `json:"cwd,omitempty" jsonschema:"Absolute or relative path to the project directory containing forge.yaml. Defaults to the nearest directory with a forge.yaml above an absolute path, or to the server working directory."`
}

type LintOutput struct {
	Findings []documenttypes.Finding `json:"findings"`
	Warnings []string                `json:"warnings,omitempty"`
}

func handleLintTool(ctx context.Context, _ *mcp.CallToolRequest, input LintInput) (*mcp.CallToolResult, any, error) {
	path := cmp.Or(input.Path, forge.ConfigPath)

	cleanup, err := setupCWD(ctx, cmp.Or(input.CWD, projectAbove(path)))
	if err != nil {
		return mcputil.ErrorResult(err.Error()), nil, nil
	}
	defer cleanup()

	output, err := lintFile(path, input.Text)
	if err != nil {
		return mcputil.ErrorResult(err.Error()), nil, nil
	}

	result, artifact := mcputil.SuccessResultWithArtifact(fmt.Sprintf("Found %d mistake(s) in %s", len(output.Findings), path), output)

	return result, artifact, nil
}

func projectAbove(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}

	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if cwdIsARepo(dir) {
			return dir
		}

		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

func lintFile(path string, unsaved *string) (LintOutput, error) {
	name := filepath.Base(path)

	text, err := textOf(path, unsaved)
	if err != nil {
		return LintOutput{}, err
	}

	switch verb, hasCompanion := verbsByFile[name]; {
	case isForgeYAML(path):
		return lintText(path, text), nil
	case hasCompanion:
		return lintWithCompanion(verb, path, text)
	case strings.HasPrefix(name, "zz_generated"):
		return LintOutput{}, fmt.Errorf("forge does not lint the generated file %s yet, lint its spec", path)
	default:
		return lintCells(path, unsaved)
	}
}

func textOf(path string, unsaved *string) (string, error) {
	if unsaved != nil {
		return *unsaved, nil
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", path, err)
	}

	return string(content), nil
}

func isForgeYAML(path string) bool {
	return filepath.Base(path) == forge.ConfigPath || configPath != "" && resolvedPath(path) == resolvedPath(configPath)
}

func lintText(path, text string) LintOutput {
	output := LintOutput{Findings: []documenttypes.Finding{}}

	var spec forge.Spec
	if err := documentcontroller.Decode(path, text, &spec); err != nil {
		return output.with(path, forge.RefuseText(path, text, nil))
	}

	if err := errors.Join(checkEnginesMayStart(path), installEngineRegistryOf(&spec)); err != nil {
		output.Warnings = []string{fmt.Sprintf("forge lints no spec of an engine here: %v", err)}

		return output.with(path, cmp.Or(forge.RefuseText(path, text, nil), spec.Validate()))
	}

	warnings, err := refuseMistakes(path, text, &spec)
	output.Warnings = warnings

	return output.with(path, cmp.Or(err, spec.Validate()))
}

func (o LintOutput) with(path string, err error) LintOutput {
	var refusal *documentcontroller.Refusal

	switch {
	case errors.As(err, &refusal):
		o.Findings = refusal.Findings
	case err != nil:
		o.Findings = []documenttypes.Finding{{
			Path: path, Line: 1, Column: 1, EndColumn: 1, Rule: documenttypes.RuleWrongType, Message: err.Error(),
		}}
	}

	return o
}
