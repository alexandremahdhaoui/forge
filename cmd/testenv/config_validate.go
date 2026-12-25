// Copyright 2024 Alexandre Mahdhaoui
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
	"encoding/json"
	"fmt"
	"maps"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const keyOfTestenv = "envPropagation"

func extractSubenginesFromForgeSpec(forgeSpec *forge.Spec, stageName string) []forge.TestenvEngineSpec {
	if forgeSpec == nil {
		return nil
	}

	var testSpec *forge.TestSpec
	for i := range forgeSpec.Test {
		if forgeSpec.Test[i].Name == stageName {
			testSpec = &forgeSpec.Test[i]
			break
		}
	}

	if testSpec == nil {
		return nil
	}

	testenvURI := testSpec.Testenv
	if testenvURI == "" {
		return nil
	}

	if strings.HasPrefix(testenvURI, "alias://") {
		alias := strings.TrimPrefix(testenvURI, "alias://")
		for i := range forgeSpec.Engines {
			if forgeSpec.Engines[i].Alias == alias && forgeSpec.Engines[i].Type == forge.TestenvEngineConfigType {
				return forgeSpec.Engines[i].Testenv
			}
		}
	}

	return nil
}

func specOfTheEngine(spec map[string]any) map[string]any {
	ofTheEngine := maps.Clone(spec)
	delete(ofTheEngine, keyOfTestenv)

	return ofTheEngine
}

func configValidateInputToParams(input mcptypes.ConfigValidateInput) map[string]any {
	data, err := json.Marshal(input)
	if err != nil {
		return nil
	}

	var params map[string]any
	if err := json.Unmarshal(data, &params); err != nil {
		return nil
	}

	return params
}

func parseConfigValidateOutput(result interface{}) (*mcptypes.ConfigValidateOutput, error) {
	if result == nil {
		return &mcptypes.ConfigValidateOutput{
			Valid: true,
		}, nil
	}

	resultBytes, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal result: %w", err)
	}

	var output mcptypes.ConfigValidateOutput
	if err := json.Unmarshal(resultBytes, &output); err != nil {
		return nil, fmt.Errorf("failed to unmarshal result: %w", err)
	}

	return &output, nil
}
