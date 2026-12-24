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
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheProgramAnswersEveryCase(t *testing.T) {
	var out bytes.Buffer
	require.NoError(t, run([]string{"answers"}, &out))

	answers := map[string][]map[string]any{}
	require.NoError(t, json.Unmarshal(out.Bytes(), &answers))

	assert.NotEmpty(t, answers["a_wrong_key_names_the_nearest_key"])
	assert.NotNil(t, answers["a_correct_file_has_no_finding"])
	assert.Empty(t, answers["a_correct_file_has_no_finding"])
}

func TestTheProgramWritesTheListOfCases(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "cases")
	require.NoError(t, run([]string{"list", directory}, &bytes.Buffer{}))

	for _, name := range []string{"README.md", "keys.yaml"} {
		want, err := os.ReadFile(name)
		require.NoError(t, err)

		got, err := os.ReadFile(filepath.Join(directory, name))
		require.NoError(t, err)
		assert.Equal(t, string(want), string(got))
	}
}

func TestTheProgramRefusesAnUnknownCommand(t *testing.T) {
	assert.ErrorContains(t, run(nil, &bytes.Buffer{}), "answers")
	assert.ErrorContains(t, run([]string{"list"}, &bytes.Buffer{}), "list DIRECTORY")
}
