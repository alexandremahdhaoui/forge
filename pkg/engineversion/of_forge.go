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

import "runtime/debug"

const (
	forgeModule   = "github.com/alexandremahdhaoui/forge"
	fromACheckout = "(devel)"
	unreleased    = "dev"
)

func OfForge(versionOfTheProgram string) string {
	program, _ := debug.ReadBuildInfo()

	return versionOfForgeIn(program, GetEffectiveVersion(versionOfTheProgram))
}

func versionOfForgeIn(program *debug.BuildInfo, versionOfTheProgram string) string {
	if program == nil {
		return versionOfTheProgram
	}

	for _, module := range program.Deps {
		if module.Path != forgeModule {
			continue
		}

		if module.Replace != nil {
			module = module.Replace
		}

		if module.Version == "" || module.Version == fromACheckout {
			return unreleased
		}

		return module.Version
	}

	return versionOfTheProgram
}
