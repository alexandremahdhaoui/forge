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
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func trustRegistryOnNodes(ctx context.Context, containerEngine, clusterName, host, clusterAddress string, caCertificates []byte) error {
	names, err := exec.CommandContext(ctx, "kind", "get", "nodes", "--name", clusterName).Output()
	if err != nil {
		return fmt.Errorf("listing the nodes of kind cluster %q: %w", clusterName, err)
	}

	nodes := strings.Fields(string(names))
	if len(nodes) == 0 {
		return fmt.Errorf("kind cluster %q has no nodes", clusterName)
	}

	directory := "/etc/containerd/certs.d/" + host
	for _, node := range nodes {
		if err := writeNodeFile(ctx, containerEngine, node, directory, "ca.crt", caCertificates); err != nil {
			return err
		}

		if err := writeNodeFile(ctx, containerEngine, node, directory, "hosts.toml", hostsToml(directory, clusterAddress)); err != nil {
			return err
		}
	}

	return nil
}

func hostsToml(directory, clusterAddress string) []byte {
	return fmt.Appendf(nil, "server = \"https://%s\"\nca = \"%s/ca.crt\"\n", clusterAddress, directory)
}

func writeNodeFile(ctx context.Context, containerEngine, node, directory, file string, content []byte) error {
	cmd := exec.CommandContext(ctx, containerEngine, "exec", "-i", node,
		"sh", "-c", `mkdir -p "$1" && cat > "$1/$2"`, "sh", directory, file)
	cmd.Stdin = bytes.NewReader(content)

	if answer, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("writing %s/%s on node %s: %w: %s", directory, file, node, err, bytes.TrimSpace(answer))
	}

	return nil
}
