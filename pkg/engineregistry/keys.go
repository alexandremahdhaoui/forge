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
	"crypto/x509"
	_ "embed"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
)

var (
	ErrUnproven = errors.New("nothing proves the content of the registry")
	ErrNoKey    = errors.New("this program knows no public key for the registry of engines")

	//go:embed public-keys.pem
	publicKeys []byte
)

func PublicKeys() ([]ed25519.PublicKey, error) {
	return ParsePublicKeys(publicKeys)
}

func ParsePublicKeys(text []byte) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey

	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing the public keys of the registry: %w", err)
		}

		key, ok := parsed.(ed25519.PublicKey)
		if !ok {
			return nil, fmt.Errorf("parsing the public keys of the registry: a key is of the type %T, and only Ed25519 works", parsed)
		}

		keys = append(keys, key)
	}

	if len(keys) == 0 {
		return nil, ErrNoKey
	}

	return keys, nil
}

func Sign(index []byte, privateKey string, known []ed25519.PublicKey) ([]byte, error) {
	block, _ := pem.Decode([]byte(privateKey))
	if block == nil {
		return nil, errors.New("signing the registry: the private key is no PEM text")
	}

	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, errors.New("signing the registry: the private key is no PKCS 8 key")
	}

	key, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("signing the registry: the private key is of the type %T, and only Ed25519 works", parsed)
	}

	signature := ed25519.Sign(key, index)
	if verify(index, signature, known) != nil {
		return nil, errors.New("signing the registry: this program does not know the public half of the private key, so no forge could read the registry. " +
			"Add the public key to pkg/engineregistry/public-keys.pem of forge")
	}

	return signature, nil
}

func verify(index, signature []byte, known []ed25519.PublicKey) error {
	if slices.ContainsFunc(known, func(key ed25519.PublicKey) bool { return ed25519.Verify(key, index, signature) }) {
		return nil
	}

	return fmt.Errorf("%w, because its signature is wrong", ErrUnproven)
}
