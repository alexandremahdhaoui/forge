//go:build integration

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
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const kanikoImage = "gcr.io/kaniko-project/executor:latest"

var anImageDisappearedDuringTheRemoval = regexp.MustCompile(`reading image \\?"[0-9a-f]{64}\\?": locating image with ID \\?"[0-9a-f]{64}\\?": image not known`)

func (b *trialBuild) skipWithoutRuntime(t *testing.T) {
	t.Helper()

	if err := exec.Command(b.runtime, "info").Run(); err != nil {
		t.Skipf("%s answers with an error: %v", b.runtime, err)
	}

	if b.envs.BuildEngine != "kaniko" || exec.Command(b.runtime, "image", "inspect", kanikoImage).Run() == nil {
		return
	}

	if answer, err := exec.Command(b.runtime, "pull", kanikoImage).CombinedOutput(); err != nil {
		t.Skipf("the image of kaniko is not available: %s", answer)
	}
}

func (b *trialBuild) images(t *testing.T) []string {
	t.Helper()
	return b.lines(t, "images", "--all", "--quiet", "--no-trunc", "--filter", "label="+b.label)
}

func (b *trialBuild) tags(t *testing.T) []string {
	t.Helper()

	tags := b.lines(t, "images", "--filter", "label="+b.label, "--format", "{{.Repository}}:{{.Tag}}")
	for i, tag := range tags {
		tags[i] = strings.TrimPrefix(tag, "localhost/")
	}

	return tags
}

func (b *trialBuild) containers(t *testing.T) []string {
	t.Helper()
	return b.lines(t, "ps", "--all", "--quiet", "--filter", "volume="+b.directory)
}

func (b *trialBuild) deleteImages(t *testing.T) {
	t.Helper()

	parentsMayStay := false

	remove := func(images ...string) {
		answer, err := exec.Command(b.runtime, append([]string{"rmi"}, images...)...).CombinedOutput()
		assert.NoError(t, err, string(answer))

		parentsMayStay = parentsMayStay || anImageDisappearedDuringTheRemoval.Match(answer)
	}

	for _, tag := range b.tags(t) {
		remove(tag)
	}

	if parents := b.images(t); parentsMayStay && len(parents) > 0 {
		remove(parents...)
	}

	assert.Empty(t, b.images(t))
}

func checkThatABuildLeavesOnlyItsImage(t *testing.T, buildEngine string) {
	t.Helper()

	trial := newTrialBuild(t, buildEngine, "ARG TEST_ARG\nLABEL argument=$TEST_ARG\n")
	trial.skipWithoutRuntime(t)
	assert.Empty(t, trial.images(t))
	assert.Empty(t, trial.containers(t))

	defer trial.deleteImages(t)

	require.NoError(t, trial.build())

	assert.Equal(t, []string{trial.spec.Name + ":latest", trial.spec.Name + ":v1"}, trial.tags(t))
	assert.Equal(t, []string{"value"}, trial.lines(t, "image", "inspect", "--format", `{{index .Config.Labels "argument"}}`, trial.spec.Name+":v1"))
	assert.Empty(t, trial.containers(t))
	assert.Equal(t, []string{"Containerfile"}, namesIn(t, trial.directory))

	require.Len(t, trial.store.Artifacts, 1)
	artifact := trial.store.Artifacts[0]
	assert.Equal(t, trial.spec.Name, artifact.Name)
	assert.Equal(t, forge.TypeContainer, artifact.Type)
	assert.Equal(t, "v1", artifact.Version)
	assert.Equal(t, trial.spec.Name+":v1", artifact.Location)
}

func TestBuildContainerDocker(t *testing.T) {
	checkThatABuildLeavesOnlyItsImage(t, "docker")
}

func TestBuildContainerKaniko(t *testing.T) {
	checkThatABuildLeavesOnlyItsImage(t, "kaniko")
}

func TestBuildContainerPodman(t *testing.T) {
	checkThatABuildLeavesOnlyItsImage(t, "podman")
}

func TestAFailedBuildWithKanikoLeavesNothing(t *testing.T) {
	trial := newTrialBuild(t, "kaniko", "COPY missing /missing\n")
	trial.skipWithoutRuntime(t)

	defer trial.deleteImages(t)

	require.ErrorIs(t, trial.build(), errBuildingContainer)
	assert.Empty(t, trial.images(t))
	assert.Empty(t, trial.containers(t))
	assert.Equal(t, []string{"Containerfile"}, namesIn(t, trial.directory))
	assert.Empty(t, trial.store.Artifacts)
}
