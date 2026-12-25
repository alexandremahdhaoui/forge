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

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

type cellFiles struct {
	unsaved map[string]string
	pending map[string][]byte
	paths   []string
	removed map[string]bool
	notes   []string

	unsavedWasRead bool
}

func newCellFiles(unsaved map[string]string) *cellFiles {
	return &cellFiles{unsaved: unsaved, pending: map[string][]byte{}, removed: map[string]bool{}}
}

func (f *cellFiles) read(path string) ([]byte, error) {
	path = filepath.Clean(path)

	if content, isPending := f.pending[path]; isPending {
		return content, nil
	}

	if f.removed[path] {
		return nil, &fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist}
	}

	if text, isUnsaved := f.unsaved[path]; isUnsaved {
		f.unsavedWasRead = true

		return []byte(text), nil
	}

	return os.ReadFile(path)
}

func (f *cellFiles) exists(path string) (bool, error) {
	path = filepath.Clean(path)

	_, isUnsaved := f.unsaved[path]
	if _, isPending := f.pending[path]; isPending || isUnsaved && !f.removed[path] {
		return true, nil
	}

	if f.removed[path] {
		return false, nil
	}

	_, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return err == nil, err
}

func (f *cellFiles) write(path string, content []byte) {
	path = filepath.Clean(path)

	if _, isPending := f.pending[path]; !isPending {
		f.paths = append(f.paths, path)
	}

	f.pending[path] = content
	delete(f.removed, path)
}

func (f *cellFiles) remove(path string) {
	path = filepath.Clean(path)
	delete(f.pending, path)

	f.removed[path] = true
}

func (f *cellFiles) note(format string, values ...any) {
	f.notes = append(f.notes, fmt.Sprintf(format, values...))
}

func (f *cellFiles) save() error {
	for _, note := range f.notes {
		log.Print(note)
	}

	for path := range f.removed {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing the stale generated file %s: %w", path, err)
		}
	}

	for _, path := range f.paths {
		content, isPending := f.pending[path]
		if !isPending {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("creating the directory of %s: %w", path, err)
		}

		if err := os.WriteFile(path, content, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}

		log.Printf("forge-dev: generated %s", path)
	}

	return nil
}
