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

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func runTestAll(_ []string) (reports []*forge.TestReport, err error) {
	fmt.Fprintln(os.Stderr, "🔨 Building all artifacts...")
	buildResult, err := buildAll("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ Build failed: %v\n", err)
		return nil, fmt.Errorf("build failed: %w", err)
	}
	printBuildResult(buildResult, "")
	fmt.Fprintln(os.Stderr, "✅ Build completed successfully")

	config, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("failed to load forge.yaml: %w", err)
	}

	if len(config.Test) == 0 {
		fmt.Fprintln(os.Stderr, "\n⚠️  No test stages defined in forge.yaml")
		return nil, nil
	}

	fmt.Fprintf(os.Stderr, "\n🧪 Running %d test stage(s)...\n", len(config.Test))

	for i := range config.Test {
		testSpec := &config.Test[i]
		if testSpec.Manual {
			fmt.Fprintf(os.Stderr, "\n--- Skipping manual stage: %s ---\n", testSpec.Name)
			continue
		}
		fmt.Fprintf(os.Stderr, "\n--- Running test stage: %s ---\n", testSpec.Name)

		testID, report, err := testRun(&config, testSpec, []string{})
		if report != nil {
			reports = append(reports, report)
		}

		if err := endStage(testSpec, testID, err); err != nil {
			return reports, err
		}
	}

	fmt.Fprintln(os.Stderr, "\n✅ All test stages passed!")

	return reports, nil
}

func endStage(testSpec *forge.TestSpec, testID string, failure error) error {
	if failure != nil {
		fmt.Fprintf(os.Stderr, "❌ Stage '%s' failed: %v\n", testSpec.Name, failure)
		failure = fmt.Errorf("test stage '%s' failed: %w", testSpec.Name, failure)
	} else {
		fmt.Fprintf(os.Stderr, "✅ Stage '%s' passed\n", testSpec.Name)
	}

	if testID == "" {
		return failure
	}

	if err := cleanupTestEnvironmentByID(testSpec, testID); err != nil {
		fmt.Fprintf(os.Stderr, "❌ The test environment of stage '%s' still exists: %v\n", testSpec.Name, err)

		return errors.Join(failure, fmt.Errorf("cleaning up after test stage '%s': %w", testSpec.Name, err))
	}

	fmt.Fprintf(os.Stderr, "🧹 Cleaned up test environment for stage '%s'\n", testSpec.Name)

	return failure
}

func cleanupTestEnvironmentByID(testSpec *forge.TestSpec, testID string) error {
	if testID == "" {
		return fmt.Errorf("testID is required for cleanup")
	}

	if err := testDeleteEnv(testSpec, deleteEnvArgs(testID, true)); err != nil {
		return fmt.Errorf("failed to delete environment %s: %w", testID, err)
	}

	return nil
}
