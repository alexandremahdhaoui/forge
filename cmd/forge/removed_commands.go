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

import "fmt"

var archivedProjectOfRemovedCommand = map[string]string{
	"ws":        "forge-station",
	"workspace": "forge-station",
	"ui":        "forge-ui",
}

func refuseRemovedCommand(verb string) error {
	project, removed := archivedProjectOfRemovedCommand[verb]
	if !removed {
		return nil
	}

	return fmt.Errorf("forge no longer has the command %s, because its project %s is archived", verb, project)
}
