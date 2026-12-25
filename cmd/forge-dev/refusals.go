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
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

type GeneratorRefusal struct {
	Document string `json:"document"`
	Path     []any  `json:"path,omitempty"`
	Message  string `json:"message"`
}

type cellDocument struct {
	name string
	path string
	text string
}

func documentsOf(call externalCall, model GeneratorModel) ([]cellDocument, error) {
	var documents []cellDocument

	if !call.configOnly && call.config.declaresWiring() {
		documents = append(documents, cellDocument{"wiring", call.config.wiringSpecPath(call.srcDir), model.WiringSpec})
	}

	if !call.configOnly && call.config.declaresProto() {
		documents = append(documents, cellDocument{"proto", call.config.protoSpecPath(call.srcDir), model.ProtoSpec})
	}

	if call.openAPI.path != "" {
		documents = append(documents, call.openAPI)
	}

	configPath := filepath.Join(call.srcDir, ConfigFileName)

	content, err := call.files.read(configPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s for the places of the refusals: %w", configPath, err)
	}

	return append(documents, cellDocument{"config", configPath, string(content)}), nil
}

func (d cellDocument) finding(rule documenttypes.Rule, message string, steps ...any) documenttypes.Finding {
	return documentcontroller.FindingAt(d.path, d.text, rule, message, steps...)
}

func refuseAsTheGenerator(generatorURI string, refusals []GeneratorRefusal, documents []cellDocument) error {
	findings := make([]documenttypes.Finding, len(refusals))

	for i, refusal := range refusals {
		at := slices.IndexFunc(documents, func(document cellDocument) bool { return document.name == refusal.Document })
		if at < 0 {
			return fmt.Errorf("generator %s refuses a part of the document %q, and this cell has only %s: %s",
				generatorURI, refusal.Document, namesOf(documents), refusal.Message)
		}

		findings[i] = documents[at].finding(documenttypes.RuleRefused, refusal.Message, stepsOfAnswer(refusal.Path)...)
	}

	return fmt.Errorf("calling generator %s: %w", generatorURI,
		&documentcontroller.Refusal{Findings: documentcontroller.Sorted(findings)})
}

func namesOf(documents []cellDocument) string {
	names := make([]string, len(documents))
	for i, document := range documents {
		names[i] = document.name
	}

	return strings.Join(names, ", ")
}

func stepsOfAnswer(path []any) []any {
	steps := slices.Clone(path)

	for i, step := range steps {
		if number, isNumber := step.(float64); isNumber {
			steps[i] = int(number)
		}
	}

	return steps
}

func refuseConfig(files *cellFiles, srcDir string, rule documenttypes.Rule, mistakes ...ValidationError) error {
	path := filepath.Join(srcDir, ConfigFileName)

	content, err := files.read(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}

	config := cellDocument{"config", path, string(content)}
	findings := make([]documenttypes.Finding, len(mistakes))

	for i, mistake := range mistakes {
		findings[i] = config.finding(rule, mistake.Error(), stepsOfField(mistake.Field)...)
	}

	return &documentcontroller.Refusal{Findings: documentcontroller.Sorted(findings)}
}

var stepInField = regexp.MustCompile(`\[(\d+)\]|[^.\[\]]+`)

func stepsOfField(field string) []any {
	var steps []any

	for _, found := range stepInField.FindAllStringSubmatch(field, -1) {
		if index, err := strconv.Atoi(found[1]); err == nil {
			steps = append(steps, index)
			continue
		}

		steps = append(steps, found[0])
	}

	return steps
}
