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

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

var (
	yamlExample       = regexp.MustCompile("(?ms)^([ \t]*)```ya?ml\n(.*?)^[ \t]*```")
	keyOfTheTestenv   = regexp.MustCompile(`testenv\[\d+\]\.spec\.envPropagation$`)
	addressOfAnEngine = regexp.MustCompile(`forge://[\w./@-]+`)
	rulesOfAnExample  = []documenttypes.Rule{
		documenttypes.RuleSyntax, documenttypes.RuleUnknownKey, documenttypes.RuleDuplicateKey, documenttypes.RuleWrongType,
	}
)

func TestForgeAcceptsEveryKeyThatAGuideShows(t *testing.T) {
	checked := 0

	require.NoError(t, filepath.WalkDir(filepath.Join("..", ".."), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == ".forge" || entry.Name() == "testdata" || entry.Name() == "build") {
			return filepath.SkipDir
		}

		if entry.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}

		text, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		for _, example := range yamlExample.FindAllStringSubmatchIndex(string(text), -1) {
			line := strings.Count(string(text)[:example[0]], "\n") + 1
			indent, block := string(text)[example[2]:example[3]], string(text)[example[4]:example[5]]

			for _, address := range addressOfAnEngine.FindAllString(block, -1) {
				if _, _, err := engineresolver.ParseEngineURI(address, "v1.0.0"); err != nil && strings.Contains(err.Error(), "forge no longer has the engine") {
					assert.Fail(t, "a guide names an engine that forge refuses", "%s:%d: %v", path, line, err)
				}
			}

			if forgeYAML, ok := completed(strings.ReplaceAll("\n"+block, "\n"+indent, "\n")[1:]); ok {
				checked++

				for _, finding := range keysThatForgeRefuses(forgeYAML) {
					assert.Fail(t, "a guide shows what forge refuses", "%s:%d: %s: %s", path, line, finding.Field, finding.Message)
				}
			}
		}

		return nil
	}))

	assert.Greater(t, checked, 50)
}

func TestTheCheckOfTheGuidesFindsAnUnknownKeyOfAnEngine(t *testing.T) {
	example, ok := completed("- name: a\n  src: .\n  engine: forge://go-build\n  spec:\n    planted: x\n")
	require.True(t, ok)
	assert.Len(t, keysThatForgeRefuses(example), 1)
}

func completed(block string) (string, bool) {
	var written yaml.Node
	if err := yaml.Unmarshal([]byte(block), &written); err != nil || len(written.Content) == 0 {
		return block, strings.Contains(block, "forge://")
	}

	top := written.Content[0]
	if top.Kind == yaml.SequenceNode && len(top.Content) > 0 {
		for key, list := range map[string]string{"runner": "test", "alias": "engines", "src": "build"} {
			if holds(top.Content[0], key) {
				return completed(list + ":\n" + block)
			}
		}
	}

	if !holds(top, "build") && !holds(top, "test") && !holds(top, "engines") && !holds(top, "run") {
		return "", false
	}

	for _, key := range []string{"name", "artifactStorePath"} {
		if !holds(top, key) {
			block += "\n" + key + ": example\n"
		}
	}

	return block, true
}

func holds(object *yaml.Node, key string) bool {
	for i := 0; object.Kind == yaml.MappingNode && i < len(object.Content); i += 2 {
		if object.Content[i].Value == key {
			return true
		}
	}

	return false
}

func keysThatForgeRefuses(forgeYAML string) []documenttypes.Finding {
	var refused []documenttypes.Finding

	source := documenttypes.Source{Text: forgeYAML, Document: documentcontroller.ReadDocument("forge.v1.yaml", api.Forge), Schema: "Spec"}
	for _, finding := range documentcontroller.Check([]documenttypes.Source{source}, documentOfTheEngine) {
		if slices.Contains(rulesOfAnExample, finding.Rule) && !keyOfTheTestenv.MatchString(finding.Field) {
			refused = append(refused, finding)
		}
	}

	return refused
}

func documentOfTheEngine(address string) (*documenttypes.Document, error) {
	path := filepath.Join("..", strings.TrimPrefix(address, "forge://"), "spec.openapi.yaml")

	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return documentcontroller.ReadDocument(path, string(text)), nil
}
