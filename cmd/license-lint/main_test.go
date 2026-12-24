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

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newRepository(t *testing.T, license string) mcptypes.RunInput {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", root, "init", "-q").Run())
	require.NoError(t, os.WriteFile(filepath.Join(root, "a.lua"), []byte("return {}\n"), 0o600))
	if license != "" {
		require.NoError(t, os.WriteFile(filepath.Join(root, "LICENSE"), []byte(license), 0o600))
	}

	input := mcptypes.RunInput{ID: "report", Stage: "lint-license", Name: "lint-license"}
	input.RootDir = root

	return input
}

func TestTheReportNamesEveryProblemAndTheCommandThatRepairsIt(t *testing.T) {
	report, err := Run(t.Context(), newRepository(t, ""), &Spec{})
	require.NoError(t, err)

	assert.Equal(t, "failed", report.Status)
	assert.Equal(t, "report", report.ID)
	assert.Equal(t, forge.TestStats{Total: 2, Failed: 2}, report.TestStats)
	assert.Contains(t, report.ErrorMessage, "2 of 2 license checks failed")
	assert.Contains(t, report.ErrorMessage, "LICENSE is missing. Run: forge build license-headers")
	assert.Contains(t, report.ErrorMessage, "a.lua has no license header. Run: forge build license-headers")
}

func TestTheReportPassesWhenTheExcludeListNamesTheOnlyFileWithoutAHeader(t *testing.T) {
	license, err := os.ReadFile("../../LICENSE")
	require.NoError(t, err)
	withHeader, err := os.ReadFile("run.go")
	require.NoError(t, err)
	input := newRepository(t, string(license))
	require.NoError(t, os.WriteFile(filepath.Join(input.RootDir, "run.go"), withHeader, 0o600))
	report, err := Run(t.Context(), input, &Spec{Exclude: []string{"*.lua"}})
	require.NoError(t, err)

	assert.Equal(t, "passed", report.Status)
	assert.Equal(t, forge.TestStats{Total: 2, Passed: 2}, report.TestStats)
	assert.Empty(t, report.ErrorMessage)
}

func TestTheReportFailsWhenAListedFileHasTheHeaderWithoutTheLinesOfThePortions(t *testing.T) {
	license, err := os.ReadFile("../../LICENSE")
	require.NoError(t, err)
	withHeader, err := os.ReadFile("run.go")
	require.NoError(t, err)
	input := newRepository(t, string(license))
	require.NoError(t, os.WriteFile(filepath.Join(input.RootDir, "run.go"), withHeader, 0o600))
	report, err := Run(t.Context(), input, &Spec{Exclude: []string{"*.lua"}, Portions: []Portion{
		{Notice: "Portions Copyright (c) 2020 Another, MIT", Files: []string{"run.go"}},
		{Notice: "Portions Copyright (c) 2021 Someone, BSD", Files: []string{"run.go"}},
	}})
	require.NoError(t, err)

	assert.Equal(t, "failed", report.Status)
	assert.Equal(t, forge.TestStats{Total: 4, Passed: 2, Failed: 2}, report.TestStats)
	assert.Contains(t, report.ErrorMessage, `run.go stands in portions, but its header has no line "Portions Copyright (c) 2020 Another, MIT"`)
}

func TestTheEngineRefusesAnExcludeEntryThatMatchesNoFile(t *testing.T) {
	_, err := Run(t.Context(), newRepository(t, ""), &Spec{Exclude: []string{"gone"}})
	require.ErrorContains(t, err, `the exclude entry "gone" matches no file`)
}
