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

package mcpcaller

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewCaller(t *testing.T) {
	caller := NewCaller("v0.58.1")
	require.NotNil(t, caller)
	assert.Equal(t, "v0.58.1", caller.forgeVersion)
}

func TestCaller_ResolveEngine_GoURI(t *testing.T) {
	// The assertions pin the production go run form, so the local dev
	// mode a developer .envrc enables must not leak in.
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	caller := NewCaller("v0.58.1")

	// Test resolving a forge:// URI
	command, args, err := caller.ResolveEngine("forge://go-build")
	require.NoError(t, err)
	assert.Equal(t, "go", command)
	assert.Contains(t, args, "run")
	// The args should contain the package path with version
	assert.True(t, len(args) >= 2, "expected at least 2 args (run, package@version)")
}

func TestCaller_ResolveEngine_AliasURI_NotSupported(t *testing.T) {
	caller := NewCaller("v0.58.1")

	// Test that alias:// URIs are not supported
	_, _, err := caller.ResolveEngine("alias://my-alias")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "alias:// URIs not supported")
}

func TestCaller_ResolveEngine_InvalidURI(t *testing.T) {
	caller := NewCaller("v0.58.1")

	// Test that invalid URIs return an error
	_, _, err := caller.ResolveEngine("invalid://something")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported engine protocol")
}

func TestCaller_ResolveEngine_EmptyGoPath(t *testing.T) {
	caller := NewCaller("v0.58.1")

	// Test that empty forge:// path returns an error
	_, _, err := caller.ResolveEngine("forge://")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "empty engine path")
}

// toArguments used to be a type switch whose default asserted
// params.(map[string]any). That branch is only reachable when params is not a
// map, so it panicked every time it ran.
func TestAStructBecomesArgumentsRatherThanAPanic(t *testing.T) {
	type input struct {
		Kind string `json:"kind"`
		Key  string `json:"key,omitempty"`
	}

	got, err := toArguments(input{Kind: "revision", Key: "abc"})
	if err != nil {
		t.Fatal(err)
	}

	if got["kind"] != "revision" || got["key"] != "abc" {
		t.Errorf("toArguments = %v, want the struct's json fields", got)
	}
}

func TestAMapIsPassedThrough(t *testing.T) {
	in := map[string]any{"kind": "run"}

	got, err := toArguments(in)
	if err != nil {
		t.Fatal(err)
	}

	if got["kind"] != "run" {
		t.Errorf("toArguments = %v", got)
	}
}

func TestNilBecomesAnEmptyObject(t *testing.T) {
	got, err := toArguments(nil)
	if err != nil {
		t.Fatal(err)
	}

	if got == nil || len(got) != 0 {
		t.Errorf("toArguments(nil) = %v, want an empty object", got)
	}
}

func TestSomethingThatIsNotAnObjectIsAnError(t *testing.T) {
	if _, err := toArguments(42); err == nil {
		t.Error("a number is not a set of arguments, want an error not a panic")
	}
}

func TestTheCallerRunsAWorkspaceMemberEngineAtTheVersionTheFactoryDeclaresForItsModule(t *testing.T) {
	const (
		engine   = "example.com/engines/cmd/gen"
		declared = "v0.1.1-0.20261107201018-5c2ba1e12ef8"
	)

	root := t.TempDir()
	files := map[string]string{
		"go.work":             "go 1.26\n\nuse (\n\t./caller\n\t./engines\n)\n",
		"caller/go.mod":       "module example.com/caller\n\ngo 1.26\n",
		"engines/go.mod":      "module example.com/engines\n\ngo 1.26\n",
		"forge-factory.yaml":  "name: x\n",
		".forge/engines.yaml": "modules:\n  - module: example.com/engines\n    version: " + declared + "\n",
	}

	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	}

	cwd, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(filepath.Join(root, "caller")))
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	t.Setenv("GOWORK", "")
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	command, args, err := NewCaller("v0.58.1").ResolveEngine("forge://" + engine)
	require.NoError(t, err)

	assert.Equal(t, "go", command)
	assert.Equal(t, []string{"run", engine + "@" + declared}, args)
}
