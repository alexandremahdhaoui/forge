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
	"fmt"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
)

const ConfigFileName = "forge-dev.yaml"

type EngineType string

const (
	EngineTypeBuilder            EngineType = "builder"
	EngineTypeTestRunner         EngineType = "test-runner"
	EngineTypeTestEnvSubengine   EngineType = "testenv-subengine"
	EngineTypeDependencyDetector EngineType = "dependency-detector"
	EngineTypeGeneric            EngineType = "generic"
)

const (
	KindMCPServer = "mcp-server"
	KindRestAPI   = "rest-api"
	KindCLI       = "cli"
	KindBinary    = "binary"
)

var ContractKinds = []string{
	string(EngineTypeBuilder),
	string(EngineTypeTestRunner),
	string(EngineTypeTestEnvSubengine),
	string(EngineTypeDependencyDetector),
}

var BuiltinKinds = append(
	[]string{KindMCPServer, KindRestAPI, KindCLI, KindBinary},
	ContractKinds...,
)

var ValidLanguages = []string{"go", "rust", "python", "typescript"}

type Config struct {
	Name            string                `yaml:"name"`
	Kind            string                `yaml:"kind"`
	Profile         string                `yaml:"profile,omitempty"`
	Generator       string                `yaml:"generator,omitempty"`
	ConfigGenerator ConfigGeneratorConfig `yaml:"configGenerator,omitempty"`
	Layout          *LayoutConfig         `yaml:"layout,omitempty"`
	Version         string                `yaml:"version"`
	Description     string                `yaml:"description,omitempty"`
	Language        string                `yaml:"language,omitempty"`
	Runtime         *RuntimeConfig        `yaml:"runtime,omitempty"`
	Capabilities    *CapabilitiesConfig   `yaml:"capabilities,omitempty"`
	OpenAPI         OpenAPIConfig         `yaml:"openapi"`
	Proto           ProtoConfig           `yaml:"proto,omitempty"`
	Wiring          WiringConfig          `yaml:"wiring,omitempty"`
	Generate        GenerateConfig        `yaml:"generate"`
}

type CapabilitiesConfig struct {
	Platforms   PlatformsConfig `yaml:"platforms,omitempty"`
	Frozen      bool            `yaml:"frozen,omitempty"`
	Incremental bool            `yaml:"incremental,omitempty"`
}

type PlatformsConfig []string

func (p *PlatformsConfig) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		var one string
		if err := node.Decode(&one); err != nil {
			return err
		}

		*p = PlatformsConfig{one}

		return nil
	}

	var many []string
	if err := node.Decode(&many); err != nil {
		return err
	}

	*p = PlatformsConfig(many)

	return nil
}

type RuntimeConfig struct {
	Env   []string `yaml:"env,omitempty"`
	Files []string `yaml:"files,omitempty"`
}

type ConfigGeneratorConfig struct {
	Engine    string `yaml:"engine,omitempty"`
	OutputDir string `yaml:"outputDir,omitempty"`
}

func (c *ConfigGeneratorConfig) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		return node.Decode(&c.Engine)
	}

	type block ConfigGeneratorConfig

	var decoded block
	if err := node.Decode(&decoded); err != nil {
		return err
	}

	*c = ConfigGeneratorConfig(decoded)

	return nil
}

type LayoutConfig struct {
	Tools    []ToolConfig           `yaml:"tools,omitempty"`
	Commands []CommandConfig        `yaml:"commands,omitempty"`
	Extra    map[string]interface{} `yaml:",inline"`
}

type CommandConfig struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

type ToolConfig struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Input       string `yaml:"input"`
	Output      string `yaml:"output,omitempty"`
	UseSpec     bool   `yaml:"useSpec,omitempty"`
}

type OpenAPIConfig struct {
	SpecPath string `yaml:"specPath"`
}

