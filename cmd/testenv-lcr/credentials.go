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
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/yaml"
)

const (
	htpasswdImage = "docker.io/httpd:2"
	htpasswdFile  = "credential.htpasswd"

	credentialSecretName = Name + "-credentials"
	credentialMountDir   = "/etc/credentials"
)

type Credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func createCredentials(ctx context.Context, cl client.Client, containerEngine, namespace, path string) (Credentials, error) {
	credentials := Credentials{Username: rand.Text(), Password: rand.Text()}

	content, err := yaml.Marshal(credentials)
	if err != nil {
		return Credentials{}, fmt.Errorf("encoding the credentials of the registry: %w", err)
	}

	if err := os.WriteFile(path, content, 0o600); err != nil {
		return Credentials{}, fmt.Errorf("writing the credentials of the registry: %w", err)
	}

	htpasswd := exec.CommandContext(ctx, containerEngine, "run", "--rm", "--interactive", "--entrypoint", "htpasswd",
		htpasswdImage, "-Bin", credentials.Username)
	htpasswd.Stdin = strings.NewReader(credentials.Password)
	htpasswd.Stderr = os.Stderr

	hash, err := htpasswd.Output()
	if err != nil {
		return Credentials{}, fmt.Errorf("hashing the credentials of the registry with %s: %w", htpasswdImage, err)
	}

	if err := cl.Create(ctx, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: credentialSecretName, Namespace: namespace},
		Data:       map[string][]byte{htpasswdFile: hash},
	}); err != nil {
		return Credentials{}, fmt.Errorf("creating the credentials secret of the registry: %w", err)
	}

	return credentials, nil
}
