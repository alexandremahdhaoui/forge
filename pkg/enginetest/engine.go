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

package enginetest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

type Engine struct {
	Name       string
	Kind       string
	SourcePath string
	BinaryPath string
	Document   string
	Platforms  []string
	Frozen     bool
}

var toolsOfKind = map[string][]string{
	"builder":             {"build", "buildBatch"},
	"dependency-detector": {"detectDependencies"},
	"mcp-server":          nil,
	"test-runner":         {"run"},
	"testenv-subengine":   {"create", "delete"},
}

type declaration struct {
	Name         string `yaml:"name"`
	Kind         string `yaml:"kind"`
	Capabilities struct {
		Platforms platforms `yaml:"platforms"`
		Frozen    bool      `yaml:"frozen"`
	} `yaml:"capabilities"`
	OpenAPI struct {
		SpecPath string `yaml:"specPath"`
	} `yaml:"openapi"`
}

type platforms []string

func (p *platforms) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*p = platforms{node.Value}
		return nil
	}

	return node.Decode((*[]string)(p))
}

func Engines(t *testing.T, repoRoot string) []Engine {
	t.Helper()

	repoRoot, err := filepath.Abs(repoRoot)
	require.NoError(t, err)

	paths, err := filepath.Glob(filepath.Join(repoRoot, "cmd", "*", "forge-dev.yaml"))
	require.NoError(t, err)

	var engines []Engine

	for _, path := range paths {
		if engine, isAnEngine := engineDeclaredIn(t, repoRoot, path); isAnEngine {
			engines = append(engines, engine)
		}
	}

	require.NotEmpty(t, engines, "no file cmd/*/forge-dev.yaml below %s declares an engine", repoRoot)

	return engines
}

func engineDeclaredIn(t *testing.T, repoRoot, path string) (Engine, bool) {
	t.Helper()

	text, err := os.ReadFile(path)
	require.NoError(t, err)

	var declared declaration
	require.NoError(t, yaml.Unmarshal(text, &declared), path)

	if _, isAnEngine := toolsOfKind[declared.Kind]; !isAnEngine {
		return Engine{}, false
	}

	document, err := os.ReadFile(filepath.Join(filepath.Dir(path), declared.OpenAPI.SpecPath))
	require.NoError(t, err)

	binary := filepath.Join(repoRoot, "build", "bin", declared.Name)
	if _, err := os.Stat(binary); errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the engine %s has no program at %s, run forge build first", declared.Name, binary)
	}

	return Engine{
		Name:       declared.Name,
		Kind:       declared.Kind,
		SourcePath: filepath.Dir(path),
		BinaryPath: binary,
		Document:   string(document),
		Platforms:  declared.Capabilities.Platforms,
		Frozen:     declared.Capabilities.Frozen,
	}, true
}
