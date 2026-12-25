//go:build unit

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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTheSpecRefusesEveryEmptyListAndEmptyText(t *testing.T) {
	specWith := func(key string) map[string]any {
		text := func(name, value string) string {
			if name == key {
				return ""
			}

			return value
		}

		services := []any{map[string]any{
			"name":    text("name", "a"),
			"binary":  text("binary", "a"),
			"addrEnv": text("addrEnv", "A"),
			"after": []any{map[string]any{
				"command": text("command", "a"),
				"export":  text("export", "B"),
			}},
		}}
		if key == "services" {
			services = []any{}
		}

		return map[string]any{"services": services}
	}

	assert.True(t, ValidateMap(specWith("no empty key")).Valid)

	for _, key := range []string{"services", "name", "binary", "addrEnv", "command", "export"} {
		assert.False(t, ValidateMap(specWith(key)).Valid, "an empty %s was accepted", key)
	}
}
