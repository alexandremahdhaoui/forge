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
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	ProvidedAddress = "address"
	ProvidedFile    = "file"
	ProvidedMachine = "machine"
	ProvidedSecret  = "secret"
	ProvidedText    = "text"
)

var (
	providedKinds = []string{ProvidedAddress, ProvidedFile, ProvidedMachine, ProvidedSecret, ProvidedText}

	nameOfAVariable = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

type ProvidedName struct {
	Name  string `json:"name" jsonschema:"Environment variable that the engine returns after its create"`
	Kind  string `json:"kind" jsonschema:"What the value is: address, file, machine, secret or text"`
	Field string `json:"field,omitempty" jsonschema:"Place in the spec of the engine that causes this variable"`
}

func (ep *EnvPropagation) Passes(name string) bool {
	switch {
	case ep == nil:
		return true
	case ep.Disabled || slices.Contains(ep.Blacklist, name):
		return false
	default:
		return len(ep.Whitelist) == 0 || slices.Contains(ep.Whitelist, name)
	}
}

func (p ProvidedName) Check() error {
	if !nameOfAVariable.MatchString(p.Name) {
		return fmt.Errorf("%q is no name of an environment variable", p.Name)
	}

	if !slices.Contains(providedKinds, p.Kind) {
		return fmt.Errorf("%s has the kind %q, the kinds are %s", p.Name, p.Kind, strings.Join(providedKinds, ", "))
	}

	return nil
}
