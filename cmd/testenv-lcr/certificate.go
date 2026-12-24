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
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	certmanagerv1 "github.com/cert-manager/cert-manager/pkg/apis/certmanager/v1"
	certmanagermetav1 "github.com/cert-manager/cert-manager/pkg/apis/meta/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	tlsResourceName          = Name + "-tls"
	tlsMountDir              = "/etc/tls"
	certManagerAnswerTimeout = time.Minute
	certificateTimeout       = time.Minute
)

func installCertManager(ctx context.Context, kubeconfigPath, tmpDir string) error {
	cmd := exec.CommandContext(ctx, "helm", "upgrade", "--install", "cert-manager", "cert-manager",
		"--repo", "https://charts.jetstack.io",
		"--version", "v1.15.1",
		"--kubeconfig", kubeconfigPath,
		"--namespace", "cert-manager",
		"--create-namespace",
		"--set", "crds.enabled=true",
		"--set", "startupapicheck.enabled=false",
		"--wait",
		"--timeout", "8m")
	cmd.Dir = tmpDir
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installing cert-manager: %w", err)
	}

	return nil
}

func createOnceAccepted(ctx context.Context, cl client.Client, object client.Object) error {
	var refusal error

	err := wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, certManagerAnswerTimeout, true,
		func(ctx context.Context) (bool, error) {
			refusal = cl.Create(ctx, object)
			return refusal == nil, nil
		})
	if err != nil {
		return errors.Join(err, refusal)
	}

	return nil
}

func createCertificate(ctx context.Context, cl client.Client, namespace, clusterIP string) ([]byte, error) {
	meta := metav1.ObjectMeta{Name: tlsResourceName, Namespace: namespace}

	issuer := &certmanagerv1.Issuer{ObjectMeta: meta}
	issuer.Spec.SelfSigned = &certmanagerv1.SelfSignedIssuer{}
	if err := createOnceAccepted(ctx, cl, issuer); err != nil {
		return nil, fmt.Errorf("creating the certificate issuer of the registry: %w", err)
	}

	certificate := &certmanagerv1.Certificate{ObjectMeta: meta}
	certificate.Spec.DNSNames = []string{registryName(namespace)}
	certificate.Spec.IPAddresses = []string{clusterIP, "127.0.0.1"}
	certificate.Spec.SecretName = tlsResourceName
	certificate.Spec.IssuerRef.Name = tlsResourceName
	if err := cl.Create(ctx, certificate); err != nil {
		return nil, fmt.Errorf("creating the certificate of the registry: %w", err)
	}

	secret := &corev1.Secret{}
	if err := wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, certificateTimeout, true,
		func(ctx context.Context) (bool, error) {
			err := cl.Get(ctx, client.ObjectKeyFromObject(certificate), secret)
			return len(secret.Data[certmanagermetav1.TLSCAKey]) > 0, client.IgnoreNotFound(err)
		}); err != nil {
		return nil, fmt.Errorf("waiting for the certificate of the registry: %w", err)
	}

	return secret.Data[certmanagermetav1.TLSCAKey], nil
}
