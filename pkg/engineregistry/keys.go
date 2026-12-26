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
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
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

type Keys []crypto.PublicKey

func PublicKeys() (Keys, error) {
	return ParsePublicKeys(publicKeys)
}

func ParsePublicKeys(text []byte) (Keys, error) {
	var (
		keys  Keys
		whole []byte
	)

	for block, rest := pem.Decode(text); block != nil; block, rest = pem.Decode(rest) {
		key, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("parsing the public keys of the registry: %w", err)
		}

		if !isSupported(key) {
			return nil, errors.New("parsing the public keys of the registry: unsupported key, only ML-DSA-65 and Ed25519 work")
		}

		keys = append(keys, key)
		whole = append(whole, pem.EncodeToMemory(block)...)
	}

	switch {
	case len(bytes.TrimSpace(text)) == 0:
		return nil, ErrNoKey
	case !bytes.Equal(whole, text):
		return nil, errors.New("parsing the public keys of the registry: damaged key, or text that belongs to no key")
	default:
		return keys, nil
	}
}

func isSupported(key crypto.PublicKey) bool {
	switch key := key.(type) {
	case *mldsa.PublicKey:
		return key.Parameters() == mldsa.MLDSA65()
	case ed25519.PublicKey:
		return true
	default:
		return false
	}
}

func (k Keys) SigningKey() Keys { return k[:min(1, len(k))] }

func (k Keys) Verify(text, signature []byte) bool {
	return slices.ContainsFunc(k, func(key crypto.PublicKey) bool {
		switch key := key.(type) {
		case *mldsa.PublicKey:
			return mldsa.Verify(key, text, signature, nil) == nil
		case ed25519.PublicKey:
			return ed25519.Verify(key, text, signature)
		default:
			return false
		}
	})
}
