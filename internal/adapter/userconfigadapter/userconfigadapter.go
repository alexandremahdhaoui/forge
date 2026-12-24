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

package userconfigadapter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"sigs.k8s.io/yaml"
)

type Config struct {
	Allow []string `json:"allow,omitempty"`
	Tools Tools    `json:"tools,omitempty"`
}

type Tools struct {
	CU string `json:"cu,omitempty"`
	WS string `json:"ws,omitempty"`
	UI string `json:"ui,omitempty"`
}

func Path() (string, bool) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", false
	}

	return filepath.Join(configDir, "forge", "config.yaml"), true
}

func Read() (Config, error) {
	path, ok := Path()
	if !ok {
		return Config{}, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, nil
	}

	if err != nil {
		return Config{}, fmt.Errorf("reading the user configuration: %w", err)
	}

	var config Config
	if err := yaml.UnmarshalStrict(data, &config); err != nil {
		return Config{}, fmt.Errorf("parsing %s: %w", path, err)
	}

	return config, nil
}
