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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/documenttest"
)

const programYAML = `name: my-program
kind: mcp-server
version: 0.1.0
openapi: { specPath: ./spec.openapi.yaml }
generate: { packageName: main }
`

func readConfigText(t *testing.T, text string) (*Config, error) {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, ConfigFileName), []byte(text), 0o600))

	return ReadConfig(dir)
}

func TestTheDocumentOfForgeDevYamlAndTheGoTypesHaveTheSameKeys(t *testing.T) {
	documenttest.RequireAgreement(t, api.ForgeDev, "Config", reflect.TypeFor[Config](), "yaml")
}

func TestReadConfigReadsEveryKey(t *testing.T) {
	config, err := readConfigText(t, `name: my-program
kind: gui
version: 0.1.0
description: A program
language: rust
generator: forge://example.com/gui
configGenerator: { engine: "forge://example.com/config", outputDir: src/config }
capabilities: { platforms: any, frozen: true, incremental: true }
runtime: { env: [A], files: [b] }
openapi: { specPath: ./spec.openapi.yaml }
proto: { specPath: ./x.proto }
wiring: { specPath: ./wiring.yaml }
generate:
  packageName: main
  buildFunc: B
  runFunc: R
  createFunc: C
  deleteFunc: D
  handlersFunc: H
  docsBaseURL: https://example.com/docs
  specTypes: { enabled: true, outputPath: pkg/api, packageName: api }
layout:
  tools: [{ name: get, description: Read, input: In, output: Out, useSpec: true }]
  commands: [{ name: run, description: Run }]
  cells: [rest]
`)

	require.NoError(t, err)
	require.Equal(t, &Config{
		Name: "my-program", Kind: "gui", Version: "0.1.0", Description: "A program", Language: "rust",
		Generator:       "forge://example.com/gui",
		ConfigGenerator: ConfigGeneratorConfig{Engine: "forge://example.com/config", OutputDir: "src/config"},
		Capabilities:    &CapabilitiesConfig{Platforms: PlatformsConfig{"any"}, Frozen: true, Incremental: true},
		Runtime:         &RuntimeConfig{Env: []string{"A"}, Files: []string{"b"}},
		OpenAPI:         OpenAPIConfig{SpecPath: "./spec.openapi.yaml"},
		Proto:           ProtoConfig{SpecPath: "./x.proto"},
		Wiring:          WiringConfig{SpecPath: "./wiring.yaml"},
		Generate: GenerateConfig{
			PackageName: "main", BuildFunc: "B", RunFunc: "R", CreateFunc: "C", DeleteFunc: "D", HandlersFunc: "H",
			DocsBaseURL: "https://example.com/docs",
			SpecTypes:   &SpecTypesConfig{Enabled: true, OutputPath: "pkg/api", PackageName: "api"},
		},
		Layout: &LayoutConfig{
			Tools:    []ToolConfig{{Name: "get", Description: "Read", Input: "In", Output: "Out", UseSpec: true}},
			Commands: []CommandConfig{{Name: "run", Description: "Run"}},
			Extra:    map[string]any{"cells": []any{"rest"}},
		},
	}, config)
	require.Equal(t, map[string]any{
		"cells":    []any{"rest"},
		"tools":    []any{map[string]any{"name": "get", "description": "Read", "input": "In", "output": "Out", "useSpec": true}},
		"commands": []any{map[string]any{"name": "run", "description": "Run"}},
	}, layoutMap(config))
}

func TestAnUnknownKeyIsRefusedAtEveryObjectOfForgeDevYaml(t *testing.T) {
	for _, object := range []string{
		"planted: x",
		"runtime: { planted: x }",
		"capabilities: { planted: x }",
		"proto: { specPath: a, planted: x }",
		"wiring: { specPath: a, planted: x }",
		"configGenerator: { engine: 'forge://a', planted: x }",
		"layout: { tools: [{ name: a, description: b, input: C, planted: x }] }",
		"layout: { commands: [{ name: a, description: b, planted: x }] }",
	} {
		_, err := readConfigText(t, programYAML+object+"\n")
		require.ErrorContains(t, err, `the key "planted" is unknown, the keys are `, object)
	}

	for _, line := range []string{"openapi: { ", "generate: { "} {
		_, err := readConfigText(t, strings.Replace(programYAML, line, line+"planted: x, ", 1))
		require.ErrorContains(t, err, `the key "planted" is unknown, the keys are `, line)
	}

	_, err := readConfigText(t, strings.Replace(programYAML, "main }", "main, specTypes: { enabled: false, planted: x } }", 1))
	require.ErrorContains(t, err, `the key "planted" is unknown, the keys are enabled, outputPath, packageName`)
}

