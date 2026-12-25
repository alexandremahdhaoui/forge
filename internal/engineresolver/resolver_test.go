//go:build unit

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

package engineresolver

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestParseEngineURI_GoProtocol(t *testing.T) {
	// The assertions pin the production go run form, so the local dev
	// mode a developer .envrc enables must not leak in.
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	tests := []struct {
		name             string
		engineURI        string
		forgeVersion     string
		wantEngineType   string
		wantCommand      string
		wantArgsContains string
		wantErr          bool
		wantErrContains  string
	}{
		{
			name:             "short name go-build",
			engineURI:        "forge://go-build",
			forgeVersion:     "v1.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "go",
			wantArgsContains: "go-build",
			wantErr:          false,
		},
		{
			name:             "short name testenv-stub",
			engineURI:        "forge://testenv-stub",
			forgeVersion:     "v0.9.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "go",
			wantArgsContains: "testenv-stub",
			wantErr:          false,
		},
		{
			name:             "member form delegates to forge-factory run",
			engineURI:        "forge://github.com/user/repo/cmd/mytool",
			forgeVersion:     "v1.2.3",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "forge-factory",
			wantArgsContains: "run --quiet github.com/user/repo/cmd/mytool -- --mcp",
			wantErr:          false,
		},
		{
			name:             "with version suffix is ignored",
			engineURI:        "forge://go-test@v1.0.0",
			forgeVersion:     "v2.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "go",
			wantArgsContains: "go-test",
			wantErr:          false,
		},
		{
			name:             "member form keeps an explicit dev rev",
			engineURI:        "forge://github.com/user/repo/cmd/tool@v1.0.0",
			forgeVersion:     "v2.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "forge-factory",
			wantArgsContains: "github.com/user/repo/cmd/tool@v1.0.0",
			wantErr:          false,
		},
		{
			name:             "member form keeps a branch with a slash",
			engineURI:        "forge://github.com/user/repo/cmd/tool@feature/x",
			forgeVersion:     "v2.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "forge-factory",
			wantArgsContains: "github.com/user/repo/cmd/tool@feature/x",
			wantErr:          false,
		},
		{
			name:             "member form on any host",
			engineURI:        "forge://gitlab.com/org/project/cmd/cli",
			forgeVersion:     "v1.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "forge-factory",
			wantArgsContains: "gitlab.com/org/project/cmd/cli",
			wantErr:          false,
		},
		{
			name:            "the removed go scheme fails with the migration message",
			engineURI:       "go://go-build",
			forgeVersion:    "v1.0.0",
			wantErr:         true,
			wantErrContains: "the go:// scheme is removed; use forge://",
		},
		{
			name:             "internal short name ignores embedded version (uses forgeVersion)",
			engineURI:        "forge://go-test@v1.0.0",
			forgeVersion:     "v2.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "go",
			wantArgsContains: "go-test", // In local mode: ./cmd/go-test, in prod: go-test@v2.0.0
			wantErr:          false,
		},
		{
			name:             "internal sub-path extracts last component",
			engineURI:        "forge://cmd/tool",
			forgeVersion:     "v1.0.0",
			wantEngineType:   EngineTypeMCP,
			wantCommand:      "go",
			wantArgsContains: "tool", // In local mode: ./cmd/tool, in prod: tool@v1.0.0
			wantErr:          false,
		},
		{
			name:            "empty path after forge://",
			engineURI:       "forge://",
			forgeVersion:    "v1.0.0",
			wantErr:         true,
			wantErrContains: "empty engine path",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engineType, inv, err := ParseEngineURI(tt.engineURI, tt.forgeVersion)
			command, args := inv.Command, inv.Args

			if tt.wantErr {
				if err == nil {
					t.Errorf("ParseEngineURI() expected error, got nil")
					return
				}
				if tt.wantErrContains != "" && !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Errorf("ParseEngineURI() error = %v, want error containing %q", err, tt.wantErrContains)
				}
				return
			}

			if err != nil {
				t.Errorf("ParseEngineURI() unexpected error = %v", err)
				return
			}

			if engineType != tt.wantEngineType {
				t.Errorf("ParseEngineURI() engineType = %v, want %v", engineType, tt.wantEngineType)
			}

			// Member forms resolve forge-factory through the shared rule, so
			// the command is wherever this machine carries it: an installed
			// path, or a pinned go run - never latest.
			if tt.wantCommand == "forge-factory" {
				joined := strings.Join(args, " ")
				resolved := filepath.Base(command) == "forge-factory" ||
					(command == "go" && strings.Contains(joined, "forge-factory"))

				if !resolved {
					t.Errorf("ParseEngineURI() command = %v args = %v, want forge-factory", command, args)
				}

				if strings.Contains(joined, "@latest") {
					t.Errorf("ParseEngineURI() args = %v float to latest", args)
				}
			} else if command != tt.wantCommand {
				t.Errorf("ParseEngineURI() command = %v, want %v", command, tt.wantCommand)
			}

			if len(args) == 0 {
				t.Errorf("ParseEngineURI() args is empty, expected non-empty")
				return
			}

			// Check that args contain the expected package name
			argsJoined := strings.Join(args, " ")
			if !strings.Contains(argsJoined, tt.wantArgsContains) {
				t.Errorf("ParseEngineURI() args = %v, want args containing %q", args, tt.wantArgsContains)
			}
		})
	}
}

