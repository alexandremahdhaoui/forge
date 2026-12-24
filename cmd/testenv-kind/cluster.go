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
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

const (
	kindConfigContent = `kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
containerdConfigPatches:
- |-
  [plugins."io.containerd.grpc.v1.cri".registry]
    config_path = "/etc/containerd/certs.d"
`

	deleteAttempts          = 3
	pauseBetweenDeleteTries = time.Second
)

type Envs struct {
	KindBinary      string `env:"KIND_BINARY,required"`
	ContainerEngine string `env:"CONTAINER_ENGINE"     envDefault:"docker"`
}

type cluster struct {
	Name           string
	KubeconfigPath string
}

func readEnvs() (Envs, error) {
	envs := Envs{}
	if err := env.Parse(&envs); err != nil {
		return Envs{}, fmt.Errorf("parsing environment variables: %w", err)
	}

	return envs, nil
}

func generateKindConfig(tmpDir string) (string, error) {
	configPath := filepath.Join(tmpDir, "kind-config.yaml")
	if err := os.WriteFile(configPath, []byte(kindConfigContent), 0o600); err != nil {
		return "", fmt.Errorf("writing kind config %s: %w", configPath, err)
	}

	return configPath, nil
}

func doSetup(target cluster, envs Envs) error {
	configPath, err := generateKindConfig(filepath.Dir(target.KubeconfigPath))
	if err != nil {
		return err
	}

	rootless, err := runsWithoutRoot(envs.ContainerEngine)
	if err != nil {
		return err
	}

	command := createCommand([]string{
		envs.KindBinary, "create", "cluster",
		"--name", target.Name,
		"--kubeconfig", target.KubeconfigPath,
		"--config", configPath,
		"--wait", "5m",
	}, rootless)

	if err := runWithLogs(command...); err != nil {
		return fmt.Errorf("creating kind cluster %q: %w", target.Name, err)
	}

	return nil
}

func createCommand(kindCreate []string, rootless bool) []string {
	if !rootless {
		return kindCreate
	}

	return append([]string{
		"systemd-run", "--user", "--scope", "--quiet", "--property=Delegate=yes", "--",
	}, kindCreate...)
}

func runsWithoutRoot(containerEngine string) (bool, error) {
	info, err := output(containerEngine, "info", "--format", "{{json .}}")
	if err != nil {
		return false, fmt.Errorf("asking %s whether it runs without root: %w", containerEngine, err)
	}

	compact := strings.ReplaceAll(info, " ", "")

	return strings.Contains(compact, `"rootless":true`) || strings.Contains(compact, `"name=rootless"`), nil
}

func doTeardown(target cluster, envs Envs) error {
	killNodes(target.Name, envs)

	var err error
	for attempt := range deleteAttempts {
		if attempt > 0 {
			time.Sleep(pauseBetweenDeleteTries)
		}

		if err = runWithLogs(envs.KindBinary, "delete", "cluster", "--name", target.Name); err == nil {
			break
		}

		log.Printf("Attempt %d of %d to delete kind cluster %q failed: %v", attempt+1, deleteAttempts, target.Name, err)
	}

	if err != nil {
		return fmt.Errorf("deleting kind cluster %q: %w", target.Name, err)
	}

	if target.KubeconfigPath == "" {
		return nil
	}

	if err := os.Remove(target.KubeconfigPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing kubeconfig: %w", err)
	}

	return nil
}

func killNodes(clusterName string, envs Envs) {
	names, err := output(envs.KindBinary, "get", "nodes", "--name", clusterName)
	if err != nil {
		log.Printf("Listing the nodes of kind cluster %q failed: %v", clusterName, err)
		return
	}

	nodes := strings.Fields(names)
	if len(nodes) == 0 {
		return
	}

	if err := runWithLogs(append([]string{envs.ContainerEngine, "kill"}, nodes...)...); err != nil {
		log.Printf("Killing the nodes of kind cluster %q failed: %v", clusterName, err)
	}
}

func output(command string, args ...string) (string, error) {
	answer, err := exec.Command(command, args...).Output()

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
	}

	if err != nil {
		return "", err
	}

	return string(answer), nil
}

func runWithLogs(command ...string) error {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
