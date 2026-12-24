//go:build cluster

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
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

const (
	podinfoRepository = "https://stefanprodan.github.io/podinfo"
	podinfoArtifact   = "oci://ghcr.io/stefanprodan/charts/podinfo"
)

func kubeconfigOfStage(t *testing.T) string {
	t.Helper()

	kubeconfig := os.Getenv("FORGE_ARTIFACT_TESTENV_KIND_KUBECONFIG")
	if kubeconfig == "" {
		t.Fatal("FORGE_ARTIFACT_TESTENV_KIND_KUBECONFIG is empty: this test needs the environment of `forge test run cluster`")
	}

	return kubeconfig
}

func answerOf(t *testing.T, stdin, program string, args ...string) string {
	t.Helper()

	cmd := exec.Command(program, append(args, "--kubeconfig", kubeconfigOfStage(t))...)
	cmd.Stdin = strings.NewReader(stdin)

	answer, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", program, strings.Join(args, " "), err, answer)
	}

	return strings.TrimSpace(string(answer))
}

func installInStage(t *testing.T, charts ...ChartSpec) engineframework.DeleteInput {
	t.Helper()

	kubeconfig := kubeconfigOfStage(t)

	artifact, err := Create(t.Context(), engineframework.CreateInput{
		TestID: t.Name(),
		Stage:  "cluster",
		TmpDir: t.TempDir(),
		Env:    map[string]string{"KUBECONFIG": kubeconfig},
	}, &Spec{Charts: charts})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	artifact.Metadata["testenv-kind.kubeconfigPath"] = kubeconfig

	return engineframework.DeleteInput{TestID: t.Name(), Metadata: artifact.Metadata}
}

func deleteFromStage(t *testing.T, installed engineframework.DeleteInput) {
	t.Helper()

	if err := Delete(t.Context(), installed, nil); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
}

func releasesIn(t *testing.T, namespace string) map[string]string {
	t.Helper()

	var listed []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}

	answer := answerOf(t, "", "helm", "list", "--namespace", namespace, "--output", "json")
	if err := json.Unmarshal([]byte(answer), &listed); err != nil {
		t.Fatalf("decoding releases of %s: %v\n%s", namespace, err, answer)
	}

	releases := map[string]string{}
	for _, release := range listed {
		releases[release.Name] = release.Status
	}

	return releases
}

func requireDeployed(t *testing.T, namespace string, names ...string) {
	t.Helper()

	releases := releasesIn(t, namespace)
	for _, name := range names {
		if releases[name] != "deployed" {
			t.Errorf("release %s/%s = %q, want deployed", namespace, name, releases[name])
		}
	}
}

func requireField(t *testing.T, namespace, resource, path, want string) {
	t.Helper()

	got := answerOf(t, "", "kubectl", "get", resource, "--namespace", namespace, "--output", "jsonpath="+path)
	if got != want {
		t.Errorf("%s of %s/%s = %q, want %q", path, namespace, resource, got, want)
	}
}

func podinfo(release, namespace string) ChartSpec {
	return ChartSpec{
		Name:            release,
		Namespace:       namespace,
		CreateNamespace: true,
		SourceType:      "helm-repo",
		Url:             podinfoRepository,
		ChartName:       "podinfo",
	}
}

func TestE2E_HelmRepo(t *testing.T) {
	t.Parallel()

	const namespace = "helm-repo-test"

	installInStage(t, podinfo("from-helm-repo", namespace))

	requireDeployed(t, namespace, "from-helm-repo")
	requireField(t, namespace, "deployment/from-helm-repo-podinfo", "{.status.readyReplicas}", "1")
}

func TestE2E_OCI(t *testing.T) {
	t.Parallel()

	const namespace = "oci-test"

	installInStage(t, ChartSpec{
		Name:            "from-oci",
		Namespace:       namespace,
		CreateNamespace: true,
		SourceType:      "oci",
		Url:             podinfoArtifact,
	})

	requireDeployed(t, namespace, "from-oci")
	requireField(t, namespace, "deployment/from-oci-podinfo", "{.status.readyReplicas}", "1")
}

