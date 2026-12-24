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
	"fmt"
	"math"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func Decode(text string, into any) error {
	source, roots, broken := readYAML("", text)
	if broken != nil {
		return &Refusal{Findings: broken}
	}

	forms := &checker{text: source, answers: &answers{}}
	if forms.checkForms(roots[0], topOfFile); len(forms.answers.findings) > 0 {
		return &Refusal{Findings: forms.answers.findings}
	}

	written, err := json.Marshal(plainValue(roots[0]))
	if err != nil {
		return fmt.Errorf("writing the text as JSON: %w", err)
	}

	if err := json.Unmarshal(written, into); err != nil {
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
		number, ok := numberOf(scalar.Text)
		if !ok {
			return math.NaN()
		}

		float, _ := number.Float64()

		return float
	default:
		return scalar.Text
	}
}
