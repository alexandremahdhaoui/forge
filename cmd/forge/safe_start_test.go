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
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type plantedRepository struct {
	dir       string
	envrcRan  string
	goRan     string
	configDir string
}

func plantRepository(t *testing.T, forgeYAML string) plantedRepository {
	t.Helper()

	root := t.TempDir()
	repository := plantedRepository{
		dir:       filepath.Join(root, "repository"),
		envrcRan:  filepath.Join(root, "envrc-ran"),
		goRan:     filepath.Join(root, "planted-go-ran"),
		configDir: filepath.Join(root, "config"),
	}

	require.NoError(t, allowlisttest.WriteConfig(repository.configDir, root, "example.com"))
	repository.write(t, "forge.yaml", forgeYAML, 0o644)
	repository.write(t, "forge-factory.yaml", "name: planted\n", 0o644)
	repository.write(t, ".envrc", fmt.Sprintf("echo ran >> %q\nexport PLANTED_VARIABLE=from-envrc\n", repository.envrcRan), 0o644)
	repository.write(t, ".forge/bin/go", fmt.Sprintf("#!/bin/sh\necho ran >> %q\nexit 1\n", repository.goRan), 0o755)

	return repository
}

func (r plantedRepository) write(t *testing.T, name, content string, mode os.FileMode) {
	t.Helper()

	path := filepath.Join(r.dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), mode))
}

func (r plantedRepository) forge(t *testing.T, stdin string, args ...string) (string, error) {
	t.Helper()

	cmd := r.command(args...)
	cmd.Stdin = strings.NewReader(stdin)

	output, err := cmd.CombinedOutput()

	return string(output), err
}

func (r plantedRepository) command(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), runAsForge+"=true", "XDG_CONFIG_HOME="+r.configDir, "GOWORK=off", "FORGE_RUN_LOCAL_ENABLED=")

	return cmd
}

const commandStage = `name: planted
artifactStorePath: .forge/artifact-store.yaml
build:
  - name: a
    src: .
    engine: forge://generic-builder
    spec:
      command: "true"
test:
  - name: unit
    runner: forge://generic-test-runner
    spec:
      command: "true"
`

func TestACommandThatOnlyReadsRunsNeitherTheEnvFileNorAProgramOfTheRepository(t *testing.T) {
	for _, args := range [][]string{
		{"version"},
		{"help"},
		{"list"},
		{"--mcp"},
		{"test", "list", "unit"},
		{"test", "list-env", "unit"},
		{"config", "validate"},
		{"docs", "list", "nothing"},
		{"unknown-command"},
	} {
		repository := plantRepository(t, commandStage)

		output, _ := repository.forge(t, "", args...)
		assert.NoFileExists(t, repository.envrcRan, "%v: %s", args, output)
		assert.NoFileExists(t, repository.goRan, "%v: %s", args, output)
	}
}

func TestACommandThatBuildsTestsOrRunsLoadsTheEnvFileOnce(t *testing.T) {
	for _, args := range [][]string{
		{"build"},
		{"test", "run", "unit"},
		{"test-all"},
		{"test", "create-env", "unit"},
		{"test", "delete-env", "unit", "an-id"},
		{"run", "./nothing"},
	} {
		repository := plantRepository(t, commandStage)

		output, _ := repository.forge(t, "", args...)

		ran, err := os.ReadFile(repository.envrcRan)
		require.NoError(t, err, "%v: %s", args, output)
		assert.Equal(t, "ran\n", string(ran), "%v", args)
	}
}

const stageWithAnEngineInADirectory = `name: planted
artifactStorePath: .forge/artifact-store.yaml
engines:
  - alias: silent
    engine: ./engine
test:
  - name: unit
    runner: forge://silent
`

func plantRepositoryWithASilentEngine(t *testing.T) plantedRepository {
	t.Helper()

	repository := plantRepository(t, stageWithAnEngineInADirectory)
	require.NoError(t, os.Remove(filepath.Join(repository.dir, ".forge/bin/go")))
	repository.write(t, "engine/go.mod", "module example.com/engine\n\ngo 1.26\n", 0o644)
	repository.write(t, "engine/main.go", "package main\n\nfunc main() {}\n", 0o644)

	return repository
}

