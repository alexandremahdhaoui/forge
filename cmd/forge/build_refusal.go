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
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const refusalOfASpec = "validation failed: "

func withLineAndColumn(err error, group engineGroup, config *forge.Spec) error {
	if !strings.Contains(err.Error(), refusalOfASpec) {
		return err
	}

	path := cmp.Or(configPath, "forge.yaml")

	content, readErr := os.ReadFile(path)
	if readErr != nil {
		return err
	}

	onlyThisGroup := forge.Spec{EnvFile: config.EnvFile}
	var fields []string

	for i, entry := range config.Build {
		if entry.Engine == group.engine && slices.ContainsFunc(group.specs, func(spec map[string]any) bool { return spec["name"] == entry.Name }) {
			onlyThisGroup.Build = append(onlyThisGroup.Build, entry)
			fields = append(fields, fmt.Sprintf("build[%d].spec", i))
		}
	}

	_, refusal := refuseMistakes(path, string(content), &onlyThisGroup)
	mistakes := slices.DeleteFunc(findingsOf(refusal), func(finding documenttypes.Finding) bool {
		return !slices.ContainsFunc(fields, func(field string) bool { return strings.HasPrefix(finding.Field, field) })
	})

	if len(mistakes) == 0 {
		return err
	}

	return &documentcontroller.Refusal{Findings: mistakes}
}
