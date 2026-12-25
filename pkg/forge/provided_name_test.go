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

package forge_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestAProvidedNameIsAVariableWithAKnownKind(t *testing.T) {
	require.NoError(t, forge.ProvidedName{Name: "SHOP_ADDR", Kind: forge.ProvidedAddress}.Check())
	require.EqualError(t, forge.ProvidedName{Name: "SHOP-ADDR", Kind: forge.ProvidedAddress}.Check(), `"SHOP-ADDR" is no name of an environment variable`)
	require.EqualError(t, forge.ProvidedName{Name: "SHOP_ADDR", Kind: "url"}.Check(), `SHOP_ADDR has the kind "url", the kinds are address, file, machine, secret, text`)
}

func TestAFilterOfTheChainLetsOnlyItsNamesPass(t *testing.T) {
	var none *forge.EnvPropagation

	for name, test := range map[string]struct {
		filter *forge.EnvPropagation
		passes bool
	}{
		"no filter":              {none, true},
		"an empty filter":        {&forge.EnvPropagation{}, true},
		"a closed filter":        {&forge.EnvPropagation{Disabled: true}, false},
		"the name is listed":     {&forge.EnvPropagation{Whitelist: []string{"A"}}, true},
		"another name is listed": {&forge.EnvPropagation{Whitelist: []string{"B"}}, false},
		"the name is excluded":   {&forge.EnvPropagation{Blacklist: []string{"A"}}, false},
		"another is excluded":    {&forge.EnvPropagation{Blacklist: []string{"B"}}, true},
	} {
		t.Run(name, func(t *testing.T) {
			require.Equal(t, test.passes, test.filter.Passes("A"))
		})
	}
}
