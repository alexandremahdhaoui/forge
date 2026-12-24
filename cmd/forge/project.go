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
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

func startsPrograms(command string, args []string) bool {
	switch command {
	case "build", "test-all", "run", "cu":
		return true
	case "test":
		return len(args) > 0 && slices.Contains([]string{"run", "create-env", "delete-env"}, args[0])
	}

	return false
}

func loadProject() error {
	config, err := loadConfig()
	if err != nil {
		return nil
	}

	project, err := allowlist.Directory(".")
	if err != nil {
		return fmt.Errorf("forge builds, tests and runs nothing here: %w", err)
	}

	toolresolver.EnsureWorkspaceBin(project)

	if err := cmdutil.SourceEnvFile(callInProgress, config.EnvFile); err != nil {
		return fmt.Errorf("sourcing envFile: %w", err)
	}

	return nil
}

func workspaceTool(name string) (string, error) {
	current, err := workdir.Current()
	if err != nil {
		return "", err
	}

	if err := allowlist.RepositoriesAround(current); err != nil {
		return "", fmt.Errorf("forge starts no %s here: %w", name, err)
	}

	if allowed, err := allowlist.Directory(current.Path()); err == nil {
		toolresolver.EnsureWorkspaceBin(allowed)

		return "", nil
	}

	tool, _ := toolresolver.WorkspaceToolInStore(current, name)

	return tool, nil
}

func checkEnginesMayStart(cfgPath string) error {
	for _, dir := range []string{".", filepath.Dir(cfgPath)} {
		if _, err := allowlist.Directory(dir); err != nil {
			return fmt.Errorf("the structure of %s is valid, but forge starts no engine to check the rest: %w", cfgPath, err)
		}
	}

	return nil
}

func enterProject(ctx context.Context, cwd string) (func(), error) {
	leaveCWD, err := setupCWD(ctx, cwd)
	if err != nil {
		return nil, err
	}

	environment := os.Environ()

	leave := func() {
		restoreEnvironment(environment)
		leaveCWD()
	}

	if err := resolveWorkspace(); err != nil {
		log.Printf("Warning: workspace resolution failed: %v", err)
	}

	if err := installEngineRegistry(); err != nil {
		leave()
		return nil, err
	}

	if err := loadProject(); err != nil {
		leave()
		return nil, err
	}

	return leave, nil
}

func restoreEnvironment(environment []string) {
	os.Clearenv()

	for _, entry := range environment {
		name, value, _ := strings.Cut(entry, "=")
		_ = os.Setenv(name, value)
	}
}
