//go:build integration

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
	"os"
	"path/filepath"
	"testing"
)

func TestAnEngineOfForgeRunsFromTheNamedCheckoutInsideAnotherProject(t *testing.T) {
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")
	t.Setenv("FORGE_RUN_LOCAL_BASEDIR", checkout)
	t.Chdir(t.TempDir())

	for _, engine := range []string{"go-build", "testenv", "testenv-kind", "go-test"} {
		t.Run(engine, func(t *testing.T) {
			engineType, command, args, err := parseEngine("forge://"+engine, "v0.9.0")
			if err != nil {
				t.Fatal(err)
			}

			if want := filepath.Join(checkout, "build", "local-engines", engine); command != want {
				t.Errorf("the engine starts %q, want %q", command, want)
			}

			if engineType != "mcp" || len(args) != 0 {
				t.Errorf("the engine has the type %q and the arguments %v, want mcp and none", engineType, args)
			}

			if _, err := os.Stat(command); err != nil {
				t.Errorf("the program does not exist: %v", err)
			}
		})
	}
}

func TestAnAliasStaysAnAlias(t *testing.T) {
	engineType, command, args, err := parseEngine("alias://my-builder", "v0.9.0")
	if err != nil {
		t.Fatal(err)
	}

	if engineType != "alias" || command != "my-builder" || args != nil {
		t.Errorf("got %q, %q and %v, want alias, my-builder and no arguments", engineType, command, args)
	}
}

func TestAnAddressWithoutAnEngineIsRefused(t *testing.T) {
	for _, address := range []string{"http://example.com", "forge://", "alias://"} {
		if _, _, _, err := parseEngine(address, "v0.9.0"); err == nil {
			t.Errorf("%s was accepted", address)
		}
	}
}
