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
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

const refusalOfASpec = "validation failed: "

var mistakeInAFile = regexp.MustCompile(`(?:^|: )(/.*?:\d+:\d+: .*)$`)

func withoutRepeatedMistakes(failures []string) []string {
	var kept []string

	shown := map[string]bool{}

	for _, failure := range failures {
		lines := strings.Split(failure, "\n")
		newLines := slices.DeleteFunc(slices.Clone(lines), func(line string) bool {
			mistake := mistakeInAFile.FindStringSubmatch(line)
			if mistake == nil {
				return false
			}

			isRepeated := shown[mistake[1]]
			shown[mistake[1]] = true

			return isRepeated
		})

		saysMore := func(line string) bool {
			return strings.TrimSpace(line) != "" && !strings.HasSuffix(line, mcputil.HeadlineOfBatchErrors)
		}
		if len(newLines) == len(lines) || slices.ContainsFunc(newLines, saysMore) {
			kept = append(kept, strings.Join(newLines, "\n"))
		}
	}

	return kept
}

func withLineAndColumnOfTheBuild(err error, group engineGroup, config *forge.Spec) error {
	var fields []string

	for i, entry := range config.Build {
		if slices.ContainsFunc(group.specs, func(spec map[string]any) bool { return spec["name"] == entry.Name }) {
			fields = append(fields, fmt.Sprintf("build[%d].", i))
		}
	}

	return withLineAndColumn(err, config, group.engine, fields)
}

func withLineAndColumnOfTheTest(err error, stage string, config *forge.Spec) error {
	for i, entry := range config.Test {
		if entry.Name == stage {
			return withLineAndColumn(err, config, entry.Runner, []string{fmt.Sprintf("test[%d].", i)})
		}
	}

	return err
}

func withLineAndColumn(err error, config *forge.Spec, engine string, fields []string) error {
	if !strings.Contains(err.Error(), refusalOfASpec) {
		return err
	}

	path := cmp.Or(configPath, "forge.yaml")

	content, readErr := os.ReadFile(path)
	if readErr != nil {
		return err
	}

	onlyThisEngine := *config
	onlyThisEngine.Build = slices.Clone(config.Build)
	onlyThisEngine.Test = slices.Clone(config.Test)
	onlyThisEngine.Engines = slices.Clone(config.Engines)

	for i := range onlyThisEngine.Build {
		if onlyThisEngine.Build[i].Engine != engine {
			onlyThisEngine.Build[i].Engine = ""
		}
	}

	for i := range onlyThisEngine.Test {
		onlyThisEngine.Test[i].Testenv = ""

		if onlyThisEngine.Test[i].Runner != engine {
			onlyThisEngine.Test[i].Runner = ""
		}
	}

	for i := range onlyThisEngine.Engines {
		if alias := &onlyThisEngine.Engines[i]; "alias://"+alias.Alias == engine {
			fields = append(fields, fmt.Sprintf("engines[%d].", i))
		} else {
			alias.Builder, alias.Testenv = nil, nil
		}
	}

	others := slices.DeleteFunc(addressesIn(config), func(address string) bool {
		return slices.Contains(addressesIn(&onlyThisEngine), address)
	})

	_, refusal := refuseMistakes(path, string(content), &onlyThisEngine, others...)
	mistakes := slices.DeleteFunc(findingsOf(refusal), func(finding documenttypes.Finding) bool {
		return !slices.ContainsFunc(fields, func(field string) bool { return strings.HasPrefix(finding.Field, field) })
	})

	if len(mistakes) == 0 {
		return err
	}

	return &documentcontroller.Refusal{Findings: mistakes}
}
