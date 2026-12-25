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

package forgepath

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"golang.org/x/mod/modfile"
)

func checkWorkspaceModules() error {
	goWork := goWorkFile()

	content, err := os.ReadFile(goWork)
	if err != nil {
		return fmt.Errorf("reading go.work: %w", err)
	}

	workspace, err := modfile.ParseWork(goWork, content, nil)
	if err != nil {
		return fmt.Errorf("parsing go.work: %w", err)
	}

	root, err := workdir.Resolve(filepath.Dir(goWork))
	if err != nil {
		return fmt.Errorf("checking %s: %w", goWork, err)
	}

	if err := allowlist.RepositoriesAround(root); err != nil {
		return fmt.Errorf("checking %s: %w", goWork, err)
	}

	for _, use := range workspace.Use {
		memberAsGoNamesIt := from(filepath.Dir(goWork), use.Path)
		if _, err := allowlist.Directory(memberAsGoNamesIt); err != nil {
			return fmt.Errorf("go compiles the module %s of %s into the engine: %w", use.Path, goWork, err)
		}

		if err := checkReplacedModules(memberAsGoNamesIt); err != nil {
			return err
		}
	}

	return checkReplacements(goWork, workspace.Replace)
}

func checkReplacedModules(moduleRoot string) error {
	replacements, err := replacementsOf(moduleRoot)
	if err != nil {
		return err
	}

	return checkReplacements(filepath.Join(moduleRoot, "go.mod"), replacements)
}

func replacementsOf(moduleRoot string) ([]*modfile.Replace, error) {
	goMod := filepath.Join(moduleRoot, "go.mod")

	content, err := os.ReadFile(goMod)
	if err != nil {
		return nil, fmt.Errorf("reading go.mod: %w", err)
	}

	module, err := modfile.Parse(goMod, content, nil)
	if err != nil {
		return nil, fmt.Errorf("parsing go.mod: %w", err)
	}

	return module.Replace, nil
}

func sourceOfForgeIn(moduleRoot string) string {
	replacements, _ := replacementsOf(moduleRoot)

	for _, replacement := range replacements {
		if replacement.Old.Path == forgeModule && replacement.New.Version == "" {
			return from(moduleRoot, replacement.New.Path)
		}
	}

	return moduleRoot
}

func checkReplacements(file string, replacements []*modfile.Replace) error {
	for _, replacement := range replacements {
		if replacement.New.Version != "" {
			continue
		}

		if _, err := allowlist.Directory(from(filepath.Dir(file), replacement.New.Path)); err != nil {
			return fmt.Errorf("%s replaces %s with a directory, and go compiles it into the engine: %w", file, replacement.Old.Path, err)
		}
	}

	return nil
}

func goWorkFile() string {
	if chosen := os.Getenv("GOWORK"); chosen != "" {
		return chosen
	}

	return filepath.Join(findGoWork(), "go.work")
}

func from(base, dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}

	return filepath.Join(base, dir)
}
