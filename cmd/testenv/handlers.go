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
	"context"
	"fmt"
	"log"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/engineversion"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func NewHandlers() Handlers {
	installEngineRegistry()

	commands := newTestenvCommands()

	return Handlers{
		Create: func(ctx context.Context, input CreateInput) (*CreateOutput, error) {
			testID, err := commands.cmdCreate(ctx, input.Stage)
			if err != nil {
				return nil, fmt.Errorf("creating the test environment of the stage %q: %w", input.Stage, err)
			}

			return &CreateOutput{TestID: testID}, nil
		},
		Delete: func(_ context.Context, input DeleteInput) error {
			if err := commands.cmdDelete(input.TestID); err != nil {
				return fmt.Errorf("deleting the test environment %q: %w", input.TestID, err)
			}

			return nil
		},
	}
}

func getVersion() string {
	info := engineversion.New(Name)
	info.Version = Version
	info.CommitSHA = CommitSHA
	info.BuildTimestamp = BuildTimestamp

	version, _, _ := info.Get()

	return version
}

func installEngineRegistry() {
	current, err := workdir.Current()
	if err != nil {
		log.Printf("testenv: engine registry: %v", err)

		return
	}

	var spec *forge.Spec

	if loaded, err := forge.ReadSpec(); err == nil {
		spec = &loaded
	}

	registry, err := engineresolver.Load(spec, current)
	if err != nil {
		log.Printf("testenv: engine registry: %v", err)

		return
	}

	engineresolver.Use(registry)
}
