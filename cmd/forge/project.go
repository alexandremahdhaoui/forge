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
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/cmdutil"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

var projectMu sync.Mutex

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

	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("reading the working directory: %w", err)
	}

	if err := allowlist.Directory(wd); err != nil {
		return fmt.Errorf("forge builds, tests and runs nothing here: %w", err)
	}

	toolresolver.EnsureWorkspaceBin(wd)

	if err := cmdutil.SourceEnvFile(config.EnvFile); err != nil {
		return fmt.Errorf("sourcing envFile: %w", err)
	}

	return nil
}

func workspaceTool(name string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("reading the working directory: %w", err)
	}

	if err := allowlist.RepositoriesAround(wd); err != nil {
		return "", fmt.Errorf("forge starts no %s here: %w", name, err)
	}

	if allowlist.Directory(wd) == nil {
		toolresolver.EnsureWorkspaceBin(wd)

		return "", nil
	}

	tool, _ := toolresolver.WorkspaceToolInStore(wd, name)

	return tool, nil
}

func checkEnginesMayStart(cfgPath string) error {
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("reading the working directory: %w", err)
	}

	for _, dir := range []string{wd, filepath.Dir(cfgPath)} {
		if err := allowlist.Directory(dir); err != nil {
			return fmt.Errorf("the structure of %s is valid, but forge starts no engine to check the rest: %w", cfgPath, err)
		}
	}

	return nil
}

func enterProject(cwd string) (func(), error) {
	projectMu.Lock()

	leaveCWD, err := setupCWD(cwd)
	if err != nil {
		projectMu.Unlock()
		return nil, err
	}

	environment := os.Environ()
	wd, wdErr := os.Getwd()

	leave := func() {
		restoreEnvironment(environment)

		if wdErr == nil {
			_ = os.Chdir(wd)
		}

		leaveCWD()
		projectMu.Unlock()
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
