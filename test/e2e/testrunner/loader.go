//go:build e2e || unit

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

package testrunner

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// LoadTestFiles recursively discovers all *.yaml files under dir using
// filepath.WalkDir and parses each into a TestFile. It returns the parsed
// test files, their file paths (for naming test cases), and any error
// encountered.
func LoadTestFiles(dir string) ([]TestFile, []string, error) {
	var allPaths []string

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".yaml") {
			allPaths = append(allPaths, path)
		}
		return nil
	})
	if err != nil {
		return nil, nil, fmt.Errorf("walking %q: %w", dir, err)
	}

	if len(allPaths) == 0 {
		return nil, nil, fmt.Errorf("no YAML files found in %q", dir)
	}

	var testFiles []TestFile
	var filePaths []string
	for _, path := range allPaths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, fmt.Errorf("reading %q: %w", path, err)
		}

		tf, err := parseTestFile(data)
		if err != nil {
			return nil, nil, fmt.Errorf("parsing %q: %w", path, err)
		}

		testFiles = append(testFiles, tf)
		filePaths = append(filePaths, path)
	}

	return testFiles, filePaths, nil
}

func parseTestFile(data []byte) (TestFile, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	var tf TestFile
	if err := decoder.Decode(&tf); err != nil {
		return TestFile{}, err
	}

	if len(tf.TestCases) == 0 {
		return TestFile{}, errors.New("the file holds no case")
	}

	for i, tc := range tf.TestCases {
		if tc.Name == "" {
			return TestFile{}, fmt.Errorf("case %d has no name", i+1)
		}

		if len(tc.Steps) == 0 {
			return TestFile{}, fmt.Errorf("case %q has no steps", tc.Name)
		}

		for j, step := range tc.Steps {
			if err := refuseUnknownChecks(step.Expected); err != nil {
				return TestFile{}, fmt.Errorf("case %q, step %d: %w", tc.Name, j+1, err)
			}
		}
	}

	return tf, nil
}

func refuseUnknownChecks(expected map[string]interface{}) error {
	for _, output := range []string{"stdout", "stderr", "text", "content"} {
		checks, _ := expected[output].(map[string]interface{})
		for check := range checks {
			if !slices.Contains(knownChecks, check) {
				return fmt.Errorf("%s holds the unknown check %q, the checks are %s", output, check, strings.Join(knownChecks, ", "))
			}
		}
	}

	return nil
}
