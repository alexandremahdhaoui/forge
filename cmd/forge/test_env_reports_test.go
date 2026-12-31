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

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/stretchr/testify/require"
)

func storeWithThreeReports(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "artifact-store.yaml")
	store, err := forge.ReadOrCreateArtifactStore(path)
	require.NoError(t, err)

	forge.AddOrUpdateTestReport(&store, &forge.TestReport{ID: "report-in-env", Stage: "integration", Status: "passed", TestenvID: "env-1"})
	forge.AddOrUpdateTestReport(&store, &forge.TestReport{ID: "report-elsewhere", Stage: "integration", Status: "failed", TestenvID: "env-2"})
	forge.AddOrUpdateTestReport(&store, &forge.TestReport{ID: "report-legacy", Stage: "unit", Status: "passed"})
	require.NoError(t, forge.WriteArtifactStore(path, store))

	return path
}

func remainingReportIDs(t *testing.T, path string) []string {
	t.Helper()

	store, err := forge.ReadArtifactStore(path)
	require.NoError(t, err)

	var ids []string
	for _, report := range forge.ListTestReports(&store, "") {
		ids = append(ids, report.ID)
	}

	return ids
}

func TestDeleteEnvRefusesAndListsTheReportsThatRanInTheEnvironment(t *testing.T) {
	path := storeWithThreeReports(t)

	reports, err := guardEnvironmentReports(path, "env-1", false)

	require.Nil(t, reports)
	require.Error(t, err)
	require.Contains(t, err.Error(), "report-in-env  stage=integration  status=passed")
	require.Contains(t, err.Error(), "rerun with --force to remove the environment and its 1 reports")
	require.NotContains(t, err.Error(), "report-elsewhere")
	require.NotContains(t, err.Error(), "report-legacy")
	require.ElementsMatch(t, []string{"report-in-env", "report-elsewhere", "report-legacy"}, remainingReportIDs(t, path))
}

func TestDeleteEnvWithForceRemovesEveryReportOfTheEnvironmentAndNothingElse(t *testing.T) {
	path := storeWithThreeReports(t)

	reports, err := guardEnvironmentReports(path, "env-1", true)
	require.NoError(t, err)
	require.Len(t, reports, 1)

	require.NoError(t, removeEnvironmentReports(path, reports))

	require.ElementsMatch(t, []string{"report-elsewhere", "report-legacy"}, remainingReportIDs(t, path))
}

func TestDeleteEnvWithNoReportsInTheEnvironmentDeletesPlainly(t *testing.T) {
	path := storeWithThreeReports(t)

	reports, err := guardEnvironmentReports(path, "env-empty", false)

	require.NoError(t, err)
	require.Empty(t, reports)
	require.NoError(t, removeEnvironmentReports(path, reports))
	require.ElementsMatch(t, []string{"report-in-env", "report-elsewhere", "report-legacy"}, remainingReportIDs(t, path))
}

func TestAReportWithoutAnEnvironmentFieldIsNeverTouched(t *testing.T) {
	path := storeWithThreeReports(t)

	reports, err := guardEnvironmentReports(path, "", true)

	require.NoError(t, err)
	require.Empty(t, reports)
}

func TestTestAllReachesTheTestenvEngineAlthoughAReportRanInTheEnvironment(t *testing.T) {
	storePath := storeWithThreeReports(t)
	writeFixtureForgeYaml(t, t.TempDir(), storePath)

	stage := &forge.TestSpec{Name: "integration", Testenv: "forge://github.com/alexandremahdhaoui/forge/cmd/test-report"}

	require.ErrorContains(t, testDeleteEnv(stage, []string{"env-1"}), "rerun with --force")
	require.ErrorContains(t, cleanupTestEnvironmentByID(stage, "env-1"), "the repository forge has no engine test-report")
}

func TestTestAllFailsWhenTheCleanupOfAPassedStageFails(t *testing.T) {
	storePath := storeWithThreeReports(t)
	writeFixtureForgeYaml(t, t.TempDir(), storePath)

	stage := &forge.TestSpec{Name: "integration", Testenv: "forge://github.com/alexandremahdhaoui/forge/cmd/test-report"}

	require.ErrorContains(t, endStage(stage, "env-1", nil), "cleaning up after test stage 'integration': failed to delete environment env-1")

	err := endStage(stage, "env-1", errors.New("one case is red"))
	require.ErrorContains(t, err, "test stage 'integration' failed: one case is red")
	require.ErrorContains(t, err, "cleaning up after test stage 'integration'")

	require.NoError(t, endStage(stage, "", nil))
}

