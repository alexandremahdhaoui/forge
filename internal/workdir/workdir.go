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

package workdir

import (
	"fmt"
	"os"
	"path/filepath"
)

const variableOfTheShell = "PWD"

type Directory struct {
	path string
}

func Current() (Directory, error) {
	return Resolve(".")
}

func Resolve(dir string) (Directory, error) {
	if !filepath.IsAbs(dir) {
		current, err := os.Getwd()
		if err != nil {
			return Directory{}, fmt.Errorf("reading the working directory: %w", err)
		}

		current, err = filepath.EvalSymlinks(current)
		if err != nil {
			return Directory{}, fmt.Errorf("resolving the working directory: %w", err)
		}

		dir = filepath.Join(current, dir)
	}

	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return Directory{}, fmt.Errorf("resolving the directory %q: %w", dir, err)
	}

	return Directory{path: resolved}, nil
}

func (d Directory) Enter() error {
	if err := os.Chdir(d.path); err != nil {
		return fmt.Errorf("changing to the directory: %w", err)
	}

	if err := os.Setenv(variableOfTheShell, d.path); err != nil {
		return fmt.Errorf("naming the directory %q in %s: %w", d.path, variableOfTheShell, err)
	}

	return nil
}

func (d Directory) Path() string {
	return d.path
}

func (d Directory) NearestAbove(fits func(dir string) bool) (Directory, bool) {
	for dir := d.path; ; dir = filepath.Dir(dir) {
		if fits(dir) {
			return Directory{path: dir}, true
		}

		if dir == filepath.Dir(dir) {
			return Directory{}, false
		}
	}
}

func Holds(name string) func(dir string) bool {
	return func(dir string) bool {
		info, err := os.Stat(filepath.Join(dir, name))

		return err == nil && !info.IsDir()
	}
}
