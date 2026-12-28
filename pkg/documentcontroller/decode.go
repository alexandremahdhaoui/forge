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
	"reflect"
	"strconv"
	"strings"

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
	if mistake, ok := errors.AsType[*jsonv2.SemanticError](err); ok {
		return &Refusal{Findings: []documenttypes.Finding{findingOfMistake(path, text, mistake)}}
	}

	return err
}

func findingOfMistake(path, text string, mistake *jsonv2.SemanticError) documenttypes.Finding {
	steps := stepsOf(mistake.JSONPointer)
	if errors.Is(mistake, jsonv2.ErrUnknownName) {
		return FindingAt(path, text, documenttypes.RuleUnknownKey, "unknown key "+quoted(mistake.JSONPointer.LastToken()), steps...)
	}

	written, at, field, value := walk(path, text, steps)
	if value == nil {
		return written.finding(at, documenttypes.RuleWrongType, field, mistake.Error())
	}

	value = followed(value)
	if ofValue, ok := written.placeOf(value); ok {
		at = ofValue
	}

	kind, ofType := kindOfTarget(mistake.GoType), mistake.Err
	message := mistake.Error()

	switch {
	case errors.Is(ofType, strconv.ErrRange),
		errors.Is(ofType, strconv.ErrSyntax) && kind == "integer" && scalarOf(value).Kind == documenttypes.Integer:
		message = fmt.Sprintf("the number %s is too small or too large here", written.found(value, false))
	case ofType != nil && !errors.Is(ofType, strconv.ErrSyntax):
		message = ofType.Error()
	case kind != "":
		message = written.wrongTypeMessage(value, kind)
	}

	return written.finding(at, documenttypes.RuleWrongType, field, strings.TrimPrefix(field+": "+message, ": "))
}

func stepsOf(pointer jsontext.Pointer) []any {
	var steps []any

	for token := range pointer.Tokens() {
		if index, err := strconv.Atoi(token); err == nil && strconv.Itoa(index) == token {
			steps = append(steps, index)
		} else {
			steps = append(steps, token)
		}
	}

	return steps
}

func kindOfTarget(target reflect.Type) string {
	if target == nil {
		return ""
	}

	switch target.Kind() {
	case reflect.String:
		return "string"
	case reflect.Bool:
		return "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "integer"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice, reflect.Array:
		return "array"
	case reflect.Map, reflect.Struct:
		return "object"
	default:
		return ""
	}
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
