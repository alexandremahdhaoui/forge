//go:build e2e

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

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/test/e2e/testrunner"
)

var forgeBinary string

func TestMain(m *testing.M) {
	os.Exit(runWithForgeOfThisCheckout(m))
}

func runWithForgeOfThisCheckout(m *testing.M) int {
	runDir, err := os.MkdirTemp("", "forge-e2e-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "creating the directory of the test run: %v\n", err)

		return 1
	}

	defer func() { _ = os.RemoveAll(runDir) }()

	if err := prepareForge(runDir); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return m.Run()
}

func prepareForge(runDir string) error {
	checkout, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		return fmt.Errorf("finding the checkout of forge: %w", err)
	}

	for _, variable := range os.Environ() {
		if name, _, _ := strings.Cut(variable, "="); strings.HasPrefix(name, "FORGE_") {
			if err := os.Unsetenv(name); err != nil {
				return fmt.Errorf("removing %s: %w", name, err)
			}
		}
	}

	configDir := filepath.Join(runDir, "config")
	if err := allowlisttest.WriteConfig(configDir, runDir, checkout); err != nil {
		return fmt.Errorf("allowing the directory of the test run and the checkout of forge: %w", err)
	}

	for name, value := range map[string]string{
		"XDG_CONFIG_HOME":         configDir,
		"FORGE_RUN_LOCAL_ENABLED": "true",
		"FORGE_RUN_LOCAL_BASEDIR": checkout,
		"GOWORK":                  "off",
		"GOTMPDIR":                runDir,
		"TMPDIR":                  runDir,
	} {
		if err := os.Setenv(name, value); err != nil {
			return fmt.Errorf("setting %s: %w", name, err)
		}
	}

	forgeBinary = filepath.Join(runDir, "forge")

	build := exec.Command("go", "build", "-o", forgeBinary, "./cmd/forge")
	build.Dir = checkout

	if out, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("building forge: %w: %s", err, out)
	}

	return nil
}

func TestE2EDeclarative(t *testing.T) {
	testFiles, paths, err := testrunner.LoadTestFiles("testdata")
	if err != nil {
		t.Fatal(err)
	}

	for i, testFile := range testFiles {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.ToSlash(paths[i]), "testdata/"), ".yaml")

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			for _, testCase := range testFile.TestCases {
				t.Run(testCase.Name, func(t *testing.T) {
					t.Parallel()

					workspace := t.TempDir()
					data := &testrunner.TemplateData{Binary: forgeBinary, Workspace: workspace, CWD: workspace}

					if err := testrunner.RunTestCase(data, testCase); err != nil {
						t.Fatal(err)
					}
				})
			}
		})
	}
}
