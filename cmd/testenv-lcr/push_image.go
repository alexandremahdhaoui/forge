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
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
)

type registryEndpoint struct {
	Host           string
	ForwardedTo    string
	CACertificates []byte
	Credentials    Credentials
}

func pushImage(ctx context.Context, containerEngine, image, tmpDir string, to registryEndpoint) error {
	target, err := name.NewTag(to.Host + "/" + image)
	if err != nil {
		return fmt.Errorf("naming image %q in the registry: %w", image, err)
	}

	transport, err := to.transport()
	if err != nil {
		return err
	}
	defer transport.CloseIdleConnections()

	exportDir, err := os.MkdirTemp(tmpDir, "image-")
	if err != nil {
		return fmt.Errorf("creating export directory for image %q: %w", image, err)
	}
	defer func() { _ = os.RemoveAll(exportDir) }()

	archive := filepath.Join(exportDir, "image.tar")
	if answer, err := exec.CommandContext(ctx, containerEngine, "save", "--output", archive, image).CombinedOutput(); err != nil {
		return fmt.Errorf("exporting image %q with %s: %w: %s", image, containerEngine, err, bytes.TrimSpace(answer))
	}

	content, err := tarball.ImageFromPath(archive, nil)
	if err != nil {
		return fmt.Errorf("reading exported image %q: %w", image, err)
	}

	if err := remote.Write(target, content,
		remote.WithContext(ctx),
		remote.WithTransport(transport),
		remote.WithAuth(&authn.Basic{Username: to.Credentials.Username, Password: to.Credentials.Password}),
	); err != nil {
		return fmt.Errorf("pushing image %s through %s: %w", target, to.ForwardedTo, err)
	}

	return nil
}

func (e registryEndpoint) transport() (*http.Transport, error) {
	authorities := x509.NewCertPool()
	if !authorities.AppendCertsFromPEM(e.CACertificates) {
		return nil, errors.New("reading the certificate authority of the registry: no certificate in PEM data")
	}

	return &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: authorities, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, e.ForwardedTo)
		},
	}, nil
}
