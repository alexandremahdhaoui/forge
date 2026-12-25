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

import (
	"errors"
	"fmt"
	"os"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/flaterrors"
)

const (
	// ConfigPath is the default path to the forge configuration file.
	ConfigPath = "forge.yaml"
)

// Spec represents the forge configuration.
// It is read from the forge.yaml file.
type Spec struct {
	// Name is the name of the project.
	Name string `json:"name"`

	// EnvFile is the path to a global environment file to source before any operations
	EnvFile string `json:"envFile"`

	// Path to the artifact store. The artifact store is a yaml data structures that
	// tracks the name, timestamp etc of all built artifacts
	ArtifactStorePath string `json:"artifactStorePath"`

	// Build holds the build configuration
	Build Build `json:"build"`

	// Test holds the test stage configurations
	Test []TestSpec `json:"test"`

	// Run holds the runnable target configurations
	Run []RunSpec `json:"run,omitempty"`

	// Engines holds custom engine configurations with aliases
	Engines []EngineConfig `json:"engines,omitempty"`

	// Frozen says a build reads the recorded dependency locks and never
	// repairs them: a stale lock fails the build instead of self-healing
	// into bytes nobody can reproduce. Absent means true - a build is a
	// real build unless the repo says otherwise. It reaches only the build
	// engines that declare `capabilities.frozen` in their forge-dev.yaml;
	// every build engine holds the invariant that a build writes no lockfile
	// whether or not it reads this.
	Frozen *bool `json:"frozen,omitempty"`
}

// FrozenBuild answers the repo's frozen setting, true when it declares none.
func (s *Spec) FrozenBuild() bool {
	return s.Frozen == nil || *s.Frozen
}

func (s *Spec) Validate() error {
	errs := NewValidationErrors()

	owners := map[string]string{}

	for _, ts := range s.Test {
		for _, need := range ts.Needs {
			if owner, taken := owners[need]; taken {
				errs.AddErrorf("build entry %q is needed by both %q and %q; an entry has one owning stage", need, owner, ts.Name)

				continue
			}

			owners[need] = ts.Name
		}
	}

	for i, ec := range s.Engines {
		if err := ec.Validate(); err != nil {
			errs.AddErrorf("engines[%d] (%s): %v", i, ec.Alias, err)
		}
	}

	for _, written := range s.addressesOfEngines() {
		if shown := allowlist.WithoutLogin(written.address); shown != written.address {
			errs.AddErrorf("%s: the address %s holds a login, remove the login", written.place, shown)
		}
	}

	return errs.ErrorOrNil()
}

type addressOfEngine struct {
	place   string
	address string
}

func (s *Spec) addressesOfEngines() []addressOfEngine {
	var all []addressOfEngine

	add := func(address, place string, indexes ...any) {
		all = append(all, addressOfEngine{place: fmt.Sprintf(place, indexes...), address: address})
	}

	for i, entry := range s.Build {
		add(entry.Engine, "build[%d].engine", i)
	}

	for i, stage := range s.Test {
		add(stage.Runner, "test[%d].runner", i)
		add(stage.Testenv, "test[%d].testenv", i)
	}

	for i, alias := range s.Engines {
		add(alias.Engine, "engines[%d].engine", i)

		for j, item := range alias.Builder {
			add(item.Engine, "engines[%d].builder[%d].engine", i, j)
		}

		for j, item := range alias.Testenv {
			add(item.Engine, "engines[%d].testenv[%d].engine", i, j)
		}
	}

	return all
}

// OwnedBuilds maps every build entry a test stage needs to that stage. An
// owned entry is built by its stage, or by name, never by a bare build.
func (s *Spec) OwnedBuilds() map[string]string {
	owners := map[string]string{}

	for _, ts := range s.Test {
		for _, need := range ts.Needs {
			owners[need] = ts.Name
		}
	}

	return owners
}

var errReadingProjectConfig = errors.New("error reading project config")

// ReadSpec reads the forge configuration from the forge.yaml file.
// It returns a Spec struct and an error if the file cannot be read or parsed.
func ReadSpec() (Spec, error) {
	return ReadSpecFromPath(ConfigPath)
}

// ReadSpecFromPath reads the forge configuration from the specified file path.
// It returns a Spec struct and an error if the file cannot be read or parsed.
func ReadSpecFromPath(path string) (Spec, error) {
	b, err := os.ReadFile(path) //nolint:varnamelen
	if err != nil {
		return Spec{}, flaterrors.Join(err, errReadingProjectConfig)
	}

	if err := RefuseText(path, string(b), nil); err != nil {
		return Spec{}, flaterrors.Join(err, errReadingProjectConfig)
	}

	out := Spec{} //nolint:exhaustruct

	if err := documentcontroller.Decode(path, string(b), &out); err != nil {
		return Spec{}, flaterrors.Join(err, errReadingProjectConfig)
	}

	if out.EnvFile == "" {
		out.EnvFile = ".envrc"
	}

	if err := out.Validate(); err != nil {
		return Spec{}, flaterrors.Join(err, errReadingProjectConfig)
	}

	return out, nil
}
