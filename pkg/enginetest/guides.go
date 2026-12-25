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

package enginetest

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

var (
	yamlExample       = regexp.MustCompile("(?ms)^([ \t]*)```ya?ml\n(.*?)^[ \t]*```")
	addressOfAnEngine = regexp.MustCompile(`forge://[\w./@-]+`)
	keyOfTheTestenv   = regexp.MustCompile(`testenv\[\d+\]\.spec\.envPropagation$`)
	withoutGuides     = []string{".git", ".forge", "testdata", "build"}
	rulesOfAnExample  = []documenttypes.Rule{
		documenttypes.RuleSyntax, documenttypes.RuleUnknownKey, documenttypes.RuleDuplicateKey, documenttypes.RuleWrongType,
	}
)

func TestEveryGuide(t *testing.T, repoRoot string) (examples int) {
	t.Helper()

	homes := homesOfEngines(t, repoRoot)

	require.NoError(t, filepath.WalkDir(repoRoot, func(guide string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && slices.Contains(withoutGuides, entry.Name()):
			return filepath.SkipDir
		case entry.IsDir() || filepath.Ext(guide) != ".md":
			return nil
		}

		text, err := os.ReadFile(guide)
		if err != nil {
			return err
		}

		for _, example := range yamlExample.FindAllStringSubmatchIndex(string(text), -1) {
			line := strings.Count(string(text)[:example[0]], "\n") + 1
			indent, block := string(text)[example[2]:example[3]], string(text)[example[4]:example[5]]

			forgeYAML, isForgeYAML := completed(strings.ReplaceAll("\n"+block, "\n"+indent, "\n")[1:])
			if isForgeYAML {
				examples++
			}

			for _, mistake := range mistakesOfAnExample(block, forgeYAML, homes) {
				assert.Fail(t, "a guide shows what forge refuses", "%s:%d: %s", guide, line, mistake)
			}
		}

		return nil
	}))

	require.NotZero(t, examples, "no guide below %s shows an example of forge.yaml", repoRoot)

	return examples
}

type engineHome struct {
	module, directory string
}

func homesOfEngines(t *testing.T, repoRoot string) []engineHome {
	t.Helper()

	const forgeModule = "github.com/alexandremahdhaoui/forge"

	goMod, err := os.ReadFile(filepath.Join(repoRoot, "go.mod"))
	require.NoError(t, err)

	question := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", forgeModule)
	question.Dir = repoRoot

	forge, err := question.Output()
	require.NoError(t, err, "asking go for the directory of the module forge")

	return []engineHome{
		{module: modfile.ModulePath(goMod), directory: repoRoot},
		{module: forgeModule, directory: strings.TrimSpace(string(forge))},
	}
}

func mistakesOfAnExample(block, forgeYAML string, homes []engineHome) []string {
	var mistakes []string

	for _, address := range addressOfAnEngine.FindAllString(block, -1) {
		if _, _, err := engineresolver.ParseEngineURI(address, "v1.0.0"); errors.Is(err, engineresolver.ErrRemovedEngine) {
			mistakes = append(mistakes, err.Error())
		}
	}

	if forgeYAML == "" {
		return mistakes
	}

	source := documenttypes.Source{Text: forgeYAML, Document: documentcontroller.ReadDocument("forge.v1.yaml", api.Forge), Schema: "Spec"}
	documentOfTheEngine := func(address string) (*documenttypes.Document, error) { return documentIn(homes, address) }

	for _, finding := range documentcontroller.Check([]documenttypes.Source{source}, documentOfTheEngine) {
		if slices.Contains(rulesOfAnExample, finding.Rule) && !keyOfTheTestenv.MatchString(finding.Field) {
			mistakes = append(mistakes, finding.Field+": "+finding.Message)
		}
	}

	return mistakes
}

func documentIn(homes []engineHome, address string) (*documenttypes.Document, error) {
	engine, _, _ := strings.Cut(strings.TrimPrefix(address, "forge://"), "@")
	name := path.Base(engine)

	for _, home := range homes {
		if engine != name && engine != home.module+"/cmd/"+name {
			continue
		}

		schema := filepath.Join(home.directory, "cmd", name, "spec.openapi.yaml")

		text, err := os.ReadFile(schema)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		return documentcontroller.ReadDocument(schema, string(text)), err
	}

	return nil, fs.ErrNotExist
}

func completed(block string) (forgeYAML string, isForgeYAML bool) {
	var written yaml.Node
	if err := yaml.Unmarshal([]byte(block), &written); err != nil || len(written.Content) == 0 {
		if strings.Contains(block, "forge://") {
			return block, true
		}

		return "", false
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
