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
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"syscall"

	"sigs.k8s.io/yaml"

	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

var kindsOfEngines = []string{"mcp-server", "builder", "test-runner", "testenv-subengine", "dependency-detector"}

func IsKindOfEngine(kind string) bool {
	return slices.Contains(kindsOfEngines, kind)
}

func EnginesOfMembers(members []string, readFile func(name string) ([]byte, error)) ([]registrytypes.Engine, error) {
	var engines []registrytypes.Engine

	for _, member := range members {
		declared, err := DeclaredEngines(func(name string) ([]byte, error) { return readFile(path.Join(member, name)) })
		if err != nil {
			return nil, fmt.Errorf("listing the engines of %s: %w", member, err)
		}

		for _, engine := range declared {
			engine.Directory = path.Join(member, engine.Directory)
			engines = append(engines, engine)
		}
	}

	return engines, nil
}

func DeclaredEngines(readFile func(name string) ([]byte, error)) ([]registrytypes.Engine, error) {
	engines, broken, err := ReadableEngines(readFile)
	for _, declaration := range broken {
		err = errors.Join(err, declaration.Err)
	}

	if err != nil {
		return nil, err
	}

	return engines, nil
}

type BrokenDeclaration struct {
	Name string
	Err  error
}

func ReadableEngines(readFile func(name string) ([]byte, error)) ([]registrytypes.Engine, []BrokenDeclaration, error) {
	var repository struct {
		Factory struct {
			Module string `json:"module"`
		} `json:"factory"`
		Build []struct {
			Src string `json:"src"`
		} `json:"build"`
	}

	if err := readYAML(readFile, "forge.yaml", &repository); err != nil {
		return nil, nil, err
	}

	var (
		engines []registrytypes.Engine
		broken  []BrokenDeclaration
		seen    = map[string]bool{".": true}
	)

	for _, entry := range repository.Build {
		directory := path.Clean(entry.Src)
		if seen[directory] || !fs.ValidPath(directory) {
			continue
		}

		seen[directory] = true

		kind, err := kindOfTheEngineIn(readFile, directory)
		if err != nil {
			broken = append(broken, BrokenDeclaration{Name: path.Base(directory), Err: err})
		}

		if kind != "" && repository.Factory.Module != "" {
			engines = append(engines, registrytypes.Engine{
				Name:      path.Base(directory),
				Address:   path.Join(repository.Factory.Module, directory),
				Kind:      kind,
				Directory: directory,
			})
		}
	}

	slices.SortFunc(engines, func(left, right registrytypes.Engine) int {
		return cmp.Or(cmp.Compare(left.Name, right.Name), cmp.Compare(left.Directory, right.Directory))
	})

	return engines, broken, nil
}

func kindOfTheEngineIn(readFile func(name string) ([]byte, error), directory string) (string, error) {
	var cell struct {
		Kind      string `json:"kind"`
		Language  string `json:"language"`
		Generator string `json:"generator"`
	}

	if err := readYAML(readFile, path.Join(directory, "forge-dev.yaml"), &cell); err != nil {
		return "", err
	}

	goCompilesIt := cell.Language == "" || cell.Language == "go"
	if cell.Generator != "" || !goCompilesIt || !IsKindOfEngine(cell.Kind) {
		return "", nil
	}

	return cell.Kind, nil
}

func readYAML(readFile func(name string) ([]byte, error), name string, into any) error {
	content, err := readFile(name)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}

	if err := yaml.Unmarshal(content, into); err != nil {
		return fmt.Errorf("parsing %s: %w", name, err)
	}

	return nil
}
