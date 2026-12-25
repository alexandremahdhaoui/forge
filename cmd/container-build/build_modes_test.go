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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestBuildContainerDispatcher(t *testing.T) {
	trial := newTrialBuild(t, "invalid", "")
	assert.ErrorContains(t, trial.build(), "unsupported container engine")
}

func fakeRuntime(t *testing.T, script string) (calls string) {
	t.Helper()

	directory := t.TempDir()
	calls = filepath.Join(directory, "calls")
	require.NoError(t, os.WriteFile(filepath.Join(directory, kanikoRuntime), []byte("#!/bin/sh\necho \"$@\" >> "+calls+"\n"+script), 0o755))
	t.Setenv("PATH", directory+string(os.PathListSeparator)+os.Getenv("PATH"))

	return calls
}

func stdoutOfANativeBuild(t *testing.T, buildEngine string, isMCPMode bool) string {
	t.Helper()

	programs := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(programs, buildEngine), []byte("#!/bin/sh\necho "+buildEngine+" builds\n"), 0o755))
	t.Setenv("PATH", programs)

	stdout, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
	require.NoError(t, err)

	before := os.Stdout
	os.Stdout = stdout

	err = buildContainer(Envs{BuildEngine: buildEngine}, forge.BuildSpec{Name: "app", Src: "Containerfile"}, "v1", "", &forge.ArtifactStore{}, isMCPMode, ".")
	os.Stdout = before

	require.NoError(t, err)
	require.NoError(t, stdout.Close())

	written, err := os.ReadFile(stdout.Name())
	require.NoError(t, err)

	return string(written)
}

func TestABuildStartsTheProgramThatTheVariableNames(t *testing.T) {
	for _, buildEngine := range []string{"docker", "podman"} {
		t.Run(buildEngine, func(t *testing.T) {
			assert.Contains(t, stdoutOfANativeBuild(t, buildEngine, false), buildEngine+" builds\n")
		})
	}
}

func TestABuildForAnMCPClientWritesNothingToStdout(t *testing.T) {
	assert.Empty(t, stdoutOfANativeBuild(t, "podman", true))
}

func TestAStopDuringABuildWithKanikoStopsTheContainerAndRemovesItsFile(t *testing.T) {
	for _, stop := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		t.Run(stop.String(), func(t *testing.T) { stopABuildWithKaniko(t, stop) })
	}
}

func stopABuildWithKaniko(t *testing.T, stop syscall.Signal) {
	t.Helper()

	trial := newTrialBuild(t, "kaniko", "")
	calls := fakeRuntime(t, "trap 'echo stopped >> "+trial.envs.KanikoCacheDir+"/stopped; exit 143' TERM\ntouch .ignore."+trial.spec.Name+".tar started\nwhile :; do sleep 0.05; done\n")

	answer := make(chan error, 1)
	go func() { answer <- trial.build() }()

	require.Eventually(t, func() bool { return slices.Contains(namesIn(t, trial.directory), "started") }, 30*time.Second, 10*time.Millisecond)
	require.NoError(t, syscall.Kill(os.Getpid(), stop))

	select {
	case err := <-answer:
		require.ErrorIs(t, err, errBuildingContainer)
	case <-time.After(30 * time.Second):
		t.Fatal("the build still runs")
	}

	assert.FileExists(t, filepath.Join(trial.envs.KanikoCacheDir, "stopped"))
	assert.Equal(t, []string{"Containerfile", "started"}, namesIn(t, trial.directory))

	written, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(string(written), "run --rm "), "%s", written)
}

func TestAnImageOfKanikoThatGetsNoNameIsRemoved(t *testing.T) {
	trial := newTrialBuild(t, "kaniko", "")
	calls := fakeRuntime(t, "case \"$1\" in load) echo 'Loaded image: forge-handover/x:latest' ;; tag) exit 1 ;; esac\n")

	require.ErrorIs(t, trial.build(), errBuildingContainer)

	written, err := os.ReadFile(calls)
	require.NoError(t, err)
	assert.Contains(t, string(written), "\nrmi forge-handover/x:latest\n")
}

