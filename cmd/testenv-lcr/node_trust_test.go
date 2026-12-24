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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEachNodeReachesTheRegistryByItsClusterAddress(t *testing.T) {
	const host = "testenv-lcr.testenv-lcr.svc.cluster.local:5000"

	root := t.TempDir()
	putOnPath(t, fakeCommand(t, "kind", `[ "$*" = "get nodes --name demo" ] && printf 'demo-control-plane\ndemo-worker\n'`+"\n"))
	engine := fakeCommand(t, "podman", `node=$3
script=$6
exec sh -c "$script" sh "`+root+`/$node$8" "$9"
`)

	if err := trustRegistryOnNodes(context.Background(), engine, "demo", host, "10.96.0.7:5000", []byte("authority")); err != nil {
		t.Fatalf("trustRegistryOnNodes() error = %v", err)
	}

	want := map[string]string{
		"ca.crt": "authority",
		"hosts.toml": `server = "https://10.96.0.7:5000"
ca = "/etc/containerd/certs.d/` + host + `/ca.crt"
`,
	}

	for _, node := range []string{"demo-control-plane", "demo-worker"} {
		for file, content := range want {
			got, err := os.ReadFile(filepath.Join(root, node, "etc/containerd/certs.d", host, file))
			if err != nil {
				t.Fatalf("reading %s of %s: %v", file, node, err)
			}

			if string(got) != content {
				t.Errorf("%s of %s = %q, want %q", file, node, got, content)
			}
		}
	}
}

func TestAClusterWithoutNodesIsAnError(t *testing.T) {
	putOnPath(t, fakeCommand(t, "kind", "exit 0\n"))

	err := trustRegistryOnNodes(context.Background(), "docker", "demo", "host:5000", "10.96.0.7:5000", nil)
	if err == nil || !strings.Contains(err.Error(), "demo") {
		t.Fatalf("trustRegistryOnNodes() error = %v, want an error that names the cluster", err)
	}
}

func TestANodeThatRefusesAFileIsNamedInTheError(t *testing.T) {
	putOnPath(t, fakeCommand(t, "kind", "echo demo-control-plane\n"))
	engine := fakeCommand(t, "docker", "cat > /dev/null\necho 'read-only file system' >&2\nexit 1\n")

	err := trustRegistryOnNodes(context.Background(), engine, "demo", "host:5000", "10.96.0.7:5000", nil)
	if err == nil || !strings.Contains(err.Error(), "demo-control-plane") || !strings.Contains(err.Error(), "read-only file system") {
		t.Fatalf("trustRegistryOnNodes() error = %v, want the node and the answer of the engine", err)
	}
}
