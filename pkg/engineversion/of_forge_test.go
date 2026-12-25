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

package engineversion

import (
	"runtime/debug"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestAnEngineOfAnotherRepositoryNamesTheVersionOfItsForgeAndNotItsOwn(t *testing.T) {
	builtWith := func(forge *debug.Module) *debug.BuildInfo {
		return &debug.BuildInfo{Deps: []*debug.Module{{Path: "example.com/other", Version: "v9.9.9"}, forge}}
	}

	assert.Equal(t, "v0.60.0", versionOfForgeIn(builtWith(&debug.Module{Path: forgeModule, Version: "v0.60.0"}), "v0.1.0"))
	assert.Equal(t, "dev", versionOfForgeIn(builtWith(&debug.Module{Path: forgeModule, Version: "(devel)"}), "v0.1.0"))
	assert.Equal(t, "dev", versionOfForgeIn(builtWith(&debug.Module{Path: forgeModule, Version: "v0.60.0", Replace: &debug.Module{Path: "../forge", Version: "(devel)"}}), "v0.1.0"))
	assert.Equal(t, "v0.54.0", versionOfForgeIn(&debug.BuildInfo{Main: debug.Module{Path: forgeModule}}, "v0.54.0"))
	assert.Equal(t, "v0.54.0", versionOfForgeIn(nil, "v0.54.0"))
}
