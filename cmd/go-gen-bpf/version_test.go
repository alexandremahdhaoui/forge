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

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestAFixedVersionOfBpf2goRunsWithoutADemand(t *testing.T) {
	for demanded, want := range map[string]string{"": "v0.22.0", "v0.19.0": "v0.19.0"} {
		directory := t.TempDir()
		written := filepath.Join(directory, "calls")
		source := filepath.Join(directory, "program.c")
		script := "#!/bin/sh\necho \"$*\" >> " + written + "\n"

		require.NoError(t, os.WriteFile(source, nil, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(directory, "go"), []byte(script), 0o755))
		t.Setenv("PATH", directory)

		_, err := Build(t.Context(), mcptypes.BuildInput{Src: source, Dest: directory}, &Spec{Ident: "program", Bpf2goVersion: demanded})
		require.NoError(t, err)

		calls, err := os.ReadFile(written)
		require.NoError(t, err)
		assert.Contains(t, string(calls), "run github.com/cilium/ebpf/cmd/bpf2go@"+want+" --go-package ")
	}
}
