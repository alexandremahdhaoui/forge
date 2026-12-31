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
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytest"
)

func TestTheKeyChangesFromEd25519ToMLDSA65InTwoReleases(t *testing.T) {
	old, current := registrytest.NewEd25519Key(t), registrytest.NewKey(t)

	forges := map[string]string{
		"before the change":            old.PublicPEM,
		"of the release with both":     old.PublicPEM + current.PublicPEM,
		"of the first new release":     current.PublicPEM + old.PublicPEM,
		"after the old key is deleted": current.PublicPEM,
	}
	releases := map[string]registrytest.Key{"signed with the old key": old, "signed with the new key": current}
	refused := map[string]string{
		"before the change":            "signed with the new key",
		"after the old key is deleted": "signed with the old key",
	}

	for forge, keyFile := range forges {
		keys, err := engineregistry.ParsePublicKeys([]byte(keyFile))
		require.NoError(t, err)

		for name, key := range releases {
			release := publishWith(t, key)
			release.reader.Keys = keys

			_, err := release.start(t)
			if refused[forge] != name {
				require.NoError(t, err, "a forge %s reads a release %s", forge, name)

				continue
			}

			require.ErrorIs(t, err, engineregistry.ErrUnproven)
			require.ErrorContains(t, err, "its signature fits no public key of this program. For a newer release, install the newest forge. For an older release, use the engine of a newer one")
		}
	}
}

func TestTheKeyFileOfThisReleaseHoldsExactlyTheseKeysInThisOrder(t *testing.T) {
	keys, err := engineregistry.PublicKeys()
	require.NoError(t, err)

	var found []string

	for _, key := range keys {
		switch key.(type) {
		case ed25519.PublicKey:
			found = append(found, "Ed25519")
		case *mldsa.PublicKey:
			found = append(found, "ML-DSA-65")
		}
	}

	require.Equal(t, []string{"Ed25519", "ML-DSA-65"}, found, "the first key signs this release, README.md of forge-self-factory shows the order of each release")
}

func TestTheFirstKeyOfTheFileSignsTheNextRelease(t *testing.T) {
	first, second := registrytest.NewKey(t), registrytest.NewEd25519Key(t)

	keys, err := engineregistry.ParsePublicKeys([]byte(first.PublicPEM + second.PublicPEM))
	require.NoError(t, err)
	require.Equal(t, append(first.PublicKeys, second.PublicKeys...), keys)
	require.Equal(t, first.PublicKeys, keys.SigningKey())
}

func TestADamagedKeyIsRefusedAndNeverSkipped(t *testing.T) {
	whole, broken := registrytest.NewEd25519Key(t).PublicPEM, registrytest.NewKey(t).PublicPEM
	end := strings.Index(broken, "\n-----END")

	for name, damaged := range map[string]string{
		"a wrong letter":      broken[:100] + "!" + broken[101:],
		"a missing letter":    broken[:end-1] + broken[end:],
		"a missing last line": broken[:end],
		"a wrong first line":  strings.Replace(broken, "BEGIN", "BEGlN", 1),
		"a cut first line":    broken[3:],
	} {
		for _, file := range []string{whole + damaged, damaged + "\n" + whole, damaged} {
			_, err := engineregistry.ParsePublicKeys([]byte(file))
			require.ErrorContains(t, err, "parsing the public keys of the registry", name)
		}
	}
}

func TestAnEmptyKeyFileAndAKeyOfAnotherTypeAreRefused(t *testing.T) {
	_, err := engineregistry.ParsePublicKeys(nil)
	require.ErrorIs(t, err, engineregistry.ErrNoKey)

	small, err := mldsa.GenerateKey(mldsa.MLDSA44())
	require.NoError(t, err)

	encoded, err := x509.MarshalPKIXPublicKey(small.PublicKey())
	require.NoError(t, err)

	_, err = engineregistry.ParsePublicKeys(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: encoded}))
	require.ErrorContains(t, err, "unsupported key, only ML-DSA-65 and Ed25519 work")
}

func TestTheCommandsOfOpensslCreateAKeyAndASignatureThatForgeAccepts(t *testing.T) {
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

	run("genpkey", "-algorithm", "ML-DSA-65", "-out", "key.pem")
	run("pkey", "-in", "key.pem", "-pubout", "-out", "public.pem")
	run("pkeyutl", "-sign", "-rawin", "-inkey", "key.pem", "-in", "index.json", "-out", "index.json.sig")

	public, err := os.ReadFile(filepath.Join(directory, "public.pem"))
	require.NoError(t, err)
	signature, err := os.ReadFile(filepath.Join(directory, "index.json.sig"))
	require.NoError(t, err)

	keys, err := engineregistry.ParsePublicKeys(public)
	require.NoError(t, err)

	index, err := engineregistry.Open(text, signature, keys)
	require.NoError(t, err)
	require.Equal(t, "abc", index.Revision)
}
