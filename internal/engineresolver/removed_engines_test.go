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

package engineresolver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestARemovedEngineIsRefusedByNameWithItsRepair(t *testing.T) {
	for name, repair := range repairOfRemovedEngine {
		for _, uri := range []string{
			"forge://" + name,
			"forge://github.com/alexandremahdhaoui/forge/cmd/" + name,
			"forge://github.com/alexandremahdhaoui/forge/cmd/" + name + "@v0.54.0",
		} {
			_, _, err := ParseEngineURI(uri, "v1.0.0")
			if err == nil {
				t.Errorf("%s was not refused", uri)

				continue
			}

			if !strings.Contains(err.Error(), uri) || !strings.Contains(err.Error(), repair) {
				t.Errorf("the refusal of %s does not name the address and the repair: %v", uri, err)
			}
		}
	}
}

func TestAnEngineThatMovedToAnotherRepositoryRunsUnderItsNewAddress(t *testing.T) {
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	for repository, engines := range map[string][]string{
		"forge-engine-container":  {"container-build", "container-build-simple"},
		"forge-engine-kubernetes": {"testenv-helm-install", "testenv-kind", "testenv-lcr"},
	} {
		for _, name := range engines {
			address := "github.com/alexandremahdhaoui/" + repository + "/cmd/" + name

			if want := "write forge://" + address; repairOfRemovedEngine[name] != want {
				t.Errorf("the repair of %s is %q, want %q", name, repairOfRemovedEngine[name], want)
			}

			_, start, err := ParseEngineURI("forge://"+address, "v1.0.0")
			if err != nil || !strings.Contains(strings.Join(start.Args, " "), address) {
				t.Errorf("the new address of %s does not start the engine: %v %v", name, start.Args, err)
			}
		}
	}
}

func TestNoRemovedEngineHasADirectoryInCmd(t *testing.T) {
	for name := range repairOfRemovedEngine {
		dir := filepath.Join("..", "..", "cmd", name)
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("%s is named as removed and still exists", dir)
		}
	}
}

func TestARepositoryMayRegisterItsOwnEngineUnderARemovedName(t *testing.T) {
	Use(Registry{inner: map[string]string{"parallel-builder": "forge://github.com/alexandremahdhaoui/forge/cmd/go-build"}})
	t.Cleanup(func() { Use(Registry{}) })

	if _, _, err := ParseEngineURI("forge://parallel-builder", "v1.0.0"); err != nil {
		t.Errorf("a registered engine was refused: %v", err)
	}
}
