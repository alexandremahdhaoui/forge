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
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

func writeForgeYAML(data *TemplateData, input map[string]interface{}) error {
	var content []byte

	if raw, declared := input["_raw"]; declared {
		text, ok := raw.(string)
		if !ok {
			return fmt.Errorf("write-forge-yaml: '_raw' must be a string, got %T", raw)
		}

		content = []byte(text)
	} else {
		var err error
		if content, err = yaml.Marshal(input); err != nil {
			return fmt.Errorf("write-forge-yaml: marshaling config: %w", err)
		}
	}

	data.ForgeYAML = filepath.Join(data.Workspace, "forge.yaml")
	data.CWD = data.Workspace

	for file, text := range map[string][]byte{
		data.ForgeYAML:                          content,
		filepath.Join(data.Workspace, ".envrc"): nil,
	} {
		if err := os.WriteFile(file, text, 0o644); err != nil {
			return fmt.Errorf("write-forge-yaml: writing %q: %w", file, err)
		}
	}

	return nil
}

func inputText(command, key string, input map[string]interface{}) (string, error) {
	text, ok := input[key].(string)
	if !ok {
		return "", fmt.Errorf("%s: %q must be a string, got %T", command, key, input[key])
	}

	return text, nil
}

func inputPath(command string, data *TemplateData, input map[string]interface{}) (string, error) {
	path, err := inputText(command, "path", input)
	if err != nil {
		return "", err
	}

	if filepath.IsAbs(path) {
		return path, nil
	}

	return filepath.Join(data.Workspace, path), nil
}

func writeFile(data *TemplateData, input map[string]interface{}) error {
	path, err := inputPath("write-file", data, input)
	if err != nil {
		return err
	}

	content, err := inputText("write-file", "content", input)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write-file: creating directory: %w", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write-file: writing %q: %w", path, err)
	}

	return nil
}

func checkFileExists(data *TemplateData, input map[string]interface{}) (map[string]interface{}, error) {
	path, err := inputPath("check-file-exists", data, input)
	if err != nil {
		return nil, err
	}

	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("check-file-exists: reading %q: %w", path, err)
	}

	return map[string]interface{}{"content": string(content)}, nil
}

func checkFileAbsent(data *TemplateData, input map[string]interface{}) error {
	path, err := inputPath("check-file-absent", data, input)
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("check-file-absent: file %q exists but should be absent", path)
	}

	return nil
}

func setEnv(data *TemplateData, input map[string]interface{}) {
	if data.Env == nil {
		data.Env = make(map[string]interface{})
	}

	maps.Copy(data.Env, input)
}

func environmentOf(data *TemplateData) []string {
	env := slices.DeleteFunc(os.Environ(), func(variable string) bool {
		name, _, _ := strings.Cut(variable, "=")
		_, replaced := data.Env[name]

		return replaced
	})

	for name, value := range data.Env {
		if value != nil {
			env = append(env, fmt.Sprintf("%s=%v", name, value))
		}
	}

	return env
}

func gitCommit(data *TemplateData) error {
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"add", "-A"},
		{"-c", "commit.gpgsign=false", "commit", "-q", "-m", "fixture"},
	} {
		git := exec.Command("git", args...)
		git.Dir = data.Workspace
		git.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=e2e", "GIT_AUTHOR_EMAIL=e2e@example.com",
			"GIT_COMMITTER_NAME=e2e", "GIT_COMMITTER_EMAIL=e2e@example.com",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		)

		if out, err := git.CombinedOutput(); err != nil {
			return fmt.Errorf("git-commit: running git %v: %w: %s", args, err, out)
		}
	}

	return nil
}
