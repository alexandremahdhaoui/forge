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

package forge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

const DigestPrefix = "sha256:"

func DigestFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("digesting %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("digesting %s: %w", path, err)
	}

	return DigestPrefix + hex.EncodeToString(h.Sum(nil)), nil
}

func DigestFileOrNamesInDirectory(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("digesting %s: %w", path, err)
	}

	if !info.IsDir() {
		return DigestFile(path)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return "", fmt.Errorf("digesting the names in %s: %w", path, err)
	}

	h := sha256.New()
	for _, entry := range entries {
		h.Write([]byte(entry.Name() + "\x00"))
	}

	return DigestPrefix + hex.EncodeToString(h.Sum(nil)), nil
}

func DependencyOf(path string) (ArtifactDependency, error) {
	digest, err := DigestFileOrNamesInDirectory(path)
	if err != nil {
		return ArtifactDependency{}, err
	}

	return ArtifactDependency{Path: path, Digest: digest}, nil
}
