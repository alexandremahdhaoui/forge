//go:build unit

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

package engineregistry_test

import (
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytest"
)

const firstVersionWithTwoSignatures = "v0.61.0"

func TestAReleaseWithBothSignaturesOpensAndNeedsTheNetworkOnlyOnce(t *testing.T) {
	release := publishWith(t, registrytest.NewKeyPair(t), firstVersionWithTwoSignatures)

	_, err := release.reader.Read(t.Context(), release.version)
	require.NoError(t, err)

	release.reader.Mirror = "http://127.0.0.1:1"
	_, err = release.reader.Read(t.Context(), release.version)
	require.NoError(t, err)
}

func TestAForgeWithBothKeysRefusesAReleaseWhenOneOfTheTwoSignaturesProvesNothing(t *testing.T) {
	for _, file := range []string{"index.json.sig", "index.json.mldsa65.sig"} {
		release := publishWith(t, registrytest.NewKeyPair(t), firstVersionWithTwoSignatures)
		release.change(t, file, changeOneByte)

		_, err := release.reader.Read(t.Context(), release.version)
		require.ErrorIs(t, err, engineregistry.ErrUnproven)
		require.ErrorContains(t, err, "its signature "+file+" is wrong")

		require.NoError(t, os.Remove(filepath.Join(release.directory, file)))

		_, err = release.reader.Read(t.Context(), release.version)
		require.ErrorIs(t, err, engineregistry.ErrUnproven)
		require.ErrorContains(t, err, "its signature "+file+" is missing")
	}
}

func TestAKeptRegistryWithoutItsSecondSignatureIsReadAgainFromTheRelease(t *testing.T) {
	release := publishWith(t, registrytest.NewKeyPair(t), firstVersionWithTwoSignatures)
	both := release.reader.Keys
	release.reader.Keys.MLDSA65 = nil

	_, err := release.reader.Read(t.Context(), release.version)
	require.NoError(t, err)

	release.reader.Keys = both
	release.reader.Mirror = "http://127.0.0.1:1"
	_, err = release.reader.Read(t.Context(), release.version)
	require.Error(t, err)
}

func TestAForgeWithBothKeysReadsTheLastReleaseWithOneSignature(t *testing.T) {
	pair := registrytest.NewKeyPair(t)
	release := publishWith(t, pair, engineregistry.LastReleaseWithOneSignature)
	require.NoError(t, os.Remove(filepath.Join(release.directory, "index.json.mldsa65.sig")))

	_, err := release.reader.Read(t.Context(), release.version)
	require.NoError(t, err)
}

func TestAForgeThatKnowsOnlyEd25519ReadsAReleaseWithBothSignatures(t *testing.T) {
	release := publishWith(t, registrytest.NewKeyPair(t), firstVersionWithTwoSignatures)
	release.reader.Keys.MLDSA65 = nil

	_, err := release.reader.Read(t.Context(), release.version)
	require.NoError(t, err)
}

func TestTheKeyFileHoldsKeysOfBothKindsAndEachKindKeepsItsOrder(t *testing.T) {
	newest, old := registrytest.NewKeyPair(t), registrytest.NewKeyPair(t)

	keys, err := engineregistry.ParsePublicKeys([]byte(newest.PublicPEM + old.PublicPEM))
	require.NoError(t, err)
	require.Len(t, keys.Ed25519, 2)
	require.Len(t, keys.MLDSA65, 2)
	require.Equal(t, newest.PublicKeys, keys.Newest())
}

func TestAKeyFileWithoutAnEd25519KeyAndAKeyOfAnotherKindAreRefused(t *testing.T) {
	_, second, found := pemBlocks(registrytest.NewKeyPair(t).PublicPEM)
	require.True(t, found)

	_, err := engineregistry.ParsePublicKeys(second)
	require.ErrorIs(t, err, engineregistry.ErrNoKey)

	small, err := mldsa.GenerateKey(mldsa.MLDSA44())
	require.NoError(t, err)

	encoded, err := x509.MarshalPKIXPublicKey(small.PublicKey())
	require.NoError(t, err)

	_, err = engineregistry.ParsePublicKeys(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}))
	require.ErrorContains(t, err, "ML-DSA-44, and only Ed25519 and ML-DSA-65 work")
}

func pemBlocks(text string) (first, second []byte, found bool) {
	one, rest := pem.Decode([]byte(text))
	two, _ := pem.Decode(rest)

	if one == nil || two == nil {
		return nil, nil, false
	}

	return pem.EncodeToMemory(one), pem.EncodeToMemory(two), true
}

func TestTheCommandsOfOpensslCreateAPairOfKeysAndASignatureThatForgeAccepts(t *testing.T) {
	directory := t.TempDir()
	run := func(arguments ...string) {
		command := exec.Command("openssl", arguments...)
		command.Dir = directory
		output, err := command.CombinedOutput()
		require.NoError(t, err, string(output))
	}

	if exec.Command("openssl", "genpkey", "-algorithm", "ML-DSA-65", "-out", os.DevNull).Run() != nil {
		t.Skip("this machine has no openssl 3.5 or newer")
	}

	text := []byte(`{"revision":"abc"}`)
	require.NoError(t, os.WriteFile(filepath.Join(directory, "index.json"), text, 0o600))

	var keyFile []byte
	signatures := map[string][]byte{}

	for algorithm, file := range map[string]string{"ed25519": "index.json.sig", "ML-DSA-65": "index.json.mldsa65.sig"} {
		run("genpkey", "-algorithm", algorithm, "-out", "key.pem")
		run("pkey", "-in", "key.pem", "-pubout", "-out", "public.pem")
		run("pkeyutl", "-sign", "-rawin", "-inkey", "key.pem", "-in", "index.json", "-out", file)

		public, err := os.ReadFile(filepath.Join(directory, "public.pem"))
		require.NoError(t, err)
		keyFile = append(keyFile, public...)

		signatures[file], err = os.ReadFile(filepath.Join(directory, file))
		require.NoError(t, err)
	}

	keys, err := engineregistry.ParsePublicKeys(keyFile)
	require.NoError(t, err)

	index, err := engineregistry.Open(text, signatures, keys)
	require.NoError(t, err)
	require.Equal(t, "abc", index.Revision)
}