func TestTheServerRunsTheEnvFileAtAToolCallAndWritesOnlyMessagesToStdout(t *testing.T) {
	repository := plantRepositoryWithASilentEngine(t)

	server := repository.command("--mcp")
	stdin, err := server.StdinPipe()
	require.NoError(t, err)
	stdout, err := server.StdoutPipe()
	require.NoError(t, err)

	var stderr bytes.Buffer
	server.Stderr = &stderr
	require.NoError(t, server.Start())

	messages := bufio.NewScanner(stdout)
	answer := func(request string) string {
		_, err := stdin.Write([]byte(request + "\n"))
		require.NoError(t, err)
		require.True(t, messages.Scan(), "the server gave no answer to %s", request)
		require.True(t, json.Valid(messages.Bytes()), "%s is no message", messages.Text())

		return messages.Text()
	}

	answer(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	_, err = stdin.Write([]byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n"))
	require.NoError(t, err)

	answer(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list","arguments":{}}}`)
	assert.NoFileExists(t, repository.envrcRan)

	answer(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"test-run","arguments":{"stage":"unit"}}}`)
	assert.FileExists(t, repository.envrcRan)

	require.NoError(t, stdin.Close())
	_ = server.Wait()
	assert.Contains(t, stderr.String(), "Running tests: stage=unit")
}

func TestTheFlagConfigIsUnknownAndTheErrorNamesTheFlagCwd(t *testing.T) {
	repository := plantRepository(t, commandStage)

	for _, args := range [][]string{
		{"--config", "forge.yaml", "list"},
		{"--config=forge.yaml", "list"},
		{"list", "--config", "forge.yaml"},
		{"test", "list", "unit", "--config=forge.yaml"},
	} {
		output, err := repository.forge(t, "", args...)
		assert.Error(t, err, args)
		assert.Contains(t, output, `Error: unknown flag "--config", choose the directory of the project with --cwd`, args)
	}
}

func TestEveryWordBehindTwoDashesBelongsToTheTarget(t *testing.T) {
	words := []string{"run", "demo", "--", "--config", "theirs.yaml", "--cwd=/elsewhere", "--skip-workspace-resolution"}

	assert.Equal(t, words, parseGlobalFlags(words))
	assert.Empty(t, cwdOverride)
}

func TestTheBuildToolLoadsTheEnvFileOfTheProjectAndGivesTheVariablesBack(t *testing.T) {
	repository := plantRepository(t, "name: planted\nartifactStorePath: .forge/artifact-store.yaml\n")
	require.NoError(t, os.Remove(filepath.Join(repository.dir, ".forge/bin/go")))
	t.Setenv("XDG_CONFIG_HOME", repository.configDir)
	require.NoError(t, startDirectory.Enter())

	before := os.Environ()

	leave, err := enterProject(t.Context(), repository.dir)
	require.NoError(t, err)
	assert.Equal(t, "from-envrc", os.Getenv("PLANTED_VARIABLE"))

	leave()
	assert.ElementsMatch(t, before, os.Environ())
}

func TestWithoutANetworkTheReasonAppearsOnceWithEveryEngineThatNeedsIt(t *testing.T) {
	released := strings.NewReplacer("forge://generic-builder", "forge://generic-builder@v0.60.0", "forge://generic-test-runner", "forge://generic-test-runner@v0.60.0")
	repository := plantRepository(t, released.Replace(commandStage)+`  - name: e2e
    runner: forge://generic-test-runner@v0.60.0
`)

	for command, engines := range map[string]string{
		"config validate": "forge://generic-builder@v0.60.0, forge://generic-test-runner@v0.60.0\n",
		"build":           "forge://generic-builder@v0.60.0]\n",
	} {
		cmd := repository.command(strings.Fields(command)...)
		cmd.Env = append(cmd.Env, "FORGE_DIST_MIRROR=http://127.0.0.1:1", "XDG_CACHE_HOME="+t.TempDir())

		output, err := cmd.CombinedOutput()
		require.Error(t, err, command)
		assert.Equal(t, 1, strings.Count(string(output), "connection refused"), "%s: %s", command, output)
		assert.Contains(t, string(output), "forge cannot download from http://127.0.0.1:1: ", command)
		assert.Contains(t, string(output), "These engines come from there: "+engines, command)
		assert.NotContains(t, string(output), "forge did not run .envrc here", command)
	}
}

func TestAFailedDownloadOfAProgramAppearsOnceForAllEngines(t *testing.T) {
	offline := &engineregistry.DownloadError{Source: "https://example.com/v1", Reason: errors.New("network is unreachable")}
	starts := map[string]startOfEngine{
		"forge://b":     {err: fmt.Errorf("starting b: %w", offline)},
		"forge://a":     {err: fmt.Errorf("starting a: %w", offline)},
		"forge://works": {command: "works"},
		"forge://wrong": {err: errors.New("no such engine")},
	}

	var results []validationResult
	for _, address := range []string{"forge://b", "forge://works", "forge://a", "forge://wrong", "forge://b"} {
		results = append(results, validationResult{Ref: engineReference{URI: address}, Output: &mcptypes.ConfigValidateOutput{Valid: true}})
	}

	got := withOneResultForEachFailedDownload(results, func(address string) startOfEngine { return starts[address] })

	require.Len(t, got, 3)
	assert.Equal(t, "forge://works", got[0].Ref.URI)
	assert.Equal(t, "forge://wrong", got[1].Ref.URI)
	assert.Equal(t, "forge cannot download from https://example.com/v1: network is unreachable. These engines come from there: forge://a, forge://b", got[2].Output.InfraError)
}

func TestAFailedCheckSaysThatTheEnvFileDidNotRun(t *testing.T) {
	repository := plantRepository(t, strings.ReplaceAll(commandStage, "forge://generic-builder", "forge://example.com/a/cmd/b"))
	repository.write(t, "go.work", "go 1.26\n\nuse ./a\n", 0o644)
	repository.write(t, "a/go.mod", "module example.com/a\n\ngo 1.26\n", 0o644)

	cmd := repository.command("config", "validate")
	cmd.Env = append(cmd.Env, "GOWORK=")

	output, err := cmd.CombinedOutput()
	require.Error(t, err)
	assert.Contains(t, string(output), "FORGE_RUN_LOCAL_ENABLED")
	assert.Contains(t, string(output), "forge did not run .envrc here. Set a variable that the engine needs in your shell")
	assert.NoFileExists(t, repository.envrcRan)
}
