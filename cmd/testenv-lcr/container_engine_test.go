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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func engineThatWritesItsCalls(t *testing.T, ending string) (engine string, calls func() string) {
	t.Helper()

	written := filepath.Join(t.TempDir(), "calls")
	engine = fakeCommand(t, "podman", `echo "$* < $([ "$1" = pull ] || cat)" >> `+written+"\n"+ending+"\n")

	return engine, func() string {
		answer, err := os.ReadFile(written)
		require.NoError(t, err)
		return string(answer)
	}
}

func TestARemoteImageIsPulledAfterALoginWhosePasswordNeverStandsInTheArguments(t *testing.T) {
	private := ImageSource{
		Name: "registry.example.com/team/app:v1",
		BasicAuth: BasicAuth{
			Username: ValueFrom{Literal: "me"},
			Password: ValueFrom{Literal: "secret"},
		},
	}

	for name, test := range map[string]struct {
		image ImageSource
		want  string
	}{
		"a public image":  {ImageSource{Name: "registry.example.com/team/app:v1"}, "pull registry.example.com/team/app:v1 < \n"},
		"a private image": {private, "login registry.example.com --username me --password-stdin < secret\npull registry.example.com/team/app:v1 < \n"},
	} {
		t.Run(name, func(t *testing.T) {
			engine, calls := engineThatWritesItsCalls(t, "")

			require.NoError(t, pullRemoteImage(t.Context(), engine, test.image, ParseImageName(test.image.Name)))
			assert.Equal(t, test.want, calls())
		})
	}
}

func TestARemoteImageThatCannotBePulledIsNamed(t *testing.T) {
	engine, _ := engineThatWritesItsCalls(t, "exit 1")
	image := ImageSource{Name: "registry.example.com/team/app:v1"}

	err := pullRemoteImage(t.Context(), engine, image, ParseImageName(image.Name))
	assert.ErrorContains(t, err, `pulling image "registry.example.com/team/app:v1"`)
}

func TestThePasswordOfTheRegistryNeverStandsInTheArguments(t *testing.T) {
	engine, calls := engineThatWritesItsCalls(t, "echo user:hash")
	cluster := fakeCluster(t)

	credentials, err := createCredentials(t.Context(), cluster, engine, "registry", filepath.Join(t.TempDir(), "credentials"))
	require.NoError(t, err)

	arguments, input, _ := strings.Cut(strings.TrimSpace(calls()), " < ")
	assert.NotContains(t, arguments, credentials.Password)
	assert.Equal(t, credentials.Password, input)

	secret := &corev1.Secret{}
	require.NoError(t, cluster.Get(t.Context(), client.ObjectKey{Namespace: "registry", Name: credentialSecretName}, secret))
	assert.Equal(t, "user:hash\n", string(secret.Data[htpasswdFile]))
}
