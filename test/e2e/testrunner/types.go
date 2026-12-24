//go:build e2e || unit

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

package testrunner

type TestFile struct {
	TestCases []TestCase `yaml:"testCases" json:"testCases"`
}

type TestCase struct {
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Setup       []Step `yaml:"setup,omitempty" json:"setup,omitempty"`
	Steps       []Step `yaml:"steps" json:"steps"`
	Teardown    []Step `yaml:"teardown,omitempty" json:"teardown,omitempty"`
}

type Step struct {
	ID          string                 `yaml:"id,omitempty" json:"id,omitempty"`
	Description string                 `yaml:"description,omitempty" json:"description,omitempty"`
	Mode        string                 `yaml:"mode,omitempty" json:"mode,omitempty"`
	Tool        string                 `yaml:"tool,omitempty" json:"tool,omitempty"`
	Command     string                 `yaml:"command" json:"command"`
	Input       map[string]interface{} `yaml:"input,omitempty" json:"input,omitempty"`
	Expected    map[string]interface{} `yaml:"expected,omitempty" json:"expected,omitempty"`
	Capture     map[string]string      `yaml:"capture,omitempty" json:"capture,omitempty"`
}

type TemplateData struct {
	Binary    string
	Workspace string
	ForgeYAML string
	CWD       string
	Env       map[string]interface{}
	Steps     map[string]map[string]interface{}
}
