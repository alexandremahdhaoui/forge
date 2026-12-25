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

package godeps

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"golang.org/x/mod/modfile"
)

const outsideOfThisMachine = ""

func (t *dependencyTracker) readModules(moduleDir string, goMod *modfile.File) error {
	t.modules = map[string]string{}
	mainModules := map[string]*modfile.File{moduleDir: goMod}

	var replacedByTheWorkspace []*modfile.Replace

	goWork := t.findGoWork(moduleDir)
	if goWork != "" {
		content, err := os.ReadFile(goWork)
		if err != nil {
			return fmt.Errorf("reading %s: %w", goWork, err)
		}

		workspace, err := modfile.ParseWork(goWork, content, nil)
		if err != nil {
			return fmt.Errorf("parsing %s: %w", goWork, err)
		}

		for _, use := range workspace.Use {
			dir := from(filepath.Dir(goWork), use.Path)

			mainModules[dir], err = parseGoMod(filepath.Join(dir, "go.mod"))
			if err != nil {
				return fmt.Errorf("reading the module %s of %s: %w", use.Path, goWork, err)
			}
		}

		replacedByTheWorkspace = workspace.Replace
	}

	for _, module := range mainModules {
		for _, require := range module.Require {
			t.modules[require.Mod.Path] = outsideOfThisMachine
		}
	}

	for dir, module := range mainModules {
		t.replaceModules(dir, module.Replace)
	}

	t.replaceModules(filepath.Dir(goWork), replacedByTheWorkspace)

	for dir, module := range mainModules {
		t.modules[module.Module.Mod.Path] = dir
	}

	for _, dir := range t.modules {
		if dir != outsideOfThisMachine {
			t.record(filepath.Join(dir, "go.mod"))
		}
	}

	return nil
}

func (t *dependencyTracker) replaceModules(base string, replacements []*modfile.Replace) {
	for _, replacement := range replacements {
		t.modules[replacement.Old.Path] = outsideOfThisMachine

		if replacement.New.Version == "" {
			t.modules[replacement.Old.Path] = from(base, replacement.New.Path)
		}
	}
}

func (t *dependencyTracker) findGoWork(moduleDir string) string {
	switch chosen := t.settings.variable("GOWORK"); chosen {
	case "off":
		return ""
	case "", "auto":
	default:
		t.record(chosen)

		return chosen
	}

	for dir := moduleDir; ; dir = filepath.Dir(dir) {
		goWork := filepath.Join(dir, "go.work")
		t.record(goWork)

		if info, err := os.Stat(goWork); err == nil && !info.IsDir() {
			return goWork
		}

		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}

func (t *dependencyTracker) directoryOf(importPath string) (dir string, known bool) {
	module := ""

	for path := range t.modules {
		if gosource.ModuleCarries(path, importPath) && len(path) > len(module) {
			module = path
		}
	}

	dir, known = t.modules[module]
	if dir == outsideOfThisMachine {
		return "", known
	}

	return filepath.Join(dir, filepath.FromSlash(importPath[len(module):])), true
}

func from(base, dir string) string {
	if filepath.IsAbs(dir) {
		return dir
	}

	return filepath.Join(base, dir)
}