type GenerateConfig struct {
	PackageName  string           `yaml:"packageName"`
	BuildFunc    string           `yaml:"buildFunc,omitempty"`
	RunFunc      string           `yaml:"runFunc,omitempty"`
	CreateFunc   string           `yaml:"createFunc,omitempty"`
	DeleteFunc   string           `yaml:"deleteFunc,omitempty"`
	SpecTypes    *SpecTypesConfig `yaml:"specTypes,omitempty"`
	HandlersFunc string           `yaml:"handlersFunc,omitempty"`
	CheckFunc    string           `yaml:"checkFunc,omitempty"`
	DocsBaseURL  string           `yaml:"docsBaseURL,omitempty"`
}

type SpecTypesConfig struct {
	Enabled     bool   `yaml:"enabled"`
	OutputPath  string `yaml:"outputPath,omitempty"`
	PackageName string `yaml:"packageName,omitempty"`
}

var repairsOfRemovedKeys = map[string]string{
	"type":           "write its value into kind",
	"surface":        "rename the key to layout",
	"generate.tools": "write the tools into layout.tools",
}

var documentOfConfig = sync.OnceValue(func() *documenttypes.Document {
	return documentcontroller.ReadDocument("forge-dev.v1.yaml", api.ForgeDev)
})

func ReadConfig(files *cellFiles, dir string) (*Config, error) {
	configPath := filepath.Join(dir, ConfigFileName)

	data, err := files.read(configPath)
	if err != nil {
		return nil, fmt.Errorf("reading config file %s: %w", configPath, err)
	}

	file := documenttypes.Source{Path: configPath, Text: string(data), Document: documentOfConfig(), Schema: "Config"}
	if err := documentcontroller.RefuseFile(file, repairsOfRemovedKeys, nil); err != nil {
		return nil, err
	}

	var config Config
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("parsing config file %s: %w", configPath, err)
	}

	return &config, nil
}

func isContractKind(kind string) bool {
	for _, k := range ContractKinds {
		if kind == k {
			return true
		}
	}

	return false
}

func isEngineKind(kind string) bool {
	return engineregistry.IsKindOfEngine(kind)
}

func isBuiltinKind(kind string) bool {
	for _, k := range BuiltinKinds {
		if kind == k {
			return true
		}
	}

	return false
}

func (c *Config) engineType() EngineType {
	switch {
	case c.Profile != "":
		return EngineType(c.Profile)
	case isContractKind(c.Kind):
		return EngineType(c.Kind)
	default:
		return EngineTypeGeneric
	}
}

func (c *Config) declaresConfigGenerator() bool {
	return c.ConfigGenerator.Engine != ""
}

func (c *Config) platforms() []string {
	if c.Capabilities == nil {
		return nil
	}

	return []string(c.Capabilities.Platforms)
}

func (c *Config) frozen() bool {
	return c.Capabilities != nil && c.Capabilities.Frozen
}

func (c *Config) incremental() bool {
	return c.Capabilities != nil && c.Capabilities.Incremental
}

func (c *Config) tools() []ToolConfig {
	if c.Layout == nil {
		return nil
	}

	return c.Layout.Tools
}

func (c *Config) commands() []CommandConfig {
	if c.Layout == nil {
		return nil
	}

	return c.Layout.Commands
}

func (c *Config) GetHandlersFunc() string {
	return orDefault(c.Generate.HandlersFunc, "NewHandlers")
}

func (c *Config) GetDocsBaseURL() string {
	return orDefault(c.Generate.DocsBaseURL, DefaultDocsBaseURL)
}

func (c *Config) GetBuildFunc() string {
	return orDefault(c.Generate.BuildFunc, "Build")
}

func (c *Config) GetRunFunc() string {
	return orDefault(c.Generate.RunFunc, "Run")
}

func (c *Config) GetCreateFunc() string {
	return orDefault(c.Generate.CreateFunc, "Create")
}

func (c *Config) GetDeleteFunc() string {
	return orDefault(c.Generate.DeleteFunc, "Delete")
}

func orDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}

	return value
}
