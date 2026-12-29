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

package licenseheader

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func DefaultExcludeDirs() map[string]bool {
	return map[string]bool{
		"target":       true,
		"vendor":       true,
		".git":         true,
		"build":        true,
		"tmp":          true,
		".tmp":         true,
		"node_modules": true,
	}
}

func HasHeader(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	inBlock := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if line == "" {
			continue
		}

		if inBlock {
			if hasLicenseMarker(line) {
				return true, nil
			}

			if strings.Contains(line, "*/") {
				inBlock = false
			}

			continue
		}

		switch {
		case strings.HasPrefix(line, "/*"):
			inBlock = !strings.Contains(line, "*/")
		case !strings.HasPrefix(line, "//"):
			return false, nil
		}

		if hasLicenseMarker(line) {
			return true, nil
		}
	}

	return false, scanner.Err()
}

func hasLicenseMarker(line string) bool {
	return strings.Contains(line, "Copyright") ||
		strings.Contains(line, "SPDX-License-Identifier") ||
		strings.Contains(line, "Licensed under")
}

func IsGeneratedFile(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		return strings.HasPrefix(line, "// Code generated"), nil
	}

	return false, scanner.Err()
}

func ApacheHeader(holder string, year int) string {
	return renderHeader(slashHeader, copyrightOf(holder, year), "\n") + "\n"
}

func PrependHeader(path, holder string, year int) error {
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	return os.WriteFile(path, append([]byte(ApacheHeader(holder, year)), original...), info.Mode())
}

type Stats struct {
	Total            int
	AlreadyLicensed  int
	GeneratedSkipped int
	Added            int
}

func AddHeaders(rootDir, holder string, extensions []string, exclude map[string]bool) (Stats, error) {
	var stats Stats

	year := time.Now().Year()

	err := walkFiles(rootDir, extensions, exclude, func(path string) error {
		stats.Total++

		generated, err := IsGeneratedFile(path)
		if err != nil {
			return fmt.Errorf("checking %s: %w", path, err)
		}
		if generated {
			stats.GeneratedSkipped++
			return nil
		}

		has, err := HasHeader(path)
		if err != nil {
			return fmt.Errorf("checking %s: %w", path, err)
		}
		if has {
			stats.AlreadyLicensed++
			return nil
		}

		if err := PrependHeader(path, holder, year); err != nil {
			return fmt.Errorf("writing header to %s: %w", path, err)
		}
		stats.Added++

		return nil
	})

	return stats, err
}

func FindFiles(root string, extensions []string, exclude map[string]bool) ([]string, error) {
	var files []string

	err := walkFiles(root, extensions, exclude, func(path string) error {
		if generated, err := IsGeneratedFile(path); err != nil || !generated {
			files = append(files, path)
		}

		return nil
	})

	return files, err
}

func walkFiles(root string, extensions []string, exclude map[string]bool, visit func(path string) error) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			if exclude[info.Name()] {
				return filepath.SkipDir
			}
			return nil
		}

		if !hasAnySuffix(path, extensions) {
			return nil
		}

		return visit(path)
	})
}

func hasAnySuffix(path string, extensions []string) bool {
	for _, ext := range extensions {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}
