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
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"time"
)

const portForwardTimeout = 30 * time.Second

var forwardedAddress = regexp.MustCompile(`^Forwarding from (127\.0\.0\.1:\d+) -> `)

func forwardRegistry(ctx context.Context, kubeconfigPath, namespace string) (string, func(), error) {
	ctx, cancel := context.WithCancel(ctx)

	cmd := exec.CommandContext(ctx, "kubectl", "port-forward",
		"--kubeconfig", kubeconfigPath,
		"--namespace", namespace,
		"--address", "127.0.0.1",
		"svc/"+Name, fmt.Sprintf(":%d", containerRegistryPort))
	cmd.Stderr = os.Stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return "", nil, fmt.Errorf("opening the output of kubectl port-forward: %w", err)
	}

	if err := cmd.Start(); err != nil {
		cancel()
		return "", nil, fmt.Errorf("starting kubectl port-forward: %w", err)
	}

	stop := func() {
		cancel()
		_ = cmd.Wait()
	}

	deadline := time.AfterFunc(portForwardTimeout, cancel)
	defer deadline.Stop()

	lines := bufio.NewScanner(stdout)
	for lines.Scan() {
		if match := forwardedAddress.FindStringSubmatch(lines.Text()); match != nil {
			go func() { _, _ = io.Copy(io.Discard, stdout) }()
			return match[1], stop, nil
		}
	}

	stop()

	return "", nil, fmt.Errorf("kubectl port-forward to svc/%s in namespace %s ended without an address", Name, namespace)
}
