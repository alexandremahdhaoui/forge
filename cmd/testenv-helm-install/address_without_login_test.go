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
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheAddressOfAChartIsPrintedWithoutItsPassword(t *testing.T) {
	const address = "https://user:SECRET@127.0.0.1:1/charts"

	directory := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(directory, "helm"), []byte("#!/bin/sh\necho \"cannot reach $4\"\nexit 1\n"), 0o755))
	t.Setenv("PATH", directory+":"+os.Getenv("PATH"))

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	_, _, err := privateHelmRepo(address)
	require.ErrorContains(t, err, "cannot reach https://127.0.0.1:1/charts")
	assert.NotContains(t, err.Error(), "SECRET")

	_, _, err = cloneGitRepository(ChartSpec{Url: address, GitBranch: "main", ChartPath: "a"}, t.TempDir())
	require.ErrorContains(t, err, "failed to clone git repository https://127.0.0.1:1/charts")
	assert.NotContains(t, err.Error(), "SECRET")
	assert.NotContains(t, logged.String(), "SECRET")
}
