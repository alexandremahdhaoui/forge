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

package forge

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/documenttest"
)

const engineWithAFilter = head + `engines:
  - alias: a
    type: testenv
    testenv:
      - engine: forge://testenv-kind
        spec:
          setting: of the engine
          envPropagation:
`

func TestAWrongKeyInTheFilterOfTheVariablesIsRefusedWithItsPlace(t *testing.T) {
	for filter, refusal := range map[string]string{
		"            disabld: true\n":                                       `forge.yaml:11:13: the key "disabld" is unknown, the keys are blacklist, disabled, envs, priority, whitelist, write disabled`,
		"            disabled: 1\n":                                         `forge.yaml:11:23: the value 1 is no boolean`,
		"            priority: 100000\n":                                    `forge.yaml:11:23: `,
		"            envs:\n              HOME:\n                prio: 1\n": `forge.yaml:13:17: the key "prio" is unknown, the keys are priority`,
	} {
		require.Contains(t, refusalOf(t, engineWithAFilter+filter), refusal)
	}

	_, err := readText(t, engineWithAFilter+"            disabled: true\n            priority: 99999\n            envs:\n              HOME:\n                priority: 0\n")
	require.NoError(t, err)
}

func TestTheDocumentOfTheFilterAndTheGoTypeHaveTheSameKeys(t *testing.T) {
	documenttest.RequireAgreement(t, api.Forge, "EnvPropagation", reflect.TypeFor[EnvPropagation](), "json")
}
