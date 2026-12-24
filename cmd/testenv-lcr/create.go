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
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/caarlos0/env/v11"
	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

const (
	defaultNamespace      = "testenv-lcr"
	defaultPullSecretName = "local-container-registry-credentials"

	caCertificateFile = "ca.crt"
	credentialsFile   = "registry-credentials.yaml"
)

type Envs struct {
	ContainerEngine string `env:"CONTAINER_ENGINE,required"`
}

type registryRun struct {
	ContainerEngine string
	ClusterName     string
	KubeconfigPath  string
	Namespace       string
	TmpDir          string
}

func Create(ctx context.Context, input engineframework.CreateInput, spec *Spec) (*engineframework.TestEnvArtifact, error) {
	log.Printf("Creating local container registry: testID=%s, stage=%s", input.TestID, input.Stage)

	if spec == nil || !spec.Enabled {
		return &engineframework.TestEnvArtifact{
			TestID:           input.TestID,
			Files:            map[string]string{},
			Metadata:         map[string]string{"testenv-lcr.enabled": "false"},
			ManagedResources: []string{},
		}, nil
	}

	if err := ValidateImages(spec.Images); err != nil {
		return nil, fmt.Errorf("invalid images configuration: %w", err)
	}

	clusterName := input.Metadata["testenv-kind.clusterName"]
	if clusterName == "" {
		return nil, errors.New("no testenv-kind.clusterName in metadata: declare testenv-kind before testenv-lcr")
	}

	envs := Envs{}
	if err := env.Parse(&envs); err != nil {
		return nil, fmt.Errorf("parsing environment variables: %w", err)
	}

	if err := checkImages(ctx, envs.ContainerEngine, spec.Images); err != nil {
		return nil, err
	}

	artifact, err := createRegistry(ctx, spec, registryRun{
		ContainerEngine: envs.ContainerEngine,
		ClusterName:     clusterName,
		KubeconfigPath:  cmp.Or(input.Env["KUBECONFIG"], input.Metadata["testenv-kind.kubeconfigPath"]),
		Namespace:       cmp.Or(spec.Namespace, defaultNamespace),
		TmpDir:          input.TmpDir,
	})
	if err != nil {
		return nil, fmt.Errorf("creating the registry in cluster %q: %w", clusterName, err)
	}

	artifact.TestID = input.TestID

	return artifact, nil
}

func Delete(_ context.Context, input engineframework.DeleteInput, _ *Spec) error {
	log.Printf("The registry of %s ends with its cluster, nothing to delete on this machine", input.TestID)

	return nil
}

func createRegistry(ctx context.Context, spec *Spec, run registryRun) (*engineframework.TestEnvArtifact, error) {
	cl, err := createKubeClient(run.KubeconfigPath)
	if err != nil {
		return nil, err
	}

	caCrtPath := filepath.Join(run.TmpDir, caCertificateFile)
	credentialPath := filepath.Join(run.TmpDir, credentialsFile)
	host := registryHost(run.Namespace)

	if err := ensureNamespace(ctx, cl, run.Namespace); err != nil {
		return nil, err
	}

	clusterIP, err := createService(ctx, cl, run.Namespace)
	if err != nil {
		return nil, err
	}

	credentials, err := createCredentials(ctx, cl, run.ContainerEngine, run.Namespace, credentialPath)
	if err != nil {
		return nil, err
	}

	if err := installCertManager(ctx, run.KubeconfigPath, run.TmpDir); err != nil {
		return nil, err
	}

	caCertificates, err := createCertificate(ctx, cl, run.Namespace, clusterIP)
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(caCrtPath, caCertificates, 0o600); err != nil {
		return nil, fmt.Errorf("writing the certificate authority of the registry: %w", err)
	}

	if err := createDeployment(ctx, cl, run.Namespace); err != nil {
		return nil, err
	}

	clusterAddress := fmt.Sprintf("%s:%d", clusterIP, containerRegistryPort)
	if err := trustRegistryOnNodes(ctx, run.ContainerEngine, run.ClusterName, host, clusterAddress, caCertificates); err != nil {
		return nil, err
	}

	pullSecretName := cmp.Or(spec.ImagePullSecretName, defaultPullSecretName)
	pullSecretNamespaces := slices.Sorted(slices.Values(spec.ImagePullSecretNamespaces))
	if err := createPullSecrets(ctx, cl, pullSecretName, pullSecretNamespaces, host, credentials); err != nil {
		return nil, err
	}

	if err := awaitDeployment(ctx, cl, run.Namespace); err != nil {
		return nil, err
	}

	if err := pushImages(ctx, spec.Images, run, registryEndpoint{
		Host:           host,
		CACertificates: caCertificates,
		Credentials:    credentials,
	}); err != nil {
		return nil, err
	}

	port := strconv.Itoa(containerRegistryPort)
	metadata := map[string]string{
		"testenv-lcr.registryFQDN":   host,
		"testenv-lcr.namespace":      run.Namespace,
		"testenv-lcr.caCrtPath":      caCrtPath,
		"testenv-lcr.credentialPath": credentialPath,
		"testenv-lcr.enabled":        "true",
		"testenv-lcr.port":           port,
	}

	for i, namespace := range pullSecretNamespaces {
		metadata[fmt.Sprintf("testenv-lcr.imagePullSecret.%d.namespace", i)] = namespace
		metadata[fmt.Sprintf("testenv-lcr.imagePullSecret.%d.secretName", i)] = pullSecretName
	}

	if len(pullSecretNamespaces) > 0 {
		metadata["testenv-lcr.imagePullSecretCount"] = strconv.Itoa(len(pullSecretNamespaces))
	}

	return &engineframework.TestEnvArtifact{
		Files: map[string]string{
			"testenv-lcr.ca.crt":           caCertificateFile,
			"testenv-lcr.credentials.yaml": credentialsFile,
		},
		Metadata:         metadata,
		ManagedResources: []string{caCrtPath, credentialPath},
		Env: map[string]string{
			"TESTENV_LCR_FQDN":      host,
			"TESTENV_LCR_HOST":      registryName(run.Namespace),
			"TESTENV_LCR_PORT":      port,
			"TESTENV_LCR_NAMESPACE": run.Namespace,
			"TESTENV_LCR_CA_CERT":   caCrtPath,
		},
	}, nil
}

func createKubeClient(kubeconfigPath string) (client.Client, error) {
	kubeconfig, err := os.ReadFile(kubeconfigPath)
	if err != nil {
		return nil, fmt.Errorf("reading kubeconfig: %w", err)
	}

	restConfig, err := clientcmd.RESTConfigFromKubeConfig(kubeconfig)
	if err != nil {
		return nil, fmt.Errorf("parsing kubeconfig %s: %w", kubeconfigPath, err)
	}

	scheme := runtime.NewScheme()
	if err := errors.Join(
		appsv1.AddToScheme(scheme),
		corev1.AddToScheme(scheme),
		certmanagerv1.AddToScheme(scheme),
	); err != nil {
		return nil, fmt.Errorf("registering kubernetes types: %w", err)
	}

	cl, err := client.New(restConfig, client.Options{Scheme: scheme})
	if err != nil {
		return nil, fmt.Errorf("creating kubernetes client: %w", err)
	}

	return cl, nil
}
