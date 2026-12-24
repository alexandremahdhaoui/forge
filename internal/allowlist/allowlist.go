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

package allowlist

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/adapter/userconfigadapter"
)

const allowedByDefault = "github.com/alexandremahdhaoui"

type list struct {
	addresses   []string
	directories []string
}

func Address(address string) error {
	allowed, err := read()
	if err != nil {
		return err
	}

	bare, _, _ := strings.Cut(address, "@")
	if allowed.carriesAddress(bare) {
		return nil
	}

	return denied("the address "+bare, bare)
}

func Remote(remote string) error {
	if filepath.IsAbs(remote) {
		return Directory(remote)
	}

	address, ok := addressOfRemote(remote)
	if !ok {
		return fmt.Errorf("%s is neither an address of https or ssh nor an absolute directory", remote)
	}

	return Address(address)
}

func Directory(dir string) error {
	allowed, err := read()
	if err != nil {
		return err
	}

	resolved, err := resolve(dir)
	if err != nil {
		return err
	}

	if allowed.carriesDirectory(resolved) {
		return nil
	}

	_, inside, err := repositoryAround(resolved)
	if err != nil {
		return err
	}

	if !inside {
		return denied("the directory "+resolved+" is in no git repository and", resolved)
	}

	return allowed.checkRepositoriesAround(resolved)
}

func RepositoriesAround(dir string) error {
	allowed, err := read()
	if err != nil {
		return err
	}

	resolved, err := resolve(dir)
	if err != nil {
		return err
	}

	return allowed.checkRepositoriesAround(resolved)
}

func resolve(dir string) (string, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolving the directory %s: %w", dir, err)
	}

	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", fmt.Errorf("resolving the directory %s: %w", dir, err)
	}

	return resolved, nil
}

func (l list) checkRepositoriesAround(dir string) error {
	for {
		if l.carriesDirectory(dir) {
			return nil
		}

		found, inside, err := repositoryAround(dir)
		if err != nil {
			return err
		}

		if !inside {
			return nil
		}

		if !l.carriesDirectory(found.root) {
			if err := l.checkOrigin(found); err != nil {
				return err
			}
		}

		parent := filepath.Dir(found.root)
		if parent == found.root {
			return nil
		}

		dir = parent
	}
}

func (l list) checkOrigin(found repository) error {
	address, ok := addressOfRemote(found.origin)

	switch {
	case ok && l.carriesAddress(address):
		return nil
	case ok:
		return denied("the repository "+address, address)
	case found.origin == "":
		return denied("the repository "+found.root+" has no remote origin and", found.root)
	default:
		return denied("the repository "+found.root+" has a remote origin that is no address of https or ssh and", found.root)
	}
}

func (l list) carriesAddress(address string) bool {
	if path.Clean(address) != address {
		return false
	}

	for _, entry := range l.addresses {
		if address == entry || strings.HasPrefix(address, entry+"/") {
			return true
		}
	}

	return false
}

func (l list) carriesDirectory(dir string) bool {
	for _, entry := range l.directories {
		if dir == entry || strings.HasPrefix(dir, strings.TrimSuffix(entry, "/")+"/") {
			return true
		}
	}

	return false
}

func read() (list, error) {
	config, err := userconfigadapter.Read()
	if err != nil {
		return list{}, fmt.Errorf("reading the allow list: %w", err)
	}

	allowed := list{addresses: []string{allowedByDefault}}

	for _, entry := range config.Allow {
		host, _, _ := strings.Cut(entry, "/")

		switch {
		case filepath.IsAbs(entry):
			allowed.directories = append(allowed.directories, resolvedOrClean(entry))
		case strings.Contains(host, ".") && host != "." && host != "..":
			allowed.addresses = append(allowed.addresses, path.Clean(entry))
		default:
			return list{}, fmt.Errorf("reading the allow list in %s: %q is neither an address such as github.com/NAME/REPOSITORY nor an absolute directory", location(), entry)
		}
	}

	return allowed, nil
}

func resolvedOrClean(dir string) string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved
	}

	return filepath.Clean(dir)
}

func denied(subject, line string) error {
	return fmt.Errorf("%s is not on your allow list. When you trust it, add this line to the list `allow` in %s:\nallow:\n  - %s", subject, location(), line)
}

func location() string {
	if file, ok := userconfigadapter.Path(); ok {
		return file
	}

	return "forge/config.yaml below XDG_CONFIG_HOME, because this user has no home directory"
}
