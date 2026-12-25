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

package registrytest

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

type Key struct {
	Private    string
	PublicPEM  string
	PublicKeys []ed25519.PublicKey
	key        ed25519.PrivateKey
}

func NewKey(t *testing.T) Key {
	t.Helper()

	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	privateDER, err := x509.MarshalPKCS8PrivateKey(private)
	require.NoError(t, err)

	publicDER, err := x509.MarshalPKIXPublicKey(public)
	require.NoError(t, err)

	return Key{
		Private:    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})),
		PublicPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})),
		PublicKeys: []ed25519.PublicKey{public},
		key:        private,
	}
}

func Tool(t *testing.T, directory, address string, program []byte) registrytypes.Tool {
	t.Helper()

	name := filepath.Base(address)
	platform := runtime.GOOS + "/" + runtime.GOARCH
	asset := name + "_" + runtime.GOOS + "_" + runtime.GOARCH
	sum := sha256.Sum256(program)

	require.NoError(t, os.WriteFile(filepath.Join(directory, asset), program, 0o600))

	return registrytypes.Tool{
		Name:    name,
		Address: address,
		Kind:    "builder",
		Platforms: map[string]registrytypes.Platform{
			platform: {Digest: "sha256:" + hex.EncodeToString(sum[:]), Size: int64(len(program)), Asset: asset},
		},
	}
}

func Write(t *testing.T, directory string, key Key, repository, version string, tools ...registrytypes.Tool) {
	t.Helper()

	text, err := json.Marshal(registrytypes.Index{
		Revision: "0123456789ab",
		Release:  registrytypes.Release{Repo: repository, Tag: version},
		Tools:    tools,
	})
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(filepath.Join(directory, "index.json"), text, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(directory, "index.json.sig"), ed25519.Sign(key.key, text), 0o600))
}
