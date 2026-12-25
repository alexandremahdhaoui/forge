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
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

const standardInput = "/dev/stdin"

var verbsByFile = map[string]string{
	"forge-ci.yaml":      "ci",
	"forge-factory.yaml": "factory",
}

var lineInMessage = regexp.MustCompile(`yaml: line (\d+)`)

func programOf(tool companion) (toolresolver.Invocation, error) {
	path, err := workspaceTool(tool.name)
	if err != nil || path != "" {
		return toolresolver.Invocation{Path: path}, err
	}

	if tool.module == toolresolver.ForgeFactoryModule {
		program, err := toolresolver.ForgeFactory()
		if err != nil {
			return program, fmt.Errorf("delegating to forge-factory: %w", err)
		}

		return program, nil
	}

	resolver := toolresolver.Resolver{StoreLookup: toolresolver.DefaultStoreLookup}

	program, err := resolver.Resolve(toolresolver.Ref{Name: tool.name, Module: tool.module})
	if err != nil {
		return program, fmt.Errorf(
			"%s is not provisioned: run `forge factory sync` (or `forge-factory sync`) in your workspace, or install it", tool.name)
	}

	return program, nil
}

func checkWithCompanion(verb, path, text string) (CheckOutput, error) {
	output := CheckOutput{Findings: []documenttypes.Finding{}}

	tool, args, _ := delegation(verb, []string{"validate", "--config", standardInput, "--root", filepath.Dir(resolvedPath(path))})

	program, err := programOf(tool)
	if err != nil {
		return output, err
	}

	var printed bytes.Buffer

	cmd := cmdutil.CommandThatEndsWith(callInProgress, program.Path, append(append([]string{}, program.Args...), args...)...)
	cmd.Stdin = strings.NewReader(text)
	cmd.Stderr = &printed

	err = cmd.Run()
	if err == nil {
		return output, nil
	}

	_, message, refused := strings.Cut("\n"+printed.String(), "\n"+tool.name+": ")

	var exit *exec.ExitError
	if !errors.As(err, &exit) || !refused {
		return output, fmt.Errorf("running %s validate: %w: %s", tool.name, err, strings.TrimSpace(printed.String()))
	}

	message = strings.TrimSpace(strings.ReplaceAll(message, standardInput, path))
	line := 1

	if found := lineInMessage.FindStringSubmatch(message); found != nil {
		line, _ = strconv.Atoi(found[1])
	}

	output.Findings = append(output.Findings, documenttypes.Finding{
		Path: path, Line: line, Column: 1, EndColumn: 1, Rule: documenttypes.RuleRefused, Message: message,
	})

	return output, nil
}
