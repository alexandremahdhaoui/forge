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
	"encoding/json"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

func fakeCluster(t *testing.T) client.Client {
	t.Helper()

	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatalf("registering core types: %v", err)
	}

	if err := appsv1.AddToScheme(scheme); err != nil {
		t.Fatalf("registering apps types: %v", err)
	}

	return fake.NewClientBuilder().WithScheme(scheme).Build()
}

func TestTheRegistryLetsTheClientChooseTheUploadAddress(t *testing.T) {
	if strings.Contains(registryConfig, "host:") {
		t.Fatalf("a fixed host sends an upload through 127.0.0.1 to a name that this machine does not know:\n%s", registryConfig)
	}
}

func TestTheRegistryIsReachableOnlyInsideTheCluster(t *testing.T) {
	cl := fakeCluster(t)

	if _, err := createService(context.Background(), cl, "demo"); err != nil {
		t.Fatalf("createService() error = %v", err)
	}

	service := &corev1.Service{}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "demo", Name: Name}, service); err != nil {
		t.Fatalf("reading service: %v", err)
	}

	if service.Spec.Type != corev1.ServiceTypeClusterIP || service.Spec.Ports[0].Port != containerRegistryPort {
		t.Errorf("service = %s on port %d, want ClusterIP on port %d", service.Spec.Type, service.Spec.Ports[0].Port, containerRegistryPort)
	}
}

func TestImagesSurviveARestartOfTheRegistryPod(t *testing.T) {
	cl := fakeCluster(t)

	if err := createDeployment(context.Background(), cl, "demo"); err != nil {
		t.Fatalf("createDeployment() error = %v", err)
	}

	deployment := &appsv1.Deployment{}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "demo", Name: Name}, deployment); err != nil {
		t.Fatalf("reading deployment: %v", err)
	}

	for _, volume := range deployment.Spec.Template.Spec.Volumes {
		if volume.HostPath != nil && volume.HostPath.Path == "/var/lib/testenv-lcr/demo" {
			return
		}
	}

	t.Fatalf("no volume keeps the images: %+v", deployment.Spec.Template.Spec.Volumes)
}

func TestAPullSecretHoldsThePasswordForTheNameWithItsPort(t *testing.T) {
	cl := fakeCluster(t)
	host := registryHost("testenv-lcr")

	if err := createPullSecrets(context.Background(), cl, "pull", []string{"default", "shaper-system"}, host, testCredentials); err != nil {
		t.Fatalf("createPullSecrets() error = %v", err)
	}

	for _, namespace := range []string{"default", "shaper-system"} {
		secret := &corev1.Secret{}
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: namespace, Name: "pull"}, secret); err != nil {
			t.Fatalf("reading pull secret: %v", err)
		}

		var config struct{ Auths map[string]Credentials }
		if err := json.Unmarshal(secret.Data[corev1.DockerConfigJsonKey], &config); err != nil {
			t.Fatalf("decoding pull secret: %v", err)
		}

		if got := config.Auths["testenv-lcr.testenv-lcr.svc.cluster.local:5000"]; got != testCredentials {
			t.Errorf("credentials in %s = %+v, want %+v", namespace, got, testCredentials)
		}
	}
}

func TestAMissingLocalImageIsNamedBeforeAnythingStarts(t *testing.T) {
	t.Setenv("CONTAINER_ENGINE", fakeCommand(t, "docker", "exit 1\n"))

	_, err := Create(context.Background(), engineframework.CreateInput{
		TestID:   "demo",
		Metadata: map[string]string{"testenv-kind.clusterName": "demo"},
	}, &Spec{Enabled: true, Images: []ImageSource{{Name: "local://shaper-api:latest"}}})
	if err == nil || !strings.Contains(err.Error(), "shaper-api:latest") {
		t.Fatalf("Create() error = %v, want an error that names the image", err)
	}
}

func TestARegistryWithoutAClusterIsRefused(t *testing.T) {
	_, err := Create(context.Background(), engineframework.CreateInput{TestID: "demo"}, &Spec{Enabled: true})
	if err == nil || !strings.Contains(err.Error(), "testenv-kind") {
		t.Fatalf("Create() error = %v, want an error that names testenv-kind", err)
	}
}

func TestADisabledRegistryCreatesNothing(t *testing.T) {
	artifact, err := Create(context.Background(), engineframework.CreateInput{TestID: "demo"}, &Spec{})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if artifact.Metadata["testenv-lcr.enabled"] != "false" {
		t.Errorf("metadata = %v, want testenv-lcr.enabled=false", artifact.Metadata)
	}
}
