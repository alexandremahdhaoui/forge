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
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestTheReasonForABuildTellsAnEditedFileFromANewOne(t *testing.T) {
	directory := t.TempDir()
	page, program := filepath.Join(directory, "[id].html"), filepath.Join(directory, "app")
	writeFile(t, page, "page")
	writeFile(t, program, "program")

	reasonAfter := func(dependency forge.ArtifactDependency) string {
		_, reason, err := shouldRebuild("test-artifact", []string{hostPlatform()}, storeWith(binaryArtifact(t, program, dependency)))
		require.NoError(t, err)

		return reason
	}

	content, names := recorded(t, page), recorded(t, filepath.Join(directory, "*.html"))

	writeFile(t, page, "edited")
	require.Equal(t, "dependency "+page+" changed", reasonAfter(content))

	writeFile(t, filepath.Join(directory, "new.html"), "new")
	require.Equal(t, "a file in "+directory+" is new or deleted", reasonAfter(names))
}

func TestTheDigestOfABuildEntryHoldsEachOfItsSettings(t *testing.T) {
	digestAfter := func(change func(directory *string, entry *forge.BuildSpec, alias *forge.EngineConfig)) string {
		directory := "/repository"
		entry := forge.BuildSpec{Name: "app", Src: "./cmd/app", Dest: "./build/bin", Engine: "alias://builder", Spec: map[string]any{"args": []any{"-v"}}}
		config := &forge.Spec{Engines: []forge.EngineConfig{{Alias: "builder", Builder: []forge.BuilderEngineSpec{{Engine: "forge://go-build"}}}}}
		change(&directory, &entry, &config.Engines[0])

		digest, err := digestOfEntry(directory, entry, config)
		require.NoError(t, err)

		return digest
	}

	unchanged := digestAfter(func(*string, *forge.BuildSpec, *forge.EngineConfig) {})
	require.Equal(t, unchanged, digestAfter(func(*string, *forge.BuildSpec, *forge.EngineConfig) {}))

	for name, change := range map[string]func(directory *string, entry *forge.BuildSpec, alias *forge.EngineConfig){
		"directory": func(directory *string, _ *forge.BuildSpec, _ *forge.EngineConfig) { *directory = "/copy" },
		"src":       func(_ *string, entry *forge.BuildSpec, _ *forge.EngineConfig) { entry.Src = "./cmd/other" },
		"dest":      func(_ *string, entry *forge.BuildSpec, _ *forge.EngineConfig) { entry.Dest = "./other" },
		"engine":    func(_ *string, entry *forge.BuildSpec, _ *forge.EngineConfig) { entry.Engine = "forge://go-build" },
		"spec":      func(_ *string, entry *forge.BuildSpec, _ *forge.EngineConfig) { entry.Spec = nil },
		"the settings of the engine alias": func(_ *string, _ *forge.BuildSpec, alias *forge.EngineConfig) {
			alias.Builder[0].Spec = map[string]any{"args": []any{"-race"}}
		},
	} {
		require.NotEqual(t, unchanged, digestAfter(change), name)
	}
}
