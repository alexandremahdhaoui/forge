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
	"path/filepath"
	"regexp"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

type Refusal struct {
	Findings []documenttypes.Finding
}

func (r *Refusal) Error() string {
	lines := make([]string, len(r.Findings))
	for i, finding := range r.Findings {
		lines[i] = fmt.Sprintf("%s:%d:%d: %s", finding.Path, finding.Line, finding.Column, finding.Message)
	}

	return strings.Join(lines, "\n")
}

var numberInBrackets = regexp.MustCompile(`\[\d+\]`)

func RefuseFile(file documenttypes.Source, repairsOfRemovedKeys map[string]string, documents Documents) error {
	findings := severalDocuments(file.Path, file.Text)
	findings = append(findings, Check([]documenttypes.Source{file}, documents)...)

	if len(findings) == 0 {
		return nil
	}

	for i, finding := range findings {
		repair := repairsOfRemovedKeys[numberInBrackets.ReplaceAllString(finding.Field, "[]")]
		if repair != "" && finding.Rule == documenttypes.RuleUnknownKey {
			findings[i].Message = fmt.Sprintf("the key %s was removed from %s, %s", quoted(lastKey(finding.Field)), filepath.Base(file.Path), repair)
		}
	}

	return &Refusal{Findings: findings}
}
