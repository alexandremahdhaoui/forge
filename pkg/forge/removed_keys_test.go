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

package forge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func readSpecText(t *testing.T, text string) error {
	t.Helper()

	path := filepath.Join(t.TempDir(), "forge.yaml")
	require.NoError(t, os.WriteFile(path, []byte("name: p\nartifactStorePath: store.yaml\n"+text), 0o600))

	_, err := ReadSpecFromPath(path)

	return err
}

func TestEveryLineWithARemovedKeyIsNamedWithItsRepair(t *testing.T) {
	err := readSpecText(t, `run:
  - {name: a, src: ./a, factory: f, engine: "forge://generic-runner"}
  - {name: b, src: ./b, factory: f}
  - {name: c, src: ./c, factory: f, engine: "forge://generic-runner"}
`)

	require.ErrorContains(t, err, "run[0].engine: is no longer a key of forge.yaml, delete this line")
	require.ErrorContains(t, err, "run[2].engine")
	require.NotContains(t, err.Error(), "run[1]")
}

func TestARemovedKeyAtTheTopOfTheFileIsNamedWithItsRepair(t *testing.T) {
	require.ErrorContains(t, readSpecText(t, "cu: {compoURL: x}\n"), "cu: is no longer a key of forge.yaml, delete it")
}

func TestABuildEntryWithAContextAndATestStageWithAFilterAreBothNamed(t *testing.T) {
	err := readSpecText(t, `build:
  - {name: a, src: ./a, engine: "forge://go-build", context: ../b}
test:
  - {name: unit, runner: "forge://go-test", envPropagation: {disabled: true}}
`)

	require.ErrorContains(t, err, "build[0].context: is no longer a key of forge.yaml")
	require.ErrorContains(t, err, "test[0].envPropagation: is no longer a key of forge.yaml")
}

func TestTheSpecOfAnEntryMayHoldTheNameOfARemovedKey(t *testing.T) {
	require.NoError(t, readSpecText(t, `build:
  - {name: a, src: ./a, engine: "forge://generic-builder", spec: {command: sh, context: ./b}}
`))
}

func TestATestRunnerAliasIsNamedWithItsRepair(t *testing.T) {
	err := readSpecText(t, `engines:
  - alias: all-tests
    type: test-runner
    testRunner:
      - engine: forge://go-test
`)

	require.ErrorContains(t, err, "engines[0].testRunner: is no longer a key of forge.yaml, delete this alias")
}

func TestARunTargetNeedsNoEngine(t *testing.T) {
	require.NoError(t, readSpecText(t, `run:
  - {name: a, src: ./a, factory: f, spec: {command: sh, args: [run.sh]}}
`))
}
