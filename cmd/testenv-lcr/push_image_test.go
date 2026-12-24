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
	"encoding/pem"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
)

var testCredentials = Credentials{Username: "user", Password: "secret"}

func startRegistry(t *testing.T) registryEndpoint {
	t.Helper()

	images := registry.New(registry.Logger(log.New(io.Discard, "", 0)))
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		username, password, _ := r.BasicAuth()
		if username != testCredentials.Username || password != testCredentials.Password {
			w.Header().Set("WWW-Authenticate", `Basic realm="basic-realm"`)
			w.WriteHeader(http.StatusUnauthorized)

			return
		}

		images.ServeHTTP(w, r)
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)

	return registryEndpoint{
		Host:           "example.com:5000",
		ForwardedTo:    server.Listener.Addr().String(),
		CACertificates: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}),
		Credentials:    testCredentials,
	}
}

func engineThatHolds(t *testing.T, image string) (string, v1.Image) {
	t.Helper()

	content, err := random.Image(512, 2)
	if err != nil {
		t.Fatalf("creating image: %v", err)
	}

	tag, err := name.NewTag(image)
	if err != nil {
		t.Fatalf("naming image: %v", err)
	}

	archive := filepath.Join(t.TempDir(), "held.tar")
	if err := tarball.WriteToFile(archive, tag, content); err != nil {
		t.Fatalf("writing image: %v", err)
	}

	return fakeCommand(t, "docker", `[ "$1 $2 $4" = "save --output `+image+`" ] && cp `+archive+` "$3"`+"\n"), content
}

func TestAPushedImageIsReadableUnderTheNameThatTheClusterUses(t *testing.T) {
	endpoint := startRegistry(t)
	engine, content := engineThatHolds(t, "shaper-api:latest")
	tmpDir := t.TempDir()

	if err := pushImage(context.Background(), engine, "shaper-api:latest", tmpDir, endpoint); err != nil {
		t.Fatalf("pushImage() error = %v", err)
	}

	transport, err := endpoint.transport()
	if err != nil {
		t.Fatalf("transport() error = %v", err)
	}

	tag, err := name.NewTag("example.com:5000/shaper-api:latest")
	if err != nil {
		t.Fatalf("naming image: %v", err)
	}

	pulled, err := remote.Image(tag, remote.WithTransport(transport), remote.WithAuth(&authn.Basic{
		Username: testCredentials.Username, Password: testCredentials.Password,
	}))
	if err != nil {
		t.Fatalf("pulling image: %v", err)
	}

	want, err := content.ConfigName()
	if err != nil {
		t.Fatalf("reading wanted config: %v", err)
	}

	got, err := pulled.ConfigName()
	if err != nil {
		t.Fatalf("reading pulled config: %v", err)
	}

	if got != want {
		t.Errorf("pulled image = %s, want %s", got, want)
	}

	left, err := os.ReadDir(tmpDir)
	if err != nil {
		t.Fatalf("reading export directory: %v", err)
	}

	if len(left) != 0 {
		t.Errorf("the push left %d entries behind", len(left))
	}
}

func TestAPushWithAWrongPasswordIsRefused(t *testing.T) {
	endpoint := startRegistry(t)
	endpoint.Credentials.Password = "wrong"
	engine, _ := engineThatHolds(t, "shaper-api:latest")

	err := pushImage(context.Background(), engine, "shaper-api:latest", t.TempDir(), endpoint)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("pushImage() error = %v, want 401", err)
	}
}

func TestAPushToARegistryWithAnotherNameInItsCertificateIsRefused(t *testing.T) {
	endpoint := startRegistry(t)
	endpoint.Host = "other.example.org:5000"
	engine, _ := engineThatHolds(t, "shaper-api:latest")

	err := pushImage(context.Background(), engine, "shaper-api:latest", t.TempDir(), endpoint)
	if err == nil || !strings.Contains(err.Error(), "x509") {
		t.Fatalf("pushImage() error = %v, want a certificate error", err)
	}
}

func TestAnImageThatTheEngineDoesNotHoldIsNamedInTheError(t *testing.T) {
	endpoint := startRegistry(t)
	engine := fakeCommand(t, "docker", "echo 'no such image' >&2\nexit 1\n")

	err := pushImage(context.Background(), engine, "shaper-api:latest", t.TempDir(), endpoint)
	if err == nil || !strings.Contains(err.Error(), "shaper-api:latest") || !strings.Contains(err.Error(), "no such image") {
		t.Fatalf("pushImage() error = %v, want the image and the answer of the engine", err)
	}
}
