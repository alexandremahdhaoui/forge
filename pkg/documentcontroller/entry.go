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
	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

func Sorted(findings []documenttypes.Finding) []documenttypes.Finding {
	return sorted(findings)
}

func EntryWithout(key, path, content string, steps ...any) (documenttypes.Finding, bool) {
	written, roots, broken := readYAML(path, content)
	if len(broken) > 0 {
		return documenttypes.Finding{}, false
	}

	entry := roots[0]
	for _, step := range steps {
		entry = nodeAt(entry, step)
	}

	if entry == nil || valueOf(entry, key) != nil {
		return documenttypes.Finding{}, false
	}

	at, _ := written.firstPlaceIn(entry)

	return written.finding(at, documenttypes.RuleMissingKey, key, missingKeyMessage(key)), true
}

func nodeAt(parent *yaml.Node, step any) *yaml.Node {
	if key, isKey := step.(string); isKey {
		return valueOf(parent, key)
	}

	if index := step.(int); parent != nil && index < len(parent.Content) {
		return followed(parent.Content[index])
	}

	return nil
}
