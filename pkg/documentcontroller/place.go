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
	"fmt"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func FindingAt(path, content string, rule documenttypes.Rule, message string, steps ...any) documenttypes.Finding {
	written, at, field, _ := walk(path, content, steps)

	return written.finding(at, rule, field, message)
}

func walk(path, content string, steps []any) (written text, at place, field string, value *yaml.Node) {
	written, roots, broken := readYAML(path, content)
	at = topOfFile.keyAbove

	if len(broken) == 0 {
		value = roots[0]
	}

	for _, step := range steps {
		field = fieldBelow(field, step)
		value = written.follow(value, step, &at)
	}

	return written, at, field, value
}

func (t text) follow(parent *yaml.Node, step any, at *place) *yaml.Node {
	if parent == nil {
		return nil
	}

	parent = followed(parent)
	if index, isIndex := step.(int); isIndex {
		if parent.Kind == yaml.SequenceNode {
			return t.followEntry(parent, index, at)
		}

		step = strconv.Itoa(index)
	}

	key, isKey := step.(string)
	if !isKey || parent.Kind != yaml.MappingNode {
		return nil
	}

	value := valueOf(parent, key)
	if written, ok := t.placeOf(keyOf(parent, key)); ok && value != nil {
		*at = written
	}

	return value
}

func (t text) followEntry(list *yaml.Node, index int, at *place) *yaml.Node {
	if index < 0 || index >= len(list.Content) {
		return nil
	}

	if written, ok := t.firstPlaceIn(list.Content[index]); ok {
		*at = written
	}

	return list.Content[index]
}

func fieldBelow(field string, step any) string {
	if index, isIndex := step.(int); isIndex {
		return fmt.Sprintf("%s[%d]", field, index)
	}

	return joined(field, fmt.Sprint(step))
}