func TestGetEnvPrintsEachVariableAndHidesASecret(t *testing.T) {
	printed := testEnvironmentToMap(&forge.TestEnvironment{
		Env: map[string]string{"SHOP_ADDR": "http://127.0.0.1:4000", "TOKEN": "abc", "OLD": "def"},
		Provides: []forge.ProvidedName{
			{Name: "SHOP_ADDR", Kind: forge.ProvidedAddress},
			{Name: "TOKEN", Kind: forge.ProvidedSecret},
		},
	})

	require.Equal(t, map[string]string{
		"SHOP_ADDR": "http://127.0.0.1:4000",
		"TOKEN":     "hidden",
		"OLD":       "hidden, because the engine does not name the kind of this variable",
	}, printed["env"])
}

func TestTheToolTestGetHidesASecret(t *testing.T) {
	directory := t.TempDir()
	storePath := filepath.Join(directory, "artifact-store.yaml")
	require.NoError(t, os.WriteFile(filepath.Join(directory, "forge.yaml"),
		[]byte("name: fixture\nartifactStorePath: "+storePath+"\ntest:\n  - name: integration\n    runner: forge://go-test\n"), 0o644))
	t.Chdir(directory)

	store, err := forge.ReadOrCreateArtifactStore(storePath)
	require.NoError(t, err)

	secret := map[string]string{"TOKEN": "top-secret"}
	forge.AddOrUpdateTestEnvironment(&store, &forge.TestEnvironment{
		ID:         "env-1",
		Name:       "integration",
		Env:        secret,
		Provides:   []forge.ProvidedName{{Name: "TOKEN", Kind: forge.ProvidedSecret}},
		Subengines: []forge.SubengineRecord{{Engine: "forge://second", Env: secret}},
	})
	require.NoError(t, forge.WriteArtifactStore(storePath, store))

	result, answer, err := handleTestGetTool(t.Context(), nil, TestGetInput{Stage: "integration", TestID: "env-1"})
	require.NoError(t, err)
	require.False(t, result.IsError)

	written, err := json.Marshal([]any{result, answer})
	require.NoError(t, err)
	require.Contains(t, string(written), `"TOKEN":"hidden"`)
	require.NotContains(t, string(written), "top-secret")
}

func writeFixtureForgeYaml(t *testing.T, dir, storePath string) {
	t.Helper()

	require.NoError(t, os.WriteFile(filepath.Join(dir, "forge.yaml"),
		[]byte("name: fixture\nartifactStorePath: "+storePath+"\n"), 0o644))
	t.Chdir(dir)
}

func TestDeleteEnvOverMCPCanForceAndDefaultsToRefusing(t *testing.T) {
	require.Equal(t, []string{"env-1", "--force"}, deleteEnvArgs("env-1", true))
	require.Equal(t, []string{"env-1"}, deleteEnvArgs("env-1", false))
}

func TestDeleteEnvRejectsAnEnvironmentIDThatStartsWithADash(t *testing.T) {
	err := testDeleteEnv(&forge.TestSpec{Name: "integration", Testenv: "alias://setup"}, []string{"--force", "env-1"})

	require.Error(t, err)
	require.Contains(t, err.Error(), "[--force]")
	require.Contains(t, err.Error(), `"--force"`)
}

func TestARunInAnEnvironmentRecordsTheEnvironmentOnItsReport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "artifact-store.yaml")
	writeFixtureForgeYaml(t, dir, path)
	config := &forge.Spec{ArtifactStorePath: path}

	result := map[string]any{"id": "report-1", "stage": "integration", "status": "passed"}
	_, err := storeTestReportFromResult(result, config, "env-1")
	require.NoError(t, err)

	store, err := forge.ReadArtifactStore(path)
	require.NoError(t, err)
	report, err := forge.GetTestReport(&store, "report-1")
	require.NoError(t, err)
	require.Equal(t, "env-1", report.TestenvID)
}
