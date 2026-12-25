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

package buildtags

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const runnerOfGoTests = "go-test"

func OfStage(stage string, declared []string) string {
	if len(declared) == 0 {
		return stage
	}

	return strings.Join(declared, ",")
}

func OfEveryStage(stages []forge.TestSpec) ([]string, error) {
	var tags []string

	for _, stage := range stages {
		if program, _, _ := strings.Cut(path.Base(stage.Runner), "@"); program != runnerOfGoTests {
			continue
		}

		declared, err := declaredIn(stage.Spec)
		if err != nil {
			return nil, fmt.Errorf("reading spec.tags of the test stage %s: %w", stage.Name, err)
		}

		if ofStage := OfStage(stage.Name, declared); !slices.Contains(tags, ofStage) {
			tags = append(tags, ofStage)
		}
	}

	return tags, nil
}

func declaredIn(spec map[string]any) ([]string, error) {
	written, err := json.Marshal(spec["tags"])
	if err != nil {
		return nil, err
	}

	var declared []string

	return declared, json.Unmarshal(written, &declared)
}