func TestAddArtifactToStore(t *testing.T) {
	store := forge.ArtifactStore{}
	add := func(version, timestamp string) {
		addArtifactToStore(&store, "test-container", version, timestamp, nil, nil, nil)
	}

	add("abc123def", "2024-01-01T00:00:00Z")
	require.Len(t, store.Artifacts, 1)
	assert.Equal(t, forge.Artifact{
		Name: "test-container", Type: forge.TypeContainer, Location: "test-container:abc123def",
		Version: "abc123def", Timestamp: "2024-01-01T00:00:00Z",
	}, store.Artifacts[0])

	add("xyz789abc", "2024-01-02T00:00:00Z")
	require.Len(t, store.Artifacts, 2)
	assert.Equal(t, "xyz789abc", store.Artifacts[1].Version)

	add("xyz789abc", "2024-01-03T00:00:00Z")
	require.Len(t, store.Artifacts, 2)
	assert.Equal(t, "2024-01-03T00:00:00Z", store.Artifacts[1].Timestamp)
}

func TestTagImage(t *testing.T) {
	assert.Error(t, tagImage("nonexistent-engine-xyz", "test-image:latest", "test-image:v1", false))
}

func TestGetImageIDFromTar(t *testing.T) {
	_, err := getImageIDFromTar("docker", filepath.Join(t.TempDir(), "nonexistent.tar"))
	assert.ErrorContains(t, err, "getting image ID from tar")
}

const (
	aCachedImageDisappeared = "Error: checking if cached image exists from a previous build: getting top layer info: layer not known"
	aListedImageDisappeared = `Error: reading image "268f3335384be500b07a0a4b9c80d014fee5374575ea0ff0faa9b5f27886cf92": locating image with ID "268f3335384be500b07a0a4b9c80d014fee5374575ea0ff0faa9b5f27886cf92": image not known`
)

func runtimeThatFails(t *testing.T, times int, answer string) (tries func() int) {
	t.Helper()

	calls := fakeRuntime(t, fmt.Sprintf("[ $(wc -l < \"$(dirname \"$0\")/calls\") -gt %d ] || { echo '%s' >&2; exit 125; }\necho found\n", times, answer))

	return func() int {
		written, err := os.ReadFile(calls)
		require.NoError(t, err)

		return strings.Count(string(written), "\n")
	}
}

func TestABuildStartsAgainWhenAnotherProcessDeletesAnImage(t *testing.T) {
	trial := newTrialBuild(t, "docker", "")
	tries := runtimeThatFails(t, 2, aCachedImageDisappeared)

	require.NoError(t, trial.build())
	assert.Equal(t, 3, tries())
}

func TestABuildFailsWhenImagesDisappearDuringEveryTry(t *testing.T) {
	trial := newTrialBuild(t, "docker", "")
	tries := runtimeThatFails(t, 100, aCachedImageDisappeared)

	require.ErrorIs(t, trial.build(), errBuildingContainer)
	assert.Equal(t, 5, tries())
}

func TestABuildWithAnyOtherErrorFailsAtOnce(t *testing.T) {
	for _, answer := range []string{
		"Error: layer not known",
		"Error: image-of-a-person:1: image not known",
		"STEP 2/3: RUN echo " + aCachedImageDisappeared,
		aCachedImageDisappeared + " in a longer text",
	} {
		t.Run(answer, func(t *testing.T) {
			trial := newTrialBuild(t, "docker", "")
			tries := runtimeThatFails(t, 100, answer)

			require.ErrorIs(t, trial.build(), errBuildingContainer)
			assert.Equal(t, 1, tries())
		})
	}
}

func TestAListOfImagesStartsAgainWhenAnotherProcessDeletesAnImage(t *testing.T) {
	trial := newTrialBuild(t, "docker", "")
	tries := runtimeThatFails(t, 2, aListedImageDisappeared)

	assert.Equal(t, []string{"found"}, trial.lines(t, "images"))
	assert.Equal(t, 3, tries())
}
