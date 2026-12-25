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

package engineregistry

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"

	"golang.org/x/mod/semver"
)

const (
	SignatureFile        = "index.json.sig"
	SignatureFileMLDSA65 = "index.json.mldsa65.sig"

	LastReleaseWithOneSignature = "v0.60.0"
)

var (
	ErrUnproven = errors.New("nothing proves the content of the registry")
	ErrNoKey    = errors.New("this program knows no public Ed25519 key for the registry of engines")

	//go:embed public-keys.pem
	publicKeys []byte
)

type Keys struct {
	Ed25519 []ed25519.PublicKey
	MLDSA65 []*mldsa.PublicKey
}

func PublicKeys() (Keys, error) {
	return ParsePublicKeys(publicKeys)
}

func ParsePublicKeys(text []byte) (Keys, error) {
	var keys Keys

	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return Keys{}, fmt.Errorf("parsing the public keys of the registry: %w", err)
		}

		switch key := parsed.(type) {
		case ed25519.PublicKey:
			keys.Ed25519 = append(keys.Ed25519, key)
		case *mldsa.PublicKey:
			if key.Parameters() != mldsa.MLDSA65() {
				return Keys{}, fmt.Errorf("parsing the public keys of the registry: a key is of the type %s, and only Ed25519 and ML-DSA-65 work", key.Parameters())
			}

			keys.MLDSA65 = append(keys.MLDSA65, key)
		default:
			return Keys{}, fmt.Errorf("parsing the public keys of the registry: a key is of the type %T, and only Ed25519 and ML-DSA-65 work", parsed)
		}
	}

	if len(keys.Ed25519) == 0 {
		return Keys{}, ErrNoKey
	}

	return keys, nil
}

func (k Keys) For(version string) Keys {
	if semver.Compare(version, LastReleaseWithOneSignature) <= 0 {
		k.MLDSA65 = nil
	}

	return k
}

func (k Keys) Newest() Keys {
	return Keys{Ed25519: k.Ed25519[:min(1, len(k.Ed25519))], MLDSA65: k.MLDSA65[:min(1, len(k.MLDSA65))]}
}

func (k Keys) SignatureFiles() []string {
	if len(k.MLDSA65) == 0 {
		return []string{SignatureFile}
	}

	return []string{SignatureFile, SignatureFileMLDSA65}
}

func (k Keys) verify(index []byte, signatures map[string][]byte) error {
	for _, file := range k.SignatureFiles() {
		signature, given := signatures[file]
		if !given {
			return fmt.Errorf("%w, because its signature %s is missing", ErrUnproven, file)
		}

		if !k.proves(file, index, signature) {
			return fmt.Errorf("%w, because its signature %s is wrong", ErrUnproven, file)
		}
	}

	return nil
}

func (k Keys) proves(file string, index, signature []byte) bool {
	if file == SignatureFileMLDSA65 {
		return slices.ContainsFunc(k.MLDSA65, func(key *mldsa.PublicKey) bool { return mldsa.Verify(key, index, signature, nil) == nil })
	}

	return slices.ContainsFunc(k.Ed25519, func(key ed25519.PublicKey) bool { return ed25519.Verify(key, index, signature) })
}
