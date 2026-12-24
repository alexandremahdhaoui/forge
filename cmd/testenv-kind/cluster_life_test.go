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
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fakeCommand(t *testing.T, name, script string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("writing fake %s: %v", name, err)
	}

	return path
}

func recordedCalls(t *testing.T, path string) []string {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading recorded calls: %v", err)
	}

	return strings.Split(strings.TrimSpace(string(content)), "\n")
}

func TestARootlessClusterStartsInAScopeThatOwnsItsControlGroups(t *testing.T) {
	got := createCommand([]string{"kind", "create", "cluster"}, true)
	want := []string{
		"systemd-run", "--user", "--scope", "--quiet", "--property=Delegate=yes", "--",
		"kind", "create", "cluster",
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("createCommand() = %q, want %q", got, want)
	}
}

func TestAClusterWithRootRightsStartsWithoutAScope(t *testing.T) {
	want := []string{"kind", "create", "cluster"}

	if got := createCommand(want, false); !reflect.DeepEqual(got, want) {
		t.Fatalf("createCommand() = %q, want %q", got, want)
	}
}

func TestTheContainerEngineSaysWhetherItRunsWithoutRoot(t *testing.T) {
	tests := map[string]struct {
		info string
		want bool
	}{
		"podman without root": {`{"host":{"security":{"rootless":true}}}`, true},
		"podman with root":    {`{"host":{"security":{"rootless":false}}}`, false},
		"docker without root": {`{"SecurityOptions":["name=seccomp,profile=builtin","name=rootless"]}`, true},
		"docker with root":    {`{"SecurityOptions":["name=seccomp,profile=builtin"]}`, false},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			engine := fakeCommand(t, "docker", "echo '"+tt.info+"'\n")

			got, err := runsWithoutRoot(engine)
			if err != nil {
				t.Fatalf("runsWithoutRoot() error = %v", err)
			}

			if got != tt.want {
				t.Errorf("runsWithoutRoot() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAnEngineThatDoesNotAnswerIsNamedInTheError(t *testing.T) {
	engine := fakeCommand(t, "docker", "echo 'no daemon' >&2\nexit 1\n")

	_, err := runsWithoutRoot(engine)
	if err == nil || !strings.Contains(err.Error(), engine) || !strings.Contains(err.Error(), "no daemon") {
		t.Fatalf("runsWithoutRoot() error = %v, want the engine and its message", err)
	}
}

func TestDeletingAClusterKillsItsNodesAndRetries(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	kind := fakeCommand(t, "kind", `echo "kind $*" >> `+calls+`
case "$1" in
get) echo reg-control-plane ;;
delete) [ "$(grep -c 'kind delete' `+calls+`)" -ge 2 ] ;;
esac
`)
	engine := fakeCommand(t, "docker", `echo "docker $*" >> `+calls+"\n")

	if err := doTeardown(cluster{Name: "reg"}, Envs{KindBinary: kind, ContainerEngine: engine}); err != nil {
		t.Fatalf("doTeardown() error = %v", err)
	}

	want := []string{
		"kind get nodes --name reg",
		"docker kill reg-control-plane",
		"kind delete cluster --name reg",
		"kind delete cluster --name reg",
	}
	if got := recordedCalls(t, calls); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestDeletingAClusterThatIsGoneKillsNothing(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	kind := fakeCommand(t, "kind", `echo "kind $*" >> `+calls+"\n")
	engine := fakeCommand(t, "docker", `echo "docker $*" >> `+calls+"\n")

	if err := doTeardown(cluster{Name: "reg"}, Envs{KindBinary: kind, ContainerEngine: engine}); err != nil {
		t.Fatalf("doTeardown() error = %v", err)
	}

	want := []string{"kind get nodes --name reg", "kind delete cluster --name reg"}
	if got := recordedCalls(t, calls); !reflect.DeepEqual(got, want) {
		t.Errorf("calls = %q, want %q", got, want)
	}
}

func TestAClusterThatCannotBeDeletedIsAnError(t *testing.T) {
	kind := fakeCommand(t, "kind", "[ \"$1\" = get ]\n")
	engine := fakeCommand(t, "docker", "")

	err := doTeardown(cluster{Name: "reg"}, Envs{KindBinary: kind, ContainerEngine: engine})
	if err == nil || !strings.Contains(err.Error(), `"reg"`) {
		t.Fatalf("doTeardown() error = %v, want an error that names the cluster", err)
	}
}
