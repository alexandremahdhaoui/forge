//go:build cluster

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
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"sigs.k8s.io/yaml"
)

const (
	stageImage    = "for-testing-purposes:latest"
	kubeconfigKey = "FORGE_ARTIFACT_TESTENV_KIND_KUBECONFIG"
	hostKey       = "FORGE_METADATA_TESTENV_LCR_REGISTRYFQDN"
	namespaceKey  = "FORGE_METADATA_TESTENV_LCR_NAMESPACE"
)

func fromStage(t *testing.T, key string) string {
	t.Helper()

	value := os.Getenv(key)
	if value == "" {
		t.Fatalf("%s is empty: this test needs the environment of `forge test run cluster`", key)
	}

	return value
}

func kubectl(t *testing.T, stdin string, args ...string) string {
	t.Helper()

	cmd := exec.Command("kubectl", append([]string{"--kubeconfig", fromStage(t, kubeconfigKey)}, args...)...)
	cmd.Stdin = strings.NewReader(stdin)

	answer, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kubectl %s: %v\n%s", strings.Join(args, " "), err, answer)
	}

	return strings.TrimSpace(string(answer))
}

func stageRegistry(t *testing.T) registryEndpoint {
	t.Helper()

	caCertificates, err := os.ReadFile(fromStage(t, "FORGE_ARTIFACT_TESTENV_LCR_CA_CRT"))
	if err != nil {
		t.Fatalf("reading certificate authority: %v", err)
	}

	content, err := os.ReadFile(fromStage(t, "FORGE_ARTIFACT_TESTENV_LCR_CREDENTIALS_YAML"))
	if err != nil {
		t.Fatalf("reading credentials: %v", err)
	}

	var credentials Credentials
	if err := yaml.Unmarshal(content, &credentials); err != nil {
		t.Fatalf("decoding credentials: %v", err)
	}

	address, stop, err := forwardRegistry(context.Background(), fromStage(t, kubeconfigKey), fromStage(t, namespaceKey))
	if err != nil {
		t.Fatalf("forwardRegistry() error = %v", err)
	}
	t.Cleanup(stop)

	return registryEndpoint{
		Host:           fromStage(t, hostKey),
		ForwardedTo:    address,
		CACertificates: caCertificates,
		Credentials:    credentials,
	}
}

func TestAnImageTravelsToTheRegistryAndBack(t *testing.T) {
	registry := stageRegistry(t)

	if err := pushImage(context.Background(), fromStage(t, "CONTAINER_ENGINE"), stageImage, t.TempDir(), registry); err != nil {
		t.Fatalf("pushImage() error = %v", err)
	}

	transport, err := registry.transport()
	if err != nil {
		t.Fatalf("transport() error = %v", err)
	}

	tag, err := name.NewTag(registry.Host + "/" + stageImage)
	if err != nil {
		t.Fatalf("naming image: %v", err)
	}

	image, err := remote.Image(tag, remote.WithTransport(transport), remote.WithAuth(&authn.Basic{
		Username: registry.Credentials.Username, Password: registry.Credentials.Password,
	}))
	if err != nil {
		t.Fatalf("reading image from the registry: %v", err)
	}

	inRegistry, err := image.ConfigName()
	if err != nil {
		t.Fatalf("reading the id of the image: %v", err)
	}

	local, err := exec.Command(fromStage(t, "CONTAINER_ENGINE"), "inspect", "--type=image", "--format", "{{.Id}}", stageImage).Output()
	if err != nil {
		t.Fatalf("inspecting local image: %v", err)
	}

	if want := string(bytes.TrimPrefix(bytes.TrimSpace(local), []byte("sha256:"))); inRegistry.Hex != want {
		t.Errorf("image in the registry = %s, want %s", inRegistry.Hex, want)
	}
}

func TestTheRegistryOfTheStageRefusesAWrongPassword(t *testing.T) {
	registry := stageRegistry(t)
	registry.Credentials.Password = "wrong"

	err := pushImage(context.Background(), fromStage(t, "CONTAINER_ENGINE"), stageImage, t.TempDir(), registry)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("pushImage() error = %v, want 401", err)
	}
}

func TestEachDeclaredNamespaceHoldsThePullSecret(t *testing.T) {
	namespaces := []string{"default", "test-podinfo"}
	if count := fromStage(t, "FORGE_METADATA_TESTENV_LCR_IMAGEPULLSECRETCOUNT"); count != strconv.Itoa(len(namespaces)) {
		t.Errorf("imagePullSecretCount = %s, want %d", count, len(namespaces))
	}

	for i, want := range namespaces {
		namespace := fromStage(t, fmt.Sprintf("FORGE_METADATA_TESTENV_LCR_IMAGEPULLSECRET_%d_NAMESPACE", i))
		secret := fromStage(t, fmt.Sprintf("FORGE_METADATA_TESTENV_LCR_IMAGEPULLSECRET_%d_SECRETNAME", i))

		if namespace != want {
			t.Errorf("pull secret %d is in namespace %q, want %q", i, namespace, want)
		}

		if got := kubectl(t, "", "get", "secret", secret, "-n", namespace, "-o", "jsonpath={.type}"); got != "kubernetes.io/dockerconfigjson" {
			t.Errorf("type of %s/%s = %q, want kubernetes.io/dockerconfigjson", namespace, secret, got)
		}
	}
}

func TestTheRegistryOfTheStageIsReady(t *testing.T) {
	namespace := fromStage(t, namespaceKey)

	if got := kubectl(t, "", "get", "deployment", Name, "-n", namespace, "-o", "jsonpath={.status.readyReplicas}"); got != "1" {
		t.Errorf("ready replicas = %q, want 1", got)
	}

	port := kubectl(t, "", "get", "service", Name, "-n", namespace, "-o", "jsonpath={.spec.ports[0].port}")
	if want := fromStage(t, "FORGE_METADATA_TESTENV_LCR_PORT"); port != want {
		t.Errorf("service port = %q, want %q", port, want)
	}
}

func TestAPodRunsAnImageFromTheRegistry(t *testing.T) {
	const pod = "test-lcr-image-pull"

	image := fromStage(t, hostKey) + "/" + stageImage
	kubectl(t, fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata:
  name: %s
  namespace: default
spec:
  imagePullSecrets:
    - name: %s
  containers:
    - name: sleep
      image: "%s"
      imagePullPolicy: Always
      command:
        - sleep
        - "3600"
`, pod, fromStage(t, "FORGE_METADATA_TESTENV_LCR_IMAGEPULLSECRET_0_SECRETNAME"), image), "apply", "-f", "-")
	t.Cleanup(func() { kubectl(t, "", "delete", "pod", pod, "-n", "default", "--now") })

	kubectl(t, "", "wait", "--for=condition=Ready", "pod/"+pod, "-n", "default", "--timeout=60s")
}
