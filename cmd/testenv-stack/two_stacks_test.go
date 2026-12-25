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
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/process"
)

func TestEachOfTwoStacksInOneEnvironmentStopsItsOwnServices(t *testing.T) {
	root, tmpDir := t.TempDir(), t.TempDir()
	writeBinary(t, root, "server", fakeService)

	create := func(name string) (*engineframework.TestEnvArtifact, int) {
		artifact, err := Create(
			context.Background(),
			engineframework.CreateInput{TestID: "t1", TmpDir: tmpDir, RootDir: root},
			&Spec{Services: []Service{{Name: name, Binary: "server", AddrEnv: "ADDRESS", ReadyTimeoutSeconds: 5}}},
		)
		require.NoError(t, err)

		pid, err := strconv.Atoi(artifact.Metadata["testenv-stack."+name+".pid"])
		require.NoError(t, err)

		return artifact, pid
	}

	stop := func(artifact *engineframework.TestEnvArtifact) {
		require.NoError(t, Delete(context.Background(), engineframework.DeleteInput{TestID: "t1", Metadata: artifact.Metadata}, nil))
	}

	first, firstPID := create("first")
	second, secondPID := create("second")

	_, err := Create(
		context.Background(),
		engineframework.CreateInput{TestID: "t1", TmpDir: tmpDir, RootDir: root},
		&Spec{Services: []Service{{Name: "first", Binary: "server", AddrEnv: "ADDRESS", ReadyTimeoutSeconds: 5}}},
	)
	assert.ErrorContains(t, err, `the test environment already has a service "first", give each service its own name`)

	stop(second)
	assert.Eventually(t, func() bool { return !process.Runs(secondPID) }, 5*time.Second, 20*time.Millisecond)
	assert.True(t, process.Runs(firstPID), "the delete of the second stack stopped the first stack")

	stop(first)
	assert.Eventually(t, func() bool { return !process.Runs(firstPID) }, 5*time.Second, 20*time.Millisecond, "the first stack still runs")
}
