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

package godeps

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type settings struct {
	Args []string          `json:"args"`
	Env  map[string]string `json:"env"`
}

func settingsOf(spec map[string]any) (settings, error) {
	var read settings

	content, err := json.Marshal(spec)
	if err != nil {
		return read, fmt.Errorf("reading the settings of the build: %w", err)
	}

	if err := json.Unmarshal(content, &read); err != nil {
		return read, fmt.Errorf("reading the settings of the build: %w", err)
	}

	return read, nil
}

func (s settings) variable(name string) string {
	if value, isSet := s.Env[name]; isSet {
		return value
	}

	return os.Getenv(name)
}

func (s settings) moduleFile() string {
	file := ""
	args := append(strings.Fields(s.variable("GOFLAGS")), s.Args...)

	for i, arg := range args {
		name, value, hasValue := strings.Cut(arg, "=")
		if strings.TrimPrefix(strings.TrimPrefix(name, "-"), "-") != "modfile" {
			continue
		}

		if !hasValue && i+1 < len(args) {
			value = args[i+1]
		}

		file = value
	}

	return file
}
