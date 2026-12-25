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
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

func NameOfPort(addrEnv, port string) string {
	return addrEnv + "_" + strings.ToUpper(port)
}

func (s Service) Provides(place string, exports []string) []forge.ProvidedName {
	names := []forge.ProvidedName{}

	if s.Ready.Kind == ReadyStdout {
		names = append(names, forge.ProvidedName{Name: s.AddrEnv, Kind: forge.ProvidedAddress, Field: place + ".addrEnv"})
	}

	for i, port := range s.Ports {
		names = append(names, forge.ProvidedName{Name: NameOfPort(s.AddrEnv, port), Kind: forge.ProvidedAddress, Field: fmt.Sprintf("%s.ports[%d]", place, i)})
	}

	for i, export := range exports {
		names = append(names, forge.ProvidedName{Name: export, Kind: forge.ProvidedSecret, Field: fmt.Sprintf("%s.after[%d].export", place, i)})
	}

	return names
}

func (s Started) Addresses(addrEnv string) (map[string]string, error) {
	addresses := PortAddresses(addrEnv, s.Allocated)

	for _, suffix := range slices.Sorted(maps.Keys(s.Discovered)) {
		_, isNamed := addresses[NameOfPort(addrEnv, suffix)]
		if suffix != "" && !isNamed {
			return nil, fmt.Errorf("the service %q printed %s_%s, and its key ports does not name this port, add %s to ports", s.Name, listeningKeyword, suffix, strings.ToLower(suffix))
		}
	}

	maps.Copy(addresses, Addresses(addrEnv, s.Discovered))

	return addresses, nil
}
