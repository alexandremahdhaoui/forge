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
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTheToolCreateStopsWhenItsCallStops(t *testing.T) {
	workDir := t.TempDir()
	t.Chdir(workDir)
	writeForgeSpec(t, workDir, filepath.Join(workDir, "artifact-store.yaml"), "alias://setup", "forge://one")

	call, stop := context.WithCancel(t.Context())
	stop()

	_, err := NewHandlers().Create(call, CreateInput{Stage: "integration"})
	require.ErrorIs(t, err, context.Canceled)
	require.NoDirExists(t, filepath.Join(workDir, ".forge", "tmp"))
}
