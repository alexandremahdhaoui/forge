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
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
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

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

type Key struct {
	Private        string
	PrivateMLDSA65 string
	PublicPEM      string
	PublicKeys     engineregistry.Keys

	ed25519 ed25519.PrivateKey
	mldsa65 *mldsa.PrivateKey
}

func NewKey(t *testing.T) Key {
	t.Helper()

	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	return Key{
		Private:    privatePEM(t, private),
		PublicPEM:  publicPEM(t, public),
		PublicKeys: engineregistry.Keys{Ed25519: []ed25519.PublicKey{public}},
		ed25519:    private,
	}
}

func NewKeyPair(t *testing.T) Key {
	t.Helper()

	private, err := mldsa.GenerateKey(mldsa.MLDSA65())
	require.NoError(t, err)

	key := NewKey(t)
	key.PrivateMLDSA65 = privatePEM(t, private)
	key.PublicPEM += publicPEM(t, private.PublicKey())
	key.PublicKeys.MLDSA65 = []*mldsa.PublicKey{private.PublicKey()}
	key.mldsa65 = private

	return key
}

func privatePEM(t *testing.T, key crypto.PrivateKey) string {
	t.Helper()

	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
}

func publicPEM(t *testing.T, key crypto.PublicKey) string {
	t.Helper()

	encoded, err := x509.MarshalPKIXPublicKey(key)
	require.NoError(t, err)

	return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}))
}

func (k Key) Sign(t *testing.T, text []byte) map[string][]byte {
	t.Helper()

	signatures := map[string][]byte{engineregistry.SignatureFile: ed25519.Sign(k.ed25519, text)}

	if k.mldsa65 != nil {
		signature, err := k.mldsa65.Sign(nil, text, crypto.Hash(0))
		require.NoError(t, err)

		signatures[engineregistry.SignatureFileMLDSA65] = signature
	}

	return signatures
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

	files := key.Sign(t, text)
	files[engineregistry.IndexFile] = text

	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(directory, name), content, 0o600))
	}
}
