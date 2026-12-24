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

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRepository(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", root, "init", "-q").Run())
	require.NoError(t, os.WriteFile(filepath.Join(root, "mine.lua"), []byte("return {}\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "foreign.lua"), []byte("return {}\n"), 0o600))

	return root
}

func TestTheEngineAddsHeadersAndTheLicenseExceptToExcludedFiles(t *testing.T) {
	root := newRepository(t)
	spec, err := FromMap(map[string]any{"holder": "Someone", "exclude": []any{"foreign.lua"}})
	require.NoError(t, err)

	artifacts, err := Build(t.Context(), mcptypes.BuildInput{Name: "license-headers", Src: root}, spec)
	require.NoError(t, err)
	require.Len(t, artifacts, 1)
	assert.Equal(t, "license-headers", artifacts[0].Name)

	mine, err := os.ReadFile(filepath.Join(root, "mine.lua"))
	require.NoError(t, err)
	assert.Regexp(t, `^-- Copyright \d{4} Someone\n`, string(mine))

	foreign, err := os.ReadFile(filepath.Join(root, "foreign.lua"))
	require.NoError(t, err)
	assert.Equal(t, "return {}\n", string(foreign))

	license, err := os.ReadFile(filepath.Join(root, "LICENSE"))
	require.NoError(t, err)
	assert.Regexp(t, `\n   Copyright \d{4} Someone\n`, string(license))
}

func TestTheEngineAddsTheLineOfThePortionsToAListedFile(t *testing.T) {
	root := newRepository(t)
	spec, err := FromMap(map[string]any{"holder": "Someone", "portions": []any{
		map[string]any{"notice": "Portions Copyright (c) 2020 Another, MIT", "files": []any{"foreign.lua"}},
	}})
	require.NoError(t, err)

	_, err = Build(t.Context(), mcptypes.BuildInput{Src: root}, spec)
	require.NoError(t, err)

	foreign, err := os.ReadFile(filepath.Join(root, "foreign.lua"))
	require.NoError(t, err)
	assert.Contains(t, string(foreign), "-- limitations under the License.\n--\n-- Portions Copyright (c) 2020 Another, MIT\n\nreturn {}\n")
}

func TestTheEngineRefusesAnExcludeEntryThatMatchesNoFile(t *testing.T) {
	_, err := Build(t.Context(), mcptypes.BuildInput{Src: newRepository(t)}, &Spec{Holder: "Someone", Exclude: []string{"gone"}})
	require.ErrorContains(t, err, `the exclude entry "gone" matches no file`)
}

func TestTheHolderIsARequiredSetting(t *testing.T) {
	assert.False(t, ValidateMap(map[string]any{}).Valid)
	assert.True(t, ValidateMap(map[string]any{"holder": "Someone"}).Valid)
}
