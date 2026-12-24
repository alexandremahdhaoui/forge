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
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
)

func TestAnIssuerIsCreatedOnceCertManagerAnswers(t *testing.T) {
	attempts := 0
	cl := fake.NewClientBuilder().WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, cl client.WithWatch, object client.Object, options ...client.CreateOption) error {
			attempts++
			if attempts < 3 {
				return errors.New("failed calling webhook")
			}

			return cl.Create(ctx, object, options...)
		},
	}).Build()

	object := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "issuer", Namespace: "demo"}}
	if err := createOnceAccepted(context.Background(), cl, object); err != nil {
		t.Fatalf("createOnceAccepted() error = %v", err)
	}

	if attempts != 3 {
		t.Errorf("attempts = %d, want 3", attempts)
	}
}
