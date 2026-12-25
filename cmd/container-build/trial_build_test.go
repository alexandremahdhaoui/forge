//go:build unit || integration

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
	"crypto/rand"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

type trialBuild struct {
	runtime, directory, label string
	envs                      Envs
	spec                      forge.BuildSpec
	store                     forge.ArtifactStore
}

func newTrialBuild(t *testing.T, buildEngine, lines string) *trialBuild {
	t.Helper()

	id := strings.ToLower(rand.Text())
	trial := &trialBuild{
		runtime:   buildEngine,
		directory: t.TempDir(),
		label:     "forge-test=" + id,
		envs:      Envs{BuildEngine: buildEngine, BuildArgs: []string{"TEST_ARG=value"}, KanikoCacheDir: t.TempDir()},
		spec:      forge.BuildSpec{Name: "forge-test-" + id, Src: "Containerfile", Engine: "forge://container-build"},
	}

	if buildEngine == "kaniko" {
		trial.runtime = kanikoRuntime
	}

	t.Chdir(trial.directory)
	require.NoError(t, os.WriteFile("Containerfile", []byte("FROM scratch\nLABEL "+trial.label+"\n"+lines), 0o644))

	return trial
}

func (b *trialBuild) build() error {
	return buildContainer(b.envs, b.spec, "v1", "2024-01-01T00:00:00Z", &b.store, true, b.directory)
}

func (b *trialBuild) lines(t *testing.T, args ...string) []string {
	t.Helper()

	var output bytes.Buffer

	require.NoError(t, repeatWhileImagesDisappear(func(stderr io.Writer) error {
		output.Reset()

		list := exec.Command(b.runtime, args...)
		list.Stdout, list.Stderr = &output, stderr

		return list.Run()
	}))

	lines := strings.Fields(output.String())
	slices.Sort(lines)

	return slices.Compact(lines)
}

func namesIn(t *testing.T, directory string) []string {
	t.Helper()

	entries, err := os.ReadDir(directory)
	require.NoError(t, err)

	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}

	return names
}
