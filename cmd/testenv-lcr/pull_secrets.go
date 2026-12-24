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
	"fmt"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func createPullSecrets(ctx context.Context, cl client.Client, name string, namespaces []string, host string, credentials Credentials) error {
	config, err := json.Marshal(map[string]any{"auths": map[string]Credentials{host: credentials}})
	if err != nil {
		return fmt.Errorf("encoding the pull secret: %w", err)
	}

	for _, namespace := range namespaces {
		if err := ensureNamespace(ctx, cl, namespace); err != nil {
			return err
		}

		if err := cl.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{
				Name:      name,
				Namespace: namespace,
				Labels:    map[string]string{managedByLabel: Name},
			},
			Type: corev1.SecretTypeDockerConfigJson,
			Data: map[string][]byte{corev1.DockerConfigJsonKey: config},
		}); err != nil {
			return fmt.Errorf("creating pull secret %s/%s: %w", namespace, name, err)
		}
	}

	return nil
}
