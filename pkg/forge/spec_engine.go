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

package forge

import "strings"

type EngineConfigType string

const (
	BuilderEngineConfigType EngineConfigType = "builder"
	TestenvEngineConfigType EngineConfigType = "testenv"
)

type EngineConfig struct {
	Alias   string              `json:"alias"`
	Engine  string              `json:"engine,omitempty"`
	Type    EngineConfigType    `json:"type"`
	Builder []BuilderEngineSpec `json:"builder,omitempty"`
	Testenv []TestenvEngineSpec `json:"testenv,omitempty"`
}

type BuilderEngineSpec struct {
	Engine string                 `json:"engine"`
	Spec   map[string]interface{} `json:"spec,omitempty"`
}

type TestenvEngineSpec struct {
	Engine         string                 `json:"engine"`
	Spec           map[string]interface{} `json:"spec,omitempty"`
	DeferTemplates bool                   `json:"deferTemplates,omitempty" yaml:"deferTemplates,omitempty"`
}

func (ec *EngineConfig) IsRegistryEntry() bool {
	return ec.Engine != ""
}

func IsEnginePath(target string) bool {
	return strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") || strings.HasPrefix(target, "/")
}

func (ec *EngineConfig) Validate() error {
	errs := NewValidationErrors()

	if ec.IsRegistryEntry() {
		if ec.Type != "" || len(ec.Builder) > 0 || len(ec.Testenv) > 0 {
			errs.AddErrorf("EngineConfig %q: an entry with engine names an engine and carries no type or composition; drop one or the other", ec.Alias)
		}

		return errs.ErrorOrNil()
	}

	switch ec.Type {
	case "":
		errs.AddErrorf("EngineConfig %q: type is required", ec.Alias)
	case BuilderEngineConfigType:
		if len(ec.Testenv) > 0 {
			errs.AddErrorf("EngineConfig %q: type=builder but contains testenv configuration", ec.Alias)
		}

		if len(ec.Builder) == 0 {
			errs.AddErrorf("EngineConfig %q: type=builder requires at least one builder specification", ec.Alias)
		}
	case TestenvEngineConfigType:
		if len(ec.Builder) > 0 {
			errs.AddErrorf("EngineConfig %q: type=testenv but contains builder configuration", ec.Alias)
		}

		if len(ec.Testenv) == 0 {
			errs.AddErrorf("EngineConfig %q: type=testenv requires at least one testenv specification", ec.Alias)
		}
	}

	return errs.ErrorOrNil()
}

func (s *Spec) Registry() map[string]string {
	out := map[string]string{}

	for _, e := range s.Engines {
		if e.IsRegistryEntry() {
			out[e.Alias] = e.Engine
		}
	}

	return out
}
