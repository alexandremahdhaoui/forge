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
	"errors"
	"fmt"
)

type removedKey struct {
	list, key, repair string
}

var removedKeys = []removedKey{
	{key: "cu", repair: "delete it, forge has no command cu any more"},
	{list: "build", key: "context", repair: "delete this line and build the artifact in the repository that holds its source"},
	{list: "test", key: "envPropagation", repair: "move it below spec of the item that sets the variables in engines[].testenv[]"},
	{list: "engines", key: "testRunner", repair: "delete this alias and write its engine and its spec into the test stage as runner and spec"},
	{list: "run", key: "engine", repair: "delete this line, forge starts spec.command itself"},
}

func refuseRemovedKeys(rawSpec map[string]interface{}) error {
	var refusals []error

	for _, removed := range removedKeys {
		if _, present := rawSpec[removed.key]; present && removed.list == "" {
			refusals = append(refusals, fmt.Errorf("%s: is no longer a key of forge.yaml, %s", removed.key, removed.repair))
		}

		entries, _ := rawSpec[removed.list].([]interface{})

		for i, entry := range entries {
			fields, _ := entry.(map[string]interface{})
			if _, present := fields[removed.key]; present {
				refusals = append(refusals, fmt.Errorf("%s[%d].%s: is no longer a key of forge.yaml, %s",
					removed.list, i, removed.key, removed.repair))
			}
		}
	}

	return errors.Join(refusals...)
}
