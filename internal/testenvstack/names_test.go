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

package testenvstack

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func TestAServiceNamesEachVariableBeforeItsStart(t *testing.T) {
	printed := Service{AddrEnv: "SHOP", Ready: Ready{Kind: ReadyStdout}, Ports: []string{"udp"}}
	require.Equal(t, []forge.ProvidedName{
		{Name: "SHOP", Kind: forge.ProvidedAddress, Field: "services[0].addrEnv"},
		{Name: "SHOP_UDP", Kind: forge.ProvidedAddress, Field: "services[0].ports[0]"},
		{Name: "TOKEN", Kind: forge.ProvidedSecret, Field: "services[0].after[0].export"},
	}, printed.Provides("services[0]", []string{"TOKEN"}))

	bound := Service{AddrEnv: "SHOP", Ready: Ready{Kind: ReadyTCP, Port: "http"}, Ports: []string{"http"}}
	require.Equal(t, []forge.ProvidedName{
		{Name: "SHOP_HTTP", Kind: forge.ProvidedAddress, Field: "services[1].ports[0]"},
	}, bound.Provides("services[1]", nil))
}

func TestAPrintedPortNeedsItsNameInTheKeyPorts(t *testing.T) {
	started := Started{Name: "shop", Discovered: map[string]int{"": 1, "UDP": 2}}

	_, err := started.Addresses("SHOP")
	require.EqualError(t, err, `the service "shop" printed LISTENING_UDP, and its key ports does not name this port, add udp to ports`)

	started.Allocated = map[string]int{"udp": 3, "http": 4}
	addresses, err := started.Addresses("SHOP")
	require.NoError(t, err)
	require.Equal(t, map[string]string{"SHOP": "http://127.0.0.1:1", "SHOP_UDP": "127.0.0.1:2", "SHOP_HTTP": "127.0.0.1:4"}, addresses)
}
