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
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const (
	containerRegistryImage = "docker.io/registry:2"
	containerRegistryPort  = 5000
	registryReadyTimeout   = 5 * time.Minute

	managedByLabel      = "app.kubernetes.io/managed-by"
	configMapName       = Name + "-config"
	configMountDir      = "/etc/docker/registry"
	configFile          = "config.yml"
	storageDir          = "/var/lib/registry"
	storageDirOnTheNode = "/var/lib/" + Name
)

var registryLabels = map[string]string{"app": Name}

var registryConfig = fmt.Sprintf(`version: 0.1
auth:
  htpasswd:
    realm: basic-realm
    path: %s/%s
http:
  addr: 0.0.0.0:%d
  tls:
    certificate: %s/%s
    key: %s/%s
storage:
  filesystem:
    rootdirectory: %s
`,
	credentialMountDir, htpasswdFile, containerRegistryPort,
	tlsMountDir, corev1.TLSCertKey, tlsMountDir, corev1.TLSPrivateKeyKey, storageDir)

func registryName(namespace string) string {
	return fmt.Sprintf("%s.%s.svc.cluster.local", Name, namespace)
}

func registryHost(namespace string) string {
	return fmt.Sprintf("%s:%d", registryName(namespace), containerRegistryPort)
}

func ensureNamespace(ctx context.Context, cl client.Client, name string) error {
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name:   name,
		Labels: map[string]string{managedByLabel: Name},
	}}

	if err := cl.Create(ctx, namespace); err != nil && !apierrors.IsAlreadyExists(err) {
		return fmt.Errorf("creating namespace %q: %w", name, err)
	}

	return nil
}

func createService(ctx context.Context, cl client.Client, namespace string) (string, error) {
	service := &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Name: Name, Namespace: namespace, Labels: registryLabels},
		Spec: corev1.ServiceSpec{
			Type:     corev1.ServiceTypeClusterIP,
			Selector: registryLabels,
			Ports: []corev1.ServicePort{{
				Name:       "https",
				Port:       containerRegistryPort,
				TargetPort: intstr.FromInt32(containerRegistryPort),
			}},
		},
	}

	if err := cl.Create(ctx, service); err != nil {
		return "", fmt.Errorf("creating the service of the registry: %w", err)
	}

	return service.Spec.ClusterIP, nil
}

func createDeployment(ctx context.Context, cl client.Client, namespace string) error {
	config := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: configMapName, Namespace: namespace, Labels: registryLabels},
		Data:       map[string]string{configFile: registryConfig},
	}
	if err := cl.Create(ctx, config); err != nil {
		return fmt.Errorf("creating the configuration of the registry: %w", err)
	}

	deployment := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: Name, Namespace: namespace},
		Spec: appsv1.DeploymentSpec{
			Replicas: ptr.To[int32](1),
			Selector: &metav1.LabelSelector{MatchLabels: registryLabels},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: registryLabels},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{{
						Name:  Name,
						Image: containerRegistryImage,
						Ports: []corev1.ContainerPort{{Name: "https", ContainerPort: containerRegistryPort}},
						VolumeMounts: []corev1.VolumeMount{
							{Name: "credentials", MountPath: credentialMountDir, ReadOnly: true},
							{Name: "config", MountPath: configMountDir, ReadOnly: true},
							{Name: "tls", MountPath: tlsMountDir, ReadOnly: true},
							{Name: "storage", MountPath: storageDir},
						},
						ReadinessProbe: &corev1.Probe{
							ProbeHandler: corev1.ProbeHandler{HTTPGet: &corev1.HTTPGetAction{
								Scheme: corev1.URISchemeHTTPS,
								Path:   "/",
								Port:   intstr.FromInt32(containerRegistryPort),
							}},
							PeriodSeconds: 1,
						},
					}},
					Volumes: []corev1.Volume{
						{Name: "credentials", VolumeSource: corev1.VolumeSource{
							Secret: &corev1.SecretVolumeSource{SecretName: credentialSecretName},
						}},
						{Name: "config", VolumeSource: corev1.VolumeSource{
							ConfigMap: &corev1.ConfigMapVolumeSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: configMapName},
							},
						}},
						{Name: "tls", VolumeSource: corev1.VolumeSource{
							Secret: &corev1.SecretVolumeSource{SecretName: tlsResourceName},
						}},
						{Name: "storage", VolumeSource: corev1.VolumeSource{
							HostPath: &corev1.HostPathVolumeSource{
								Path: storageDirOnTheNode + "/" + namespace,
								Type: ptr.To(corev1.HostPathDirectoryOrCreate),
							},
						}},
					},
				},
			},
		},
	}
	if err := cl.Create(ctx, deployment); err != nil {
		return fmt.Errorf("creating the deployment of the registry: %w", err)
	}

	return nil
}

func awaitDeployment(ctx context.Context, cl client.Client, namespace string) error {
	key := client.ObjectKey{Namespace: namespace, Name: Name}
	deployment := &appsv1.Deployment{}

	if err := wait.PollUntilContextTimeout(ctx, 200*time.Millisecond, registryReadyTimeout, true,
		func(ctx context.Context) (bool, error) {
			err := cl.Get(ctx, key, deployment)
			return deployment.Status.ReadyReplicas > 0, err
		}); err != nil {
		return fmt.Errorf("waiting for deployment %s to become ready: %w", key, err)
	}

	return nil
}
