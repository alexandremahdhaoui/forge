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
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func (c *testenvCommands) cmdDelete(testID string) error {
	if testID == "" {
		return fmt.Errorf("test ID is required")
	}

	config, err := forge.ReadSpec()
	if err != nil {
		return fmt.Errorf("failed to read forge.yaml: %w", err)
	}

	artifactStorePath, err := forge.GetArtifactStorePath(config.ArtifactStorePath)
	if err != nil {
		return fmt.Errorf("failed to get artifact store path: %w", err)
	}

	store, err := forge.ReadArtifactStore(artifactStorePath)
	if err != nil {
		return fmt.Errorf("failed to read artifact store: %w", err)
	}

	env, err := forge.GetTestEnvironment(&store, testID)
	if err != nil {
		return fmt.Errorf("test environment not found: %s", testID)
	}

	var testSpec *forge.TestSpec
	for i := range config.Test {
		if config.Test[i].Name == env.Name {
			testSpec = &config.Test[i]
			break
		}
	}

	var cleanupErr error
	if env.Subengines == nil && testSpec != nil && testSpec.Testenv != "" {
		if !strings.HasPrefix(testSpec.Testenv, "forge://") {
			return errRecordPredatesSubengineList(testID, artifactStorePath)
		}

		env.Subengines = []forge.SubengineRecord{{Engine: testSpec.Testenv}}
	}

	if err := c.deleteRecordedSubengines(env); err != nil {
		cleanupErr = fmt.Errorf("failed to orchestrate cleanup: %w", err)
	} else {
		cleanupErr = removeManagedResources(env)
	}

	if cleanupErr != nil {
		if err := recordEnvironment(config, env); err != nil {
			return errors.Join(cleanupErr, err)
		}

		return cleanupErr
	}

	if err := forge.AtomicDeleteTestEnvironment(artifactStorePath, testID); err != nil {
		return fmt.Errorf("failed to delete test environment: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Deleted test environment: %s\n", testID)
	return nil
}

func removeManagedResources(env *forge.TestEnvironment) error {
	refusals := []error{}
	remaining := []string{}

	for _, resource := range env.ManagedResources {
		if err := os.RemoveAll(resource); err != nil {
			refusals = append(refusals, fmt.Errorf("removing the resource %s: %w", resource, err))
			remaining = append(remaining, resource)
		}
	}

	env.ManagedResources = remaining

	return errors.Join(refusals...)
}

func errRecordPredatesSubengineList(testID string, artifactStorePath string) error {
	return fmt.Errorf(
		"refusing to delete test environment %s: its record predates the subengine list, "+
			"so forge cannot name what the create built and deleting the record would leak every resource it left standing. "+
			"Clean up by hand: delete the %s entry under testEnvironments in %s, "+
			"then delete the directory that entry names in its tmpDir field",
		testID,
		testID,
		artifactStorePath,
	)
}

func (c *testenvCommands) deleteEngine(subengine forge.SubengineRecord, env *forge.TestEnvironment) error {
	metadata := map[string]string{}
	maps.Copy(metadata, env.Metadata)
	maps.Copy(metadata, subengine.Metadata)
	subengine.Metadata = metadata

	_, err := c.callEngine(context.Background(), subengine.Engine, "delete", inputsOf(subengine, env))
	if errors.Is(err, engineregistry.ErrUnknownEngine) {
		return fmt.Errorf("%w, and delete a test environment of an older forge with that older forge first", err)
	}

	return err
}

func (c *testenvCommands) deleteRecordedSubengines(env *forge.TestEnvironment) error {
	var cleanupErrors []error
	remaining := make([]forge.SubengineRecord, 0, len(env.Subengines))

	for _, subengine := range slices.Backward(env.Subengines) {
		fmt.Fprintf(os.Stderr, "Tearing down %s...\n", subengine.Engine)

		if err := c.deleteEngine(subengine, env); err != nil {
			cleanupErrors = append(cleanupErrors, fmt.Errorf("failed to delete with %s: %w", subengine.Engine, err))
			remaining = append(remaining, subengine)
			continue
		}

		fmt.Fprintf(os.Stderr, "  ✓ %s teardown complete\n", subengine.Engine)
	}

	slices.Reverse(remaining)
	env.Subengines = remaining

	if len(cleanupErrors) > 0 {
		return fmt.Errorf("cleanup errors (resources may be leaked): %v", cleanupErrors)
	}

	return nil
}