func TestAMistakeInForgeDevYamlIsNamedWithItsPlace(t *testing.T) {
	for change, message := range map[[2]string]string{
		{"name: my-program", "name: My-Program"}:                                                                    `forge-dev.yaml:1:7: the value "My-Program" does not match the pattern ^[a-z][a-z0-9-]*$`,
		{"name: my-program", "name: a" + strings.Repeat("b", 64)}:                                                   "the text has 65 characters, write at most 64 characters",
		{"name: my-program\n", ""}:                                                                                  `the key "name" is missing, add name`,
		{"kind: mcp-server", "kind: ''"}:                                                                            "forge-dev.yaml:2:7: the text has 0 characters",
		{"version: 0.1.0", "version: 0.1"}:                                                                          "forge-dev.yaml:3:10: the value 0.1 is no string, write a text, in quotes when it looks like a number",
		{"version: 0.1.0", "version: v0.1.0"}:                                                                       `the value "v0.1.0" does not match the pattern`,
		{"specPath: ./spec.openapi.yaml", ""}:                                                                       `the key "specPath" is missing, add specPath`,
		{"packageName: main", ""}:                                                                                   `the key "packageName" is missing, add packageName`,
		{"packageName: main", "packageName: 1a"}:                                                                    `the value "1a" does not match the pattern`,
		{"packageName: main", "packageName: a, handlersFunc: new"}:                                                  `the value "new" does not match the pattern ^[A-Z]`,
		{"packageName: main", "packageName: a, docsBaseURL: 'https://a.b/c/'"}:                                      "does not match the pattern ^https?://",
		{"packageName: main", "packageName: a, docsBaseURL: 'ftp://a.b/c'"}:                                         "does not match the pattern ^https?://",
		{"kind: mcp-server", "kind: gui\ngenerator: https://a.b"}:                                                   "does not match the pattern ^forge://",
		{"kind: mcp-server", "kind: gui\nconfigGenerator: https://a.b"}:                                             "does not match the pattern ^forge://",
		{"kind: mcp-server", "kind: gui\nconfigGenerator: { outputDir: a }"}:                                        `the key "engine" is missing, add engine`,
		{"kind: mcp-server", "kind: gui\nprofile: generic"}:                                                         "the value \"generic\" is unknown, the values are builder, test-runner, testenv-subengine, dependency-detector",
		{"kind: mcp-server", "kind: builder\ncapabilities: { platforms: all }"}:                                     `the value "all" does not match the pattern`,
		{"kind: mcp-server", "kind: a\nlayout: { tools: [{ name: 1a, description: '', input: in, output: out }] }"}: `forge-dev.yaml:3:27: the value "1a" does not match the pattern`,
		{"kind: mcp-server", "surface: { tools: [] }\nkind: a"}:                                                     `the key "surface" is unknown, .* forge-dev\.yaml lost this key, rename the key to layout`,
		{"kind: mcp-server", "type: builder"}:                                                                       `forge-dev\.yaml lost this key, write its value into kind`,
		{"packageName: main", "packageName: main, tools: []"}:                                                       `forge-dev\.yaml lost this key, write the tools into layout\.tools`,
	} {
		_, err := readConfigText(t, strings.Replace(programYAML, change[0], change[1], 1))
		require.Error(t, err, change[1])

		if strings.Contains(message, "lost this key") {
			require.Regexp(t, message, err.Error())
		} else {
			require.ErrorContains(t, err, message)
		}
	}
}

func TestAMissingForgeDevYamlIsNamed(t *testing.T) {
	_, err := ReadConfig(t.TempDir())
	require.ErrorContains(t, err, "reading config file")
}

func TestThePackageForTheTypesOfTheSpecNeedsAPlaceInsideOfTheRepository(t *testing.T) {
	require.Empty(t, validateSpecTypes(nil))
	require.Empty(t, validateSpecTypes(&SpecTypesConfig{}))
	require.Empty(t, validateSpecTypes(&SpecTypesConfig{Enabled: true, OutputPath: "pkg/api", PackageName: "api"}))

	for path, message := range map[string]string{
		"":       "required when specTypes.enabled is true",
		"/abs":   "output path must be relative, not absolute",
		"../out": "output path must not escape the project root",
		"./":     "output path must not be the current directory",
	} {
		require.Equal(t, []ValidationError{
			{Field: "generate.specTypes.outputPath", Message: message},
			{Field: "generate.specTypes.packageName", Message: "required when specTypes.enabled is true"},
		}, validateSpecTypes(&SpecTypesConfig{Enabled: true, OutputPath: path}))
	}
}
