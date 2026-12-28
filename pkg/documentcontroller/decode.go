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

package documentcontroller

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func Decode(path, text string, into any) error {
	return decode(path, text, into, json.DefaultOptionsV1())
}

func DecodeStrict(path, text string, into any) error {
	if several := severalDocuments(path, text); several != nil {
		return &Refusal{Findings: several}
	}

	err := decode(path, text, into, json.DefaultOptionsV1(), json.ReportErrorsWithLegacySemantics(false),
		jsonv2.MatchCaseInsensitiveNames(false), jsonv2.RejectUnknownMembers(true))
	if unknown, ok := errors.AsType[*jsonv2.SemanticError](err); ok && errors.Is(unknown, jsonv2.ErrUnknownName) {
		return &Refusal{Findings: []documenttypes.Finding{unknownKeyAt(path, text, unknown.JSONPointer)}}
	}

	return err
}

func severalDocuments(path, text string) []documenttypes.Finding {
	source, roots, _ := readYAML(path, text)
	if len(roots) < 2 {
		return nil
	}

	at := place{line: roots[1].Line, column: roots[1].Column, end: roots[1].Column}
	message := fmt.Sprintf("the file holds %d documents, keep only one", len(roots))

	return []documenttypes.Finding{source.finding(at, documenttypes.RuleDocument, "", message)}
}

func decode(path, text string, into any, options ...jsonv2.Options) error {
	source, roots, broken := readYAML(path, text)
	if broken != nil {
		return &Refusal{Findings: broken}
	}

	forms := &checker{text: source, answers: &answers{}, forJSON: true}
	if forms.checkForms(roots[0], topOfFile); len(forms.answers.findings) > 0 {
		return &Refusal{Findings: forms.answers.findings}
	}

	written, err := json.Marshal(plainValue(roots[0]))
	if err != nil {
		return fmt.Errorf("writing the text as JSON: %w", err)
	}

	if err := jsonv2.Unmarshal(written, into, options...); err != nil {
		return fmt.Errorf("reading the text into %T: %w", into, err)
	}

	return nil
}

func unknownKeyAt(path, text string, pointer jsontext.Pointer) documenttypes.Finding {
	var steps []any

	for token := range pointer.Tokens() {
		if index, err := strconv.Atoi(token); err == nil {
			steps = append(steps, index)
		} else {
			steps = append(steps, token)
		}
	}

	return FindingAt(path, text, documenttypes.RuleUnknownKey, "unknown key "+quoted(pointer.LastToken()), steps...)
}

func plainValue(node *yaml.Node) any {
	node = followed(node)

	switch node.Kind {
	case yaml.MappingNode:
		object := make(map[string]any, len(node.Content)/2)
		for i := 0; i+1 < len(node.Content); i += 2 {
			object[followed(node.Content[i]).Value] = plainValue(node.Content[i+1])
		}

		return object
	case yaml.SequenceNode:
		list := make([]any, len(node.Content))
		for i, entry := range node.Content {
			list[i] = plainValue(entry)
		}

		return list
	default:
		return plainScalar(scalarOf(node))
	}
}

func plainScalar(scalar documenttypes.Scalar) any {
	switch scalar.Kind {
	case documenttypes.Null:
		return nil
	case documenttypes.Boolean:
		return scalar.Text[0] == 't' || scalar.Text[0] == 'T'
	case documenttypes.Integer:
		return json.Number(decimal(scalar.Text))
	case documenttypes.Number:
		return nearestFloat(scalar.Text)
	default:
		return scalar.Text
	}
}
