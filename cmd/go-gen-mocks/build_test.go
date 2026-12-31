//go:build unit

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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAKeyWithoutAnEffectIsRefusedByName(t *testing.T) {
	for _, key := range []string{"mocksDir", "mockeryVersion"} {
		_, err := SpecFromMap(map[string]any{key: "v3.0.0"})

		assert.EqualError(t, err, "field "+key+": not a key of Spec; the keys are none")
	}
}

func TestTheVersionOfMockeryNeverComesFromAnInstalledProgram(t *testing.T) {
	for chosen, want := range map[string]string{"": "v3.9.2", "v3.8.0": "v3.8.0"} {
		t.Setenv("MOCKERY_VERSION", chosen)

		assert.Equal(t, []string{"go", "run", "github.com/vektra/mockery/v3@" + want}, mockery().Args)
	}
}
