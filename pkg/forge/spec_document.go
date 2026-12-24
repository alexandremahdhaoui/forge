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
	"os"
	"sync"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

var repairsOfRemovedKeys = map[string]string{
	"cu":                           "delete the key, forge has no command cu",
	"generateOpenAPI":              "follow docs/migration-go-gen-openapi.md",
	"kindenv":                      "write the settings into spec of testenv-kind below engines[].testenv[]",
	"localContainerRegistry":       "write the settings into spec of testenv-lcr below engines[].testenv[]",
	"build[].context":              "build the artifact in the repository that holds its source",
	"test[].envPropagation":        "write the filter into spec of the item below engines[].testenv[] that sets the variables",
	"engines[].testRunner":         "delete the alias and write its engine and its spec into the test stage as runner and spec",
	"engines[].dependencyDetector": "delete the alias, no program uses it",
	"run[].engine":                 "delete the key, forge starts spec.command itself",
}

var document = sync.OnceValue(func() *documenttypes.Document {
	return documentcontroller.ReadDocument("forge.v1.yaml", api.Forge)
})

func RefuseSettings(path string, documents documentcontroller.Documents) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}

	return refuseText(path, string(content), documents)
}

func refuseText(path, text string, documents documentcontroller.Documents) error {
	return documentcontroller.RefuseFile(
		documenttypes.Source{Path: path, Text: text, Document: document(), Schema: "Spec"}, repairsOfRemovedKeys, documents)
}