func TestABuiltinEngineWithNoForgeVersionIsRefusedByName(t *testing.T) {
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")
	t.Setenv("GOWORK", "off")

	Use(Registry{})
	t.Cleanup(func() { Use(Registry{}) })

	const name = "go-build"

	if _, _, ok := registry().Lookup(name); ok {
		t.Fatalf("this case only exercises the builtin path while %s is in no ring", name)
	}

	_, _, err := ParseEngineURI("forge://"+name, "")
	if err == nil || !strings.Contains(err.Error(), "forge version cannot be empty") {
		t.Fatalf("expected a refusal naming the empty forge version, got %v", err)
	}
}

func TestARegisteredSourceDirectoryNeedsNoForgeVersion(t *testing.T) {
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	module := t.TempDir()
	writeFile(t, filepath.Join(module, "go.mod"), "module example.invalid/engines\n\ngo 1.24\n")
	writeFile(t, filepath.Join(module, "cmd", "probe", "main.go"), "package main\n\nfunc main() {}\n")

	registry, err := Load(&forge.Spec{Engines: []forge.EngineConfig{{Alias: "probe", Engine: "./cmd/probe"}}}, resolved(t, module))
	if err != nil {
		t.Fatal(err)
	}

	Use(registry)
	t.Cleanup(func() { Use(Registry{}) })

	engineType, inv, err := ParseEngineURI("forge://probe", "")
	if err != nil {
		t.Fatalf("a registered source directory carries no forge version requirement, got %v", err)
	}

	want := filepath.Join(module, "build", "local-engines", "probe")
	if engineType != EngineTypeMCP || inv.Command != want || len(inv.Args) != 0 {
		t.Fatalf("expected the built binary %s with no args, got %s %+v", want, engineType, inv)
	}
}

func TestParseEngineURI_AliasProtocol(t *testing.T) {
	tests := []struct {
		name            string
		engineURI       string
		forgeVersion    string
		wantEngineType  string
		wantCommand     string
		wantArgs        []string
		wantErr         bool
		wantErrContains string
	}{
		{
			name:           "valid alias",
			engineURI:      "alias://my-engine",
			forgeVersion:   "v1.0.0",
			wantEngineType: EngineTypeAlias,
			wantCommand:    "my-engine",
			wantArgs:       nil,
			wantErr:        false,
		},
		{
			name:           "alias with dashes",
			engineURI:      "alias://my-custom-build-engine",
			forgeVersion:   "v1.0.0",
			wantEngineType: EngineTypeAlias,
			wantCommand:    "my-custom-build-engine",
			wantArgs:       nil,
			wantErr:        false,
		},
		{
			name:            "empty alias name",
			engineURI:       "alias://",
			forgeVersion:    "v1.0.0",
			wantErr:         true,
			wantErrContains: "empty alias name",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engineType, inv, err := ParseEngineURI(tt.engineURI, tt.forgeVersion)
			command, args := inv.Command, inv.Args

			if tt.wantErr {
				if err == nil {
					t.Errorf("ParseEngineURI() expected error, got nil")
					return
				}
				if tt.wantErrContains != "" && !strings.Contains(err.Error(), tt.wantErrContains) {
					t.Errorf("ParseEngineURI() error = %v, want error containing %q", err, tt.wantErrContains)
				}
				return
			}

			if err != nil {
				t.Errorf("ParseEngineURI() unexpected error = %v", err)
				return
			}

			if engineType != tt.wantEngineType {
				t.Errorf("ParseEngineURI() engineType = %v, want %v", engineType, tt.wantEngineType)
			}

			if command != tt.wantCommand {
				t.Errorf("ParseEngineURI() command = %v, want %v", command, tt.wantCommand)
			}

			if len(args) != len(tt.wantArgs) {
				t.Errorf("ParseEngineURI() args = %v, want %v", args, tt.wantArgs)
			}
		})
	}
}

func TestParseEngineURI_UnsupportedProtocol(t *testing.T) {
	tests := []struct {
		name            string
		engineURI       string
		forgeVersion    string
		wantErrContains string
	}{
		{
			name:            "http protocol",
			engineURI:       "http://example.com/engine",
			forgeVersion:    "v1.0.0",
			wantErrContains: "unsupported engine protocol",
		},
		{
			name:            "https protocol",
			engineURI:       "https://example.com/engine",
			forgeVersion:    "v1.0.0",
			wantErrContains: "unsupported engine protocol",
		},
		{
			name:            "no protocol",
			engineURI:       "my-engine",
			forgeVersion:    "v1.0.0",
			wantErrContains: "unsupported engine protocol",
		},
		{
			name:            "docker protocol",
			engineURI:       "docker://myimage:latest",
			forgeVersion:    "v1.0.0",
			wantErrContains: "unsupported engine protocol",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ParseEngineURI(tt.engineURI, tt.forgeVersion)

			if err == nil {
				t.Errorf("ParseEngineURI() expected error for unsupported protocol, got nil")
				return
			}

			if !strings.Contains(err.Error(), tt.wantErrContains) {
				t.Errorf("ParseEngineURI() error = %v, want error containing %q", err, tt.wantErrContains)
			}
		})
	}
}

func TestParseEngineURI_Constants(t *testing.T) {
	// Verify constants have expected values
	if EngineTypeMCP != "mcp" {
		t.Errorf("EngineTypeMCP = %q, want %q", EngineTypeMCP, "mcp")
	}
	if EngineTypeAlias != "alias" {
		t.Errorf("EngineTypeAlias = %q, want %q", EngineTypeAlias, "alias")
	}
}
