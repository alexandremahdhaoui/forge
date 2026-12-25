//go:build unit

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
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestTheCheckAsksEachBuilderOfAnAliasWithTheSettingsThatABuildSends(t *testing.T) {
	own := map[string]any{"command": "go"}
	ofTheEntry := map[string]any{"sourceFile": "api.yaml"}

	refs := extractEngineURIs(forge.Spec{
		Engines: []forge.EngineConfig{{
			Alias: "generate-with-license",
			Type:  forge.BuilderEngineConfigType,
			Builder: []forge.BuilderEngineSpec{
				{Engine: "forge://go-gen-openapi"},
				{Engine: "forge://generic-builder", Spec: own},
			},
		}},
		Build: forge.Build{{Name: "api", Src: ".", Engine: "alias://generate-with-license", Spec: ofTheEntry}},
	})

	assert.Equal(t, []engineReference{
		{URI: "forge://go-gen-openapi", SpecType: "build", SpecName: "api", Src: ".", Spec: ofTheEntry, Steps: []any{"build", 0}},
		{URI: "forge://generic-builder", SpecType: "build", SpecName: "api", Src: ".", Spec: own, Steps: []any{"build", 0}},
	}, refs)
}

func TestTheCheckAsksTheSameEngineAgainWhenTheSettingsDiffer(t *testing.T) {
	refs := extractEngineURIs(forge.Spec{
		Build: forge.Build{
			{Name: "one", Src: ".", Engine: "forge://generic-builder"},
			{Name: "same-as-one", Src: ".", Engine: "forge://generic-builder"},
			{Name: "two", Src: ".", Engine: "forge://generic-builder", Spec: map[string]any{"wrong": "key"}},
		},
		Test: []forge.TestSpec{
			{Name: "unit", Runner: "forge://go-test"},
			{Name: "e2e", Runner: "forge://go-test", Spec: map[string]any{"wrong": "key"}},
		},
	})

	names := make([]string, 0, len(refs))
	for _, ref := range refs {
		names = append(names, ref.SpecName)
	}

	assert.Equal(t, []string{"one", "two", "unit", "e2e"}, names)
}

func TestTheCheckRefusesAnAliasThatNobodyDefined(t *testing.T) {
	spec := forge.Spec{Build: forge.Build{{Name: "api", Engine: "alias://nobody"}}}

	refs := extractEngineURIs(spec)
	assert.Len(t, refs, 1)

	output := validateEngineSpec(startOf(refs[0].URI, &spec), refs[0], &spec, "forge.yaml")
	assert.Contains(t, output.InfraError, "engine alias not found: nobody")
}
