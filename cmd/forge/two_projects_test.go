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
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheLinterOfOneProjectNeverStartsTheProgramOfTheProjectBefore(t *testing.T) {
	withProgram := plantRepository(t, commandStage)
	withProgram.write(t, ".forge/bin/forge-factory", "#!/bin/sh\necho 'forge-factory: from the first project' >&2\nexit 1\n", 0o755)

	withoutProgram := plantRepository(t, commandStage)
	require.NoError(t, os.RemoveAll(filepath.Join(withoutProgram.dir, ".forge/bin")))

	installed := plantedRepository{dir: t.TempDir()}
	installed.write(t, "forge-factory", "#!/bin/sh\necho 'forge-factory: from the machine' >&2\nexit 1\n", 0o755)

	t.Setenv("XDG_CONFIG_HOME", withProgram.configDir)
	t.Setenv("PATH", installed.dir)
	require.NoError(t, startDirectory.Enter())

	assert.Equal(t, "from the first project", refusalOfTheFactoryFile(t, withProgram.dir))
	assert.Equal(t, installed.dir, os.Getenv("PATH"))
	assert.Equal(t, "from the machine", refusalOfTheFactoryFile(t, withoutProgram.dir))
}

func refusalOfTheFactoryFile(t *testing.T, project string) string {
	t.Helper()

	_, answer, err := handleLintTool(t.Context(), nil, LintInput{Path: "forge-factory.yaml", CWD: project})
	require.NoError(t, err)
	require.IsType(t, LintOutput{}, answer)

	findings := answer.(LintOutput).Findings
	require.Len(t, findings, 1)

	return findings[0].Message
}

func TestTheAnswerOfAnEngineIsForgottenWhenTheCallEnds(t *testing.T) {
	leave, err := setupCWD(t.Context(), "")
	require.NoError(t, err)

	declaredCapabilities["go run example.com/engine"] = map[string]any{"frozen": true}

	leave()
	assert.Empty(t, declaredCapabilities)
}
