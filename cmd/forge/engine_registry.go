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

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func installEngineRegistry() error {
	loaded, err := loadConfig()
	if err != nil {
		return installEngineRegistryOf(nil)
	}

	return installEngineRegistryOf(&loaded)
}

func installEngineRegistryOf(spec *forge.Spec) error {
	current, err := workdir.Current()
	if err != nil {
		return fmt.Errorf("installing the engine registry: %w", err)
	}

	registry, err := engineresolver.Load(spec, current)
	if err != nil {
		return fmt.Errorf("installing the engine registry: %w", err)
	}

	engineresolver.Use(registry)

	return nil
}