func TestE2E_Git(t *testing.T) {
	const (
		namespace = "git-test"
		address   = "https://charts.example.com/charts.git"
	)

	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")

	repository := t.TempDir()
	chart := filepath.Join(repository, "charts", "greeting")

	if err := os.MkdirAll(filepath.Join(chart, "templates"), 0o755); err != nil {
		t.Fatalf("creating chart: %v", err)
	}

	git := func(args ...string) string {
		answer, err := exec.Command("git", append([]string{"-C", repository}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, answer)
		}

		return strings.TrimSpace(string(answer))
	}

	commit := func(message string) {
		for file, content := range map[string]string{
			"Chart.yaml":               "apiVersion: v2\nname: greeting\nversion: 1.0.0\n",
			"templates/configmap.yaml": "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: '{{ .Release.Name }}'\ndata:\n  message: " + message + "\n",
		} {
			if err := os.WriteFile(filepath.Join(chart, file), []byte(content), 0o644); err != nil {
				t.Fatalf("writing %s: %v", file, err)
			}
		}

		git("add", ".")
		git("-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", message)
	}

	git("init", "--quiet", "--initial-branch", "main")
	commit("first")
	git("tag", "v1.0.0")
	commit("second")

	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "url.file://"+repository+".insteadOf")
	t.Setenv("GIT_CONFIG_VALUE_0", address)

	source := ChartSpec{
		Namespace:       namespace,
		CreateNamespace: true,
		SourceType:      "git",
		Url:             address,
		ChartPath:       "charts/greeting",
	}

	fromBranch, fromTag, fromCommit, fromSemVer := source, source, source, source
	fromBranch.Name, fromBranch.GitBranch = "from-branch", "main"
	fromTag.Name, fromTag.GitTag = "from-tag", "v1.0.0"
	fromCommit.Name, fromCommit.GitCommit = "from-commit", git("rev-parse", "v1.0.0")
	fromSemVer.Name, fromSemVer.GitSemVer = "from-semver", "^1.0.0"

	installInStage(t, fromBranch, fromTag, fromCommit, fromSemVer)

	requireDeployed(t, namespace, "from-branch", "from-tag", "from-commit", "from-semver")

	for release, want := range map[string]string{
		"from-branch": "second",
		"from-tag":    "first",
		"from-commit": "first",
		"from-semver": "first",
	} {
		requireField(t, namespace, "configmap/"+release, "{.data.message}", want)
	}
}

func TestE2E_ValueReferences(t *testing.T) {
	t.Parallel()

	const namespace = "valuerefs-test"

	answerOf(t, `apiVersion: v1
kind: Namespace
metadata:
  name: `+namespace+`
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: helm-values
  namespace: `+namespace+`
data:
  values.yaml: |
    replicaCount: 2
    ui:
      message: from the config map
      color: green
---
apiVersion: v1
kind: Secret
metadata:
  name: helm-secrets
  namespace: `+namespace+`
stringData:
  message: from the secret
`, "kubectl", "apply", "--filename", "-")

	chart := podinfo("with-references", namespace)
	chart.ValueReferences = []ValueReference{
		{Kind: "ConfigMap", Name: "helm-values", ValuesKey: "values.yaml"},
		{Kind: "Secret", Name: "helm-secrets", ValuesKey: "message", TargetPath: "ui.message"},
		{Kind: "ConfigMap", Name: "not-there", Optional: true},
	}

	installInStage(t, chart)

	requireDeployed(t, namespace, "with-references")

	const variable = `{.spec.template.spec.containers[0].env[?(@.name=="`

	requireField(t, namespace, "deployment/with-references-podinfo", "{.spec.replicas}", "2")
	requireField(t, namespace, "deployment/with-references-podinfo", variable+`PODINFO_UI_COLOR")].value}`, "green")
	requireField(t, namespace, "deployment/with-references-podinfo", variable+`PODINFO_UI_MESSAGE")].value}`, "from the secret")
}

func TestE2E_NestedValues(t *testing.T) {
	t.Parallel()

	const namespace = "nested-values-test"

	chart := podinfo("with-values", namespace)
	chart.Values = map[string]any{
		"replicaCount": 3,
		"service":      map[string]any{"type": "NodePort"},
		"resources": map[string]any{
			"limits":   map[string]any{"memory": "256Mi"},
			"requests": map[string]any{"cpu": "10m", "memory": "32Mi"},
		},
	}

	installInStage(t, chart)

	requireDeployed(t, namespace, "with-values")
	requireField(t, namespace, "deployment/with-values-podinfo", "{.spec.replicas}", "3")
	requireField(t, namespace, "deployment/with-values-podinfo", "{.spec.template.spec.containers[0].resources.limits.memory}", "256Mi")
	requireField(t, namespace, "deployment/with-values-podinfo", "{.spec.template.spec.containers[0].resources.requests.cpu}", "10m")
	requireField(t, namespace, "service/with-values-podinfo", "{.spec.type}", "NodePort")
}

func TestE2E_MultipleCharts(t *testing.T) {
	t.Parallel()

	const namespace = "multi-chart-test"

	installed := installInStage(t, podinfo("first", namespace), podinfo("second", namespace))

	if got := installed.Metadata["testenv-helm-install.chartCount"]; got != "2" {
		t.Errorf("chartCount = %q, want 2", got)
	}

	requireDeployed(t, namespace, "first", "second")
}

func TestE2E_CompleteLifecycle(t *testing.T) {
	t.Parallel()

	const namespace = "lifecycle-test"

	installed := installInStage(t, podinfo("short-lived", namespace))
	requireDeployed(t, namespace, "short-lived")

	deleteFromStage(t, installed)

	if releases := releasesIn(t, namespace); len(releases) != 0 {
		t.Errorf("releases after Delete() = %v, want none", releases)
	}
}
