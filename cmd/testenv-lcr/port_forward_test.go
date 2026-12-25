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
	"strconv"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
)

func fakeCommand(t *testing.T, name, script string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatalf("writing fake %s: %v", name, err)
	}

	return path
}

func putOnPath(t *testing.T, command string) {
	t.Helper()
	t.Setenv("PATH", filepath.Dir(command)+":"+os.Getenv("PATH"))
}

func TestTheForwardedAddressIsTheOneThatKubectlChose(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	putOnPath(t, fakeCommand(t, "kubectl", "echo $$ > "+pidFile+`
echo 'Forwarding from 127.0.0.1:41873 -> 5000'
exec sleep 60
`))

	address, stop, err := forwardRegistry(context.Background(), "kubeconfig", "testenv-lcr")
	if err != nil {
		t.Fatalf("forwardRegistry() error = %v", err)
	}

	if address != "127.0.0.1:41873" {
		t.Errorf("address = %q, want 127.0.0.1:41873", address)
	}

	stop()

	content, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("reading pid: %v", err)
	}

	pid, err := strconv.Atoi(strings.TrimSpace(string(content)))
	if err != nil {
		t.Fatalf("parsing pid: %v", err)
	}

	if cmdutil.Runs(pid) {
		t.Errorf("kubectl still runs as process %d after stop", pid)
	}
}

func TestAPortForwardThatEndsWithoutAnAddressIsAnError(t *testing.T) {
	putOnPath(t, fakeCommand(t, "kubectl", "echo 'error: services \"testenv-lcr\" not found' >&2\nexit 1\n"))

	if _, _, err := forwardRegistry(context.Background(), "kubeconfig", "my-namespace"); err == nil ||
		!strings.Contains(err.Error(), "my-namespace") {
		t.Fatalf("forwardRegistry() error = %v, want an error that names the namespace", err)
	}
}
