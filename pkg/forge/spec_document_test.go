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

package forge

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/documenttest"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
)

const head = "name: p\nartifactStorePath: store.yaml\n"

func readText(t *testing.T, text string) (Spec, error) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "forge.yaml")
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	return ReadSpecFromPath(path)
}

func refusalOf(t *testing.T, text string) string {
	t.Helper()

	_, err := readText(t, text)
	require.Error(t, err)

	return err.Error()
}

func TestTheDocumentOfForgeYamlAndTheGoTypesHaveTheSameKeys(t *testing.T) {
	documenttest.RequireAgreement(t, api.Forge, "Spec", reflect.TypeFor[Spec](), "json", "factory: only in the document")
}

func TestAnUnknownKeyIsRefusedAtEveryObjectOfForgeYaml(t *testing.T) {
	for name, text := range map[string]string{
		"file":          head + "planted: x\n",
		"build":         head + "build:\n  - name: a\n    src: .\n    engine: forge://go-build\n    planted: x\n",
		"test":          head + "test:\n  - name: a\n    runner: forge://go-test\n    planted: x\n",
		"run":           head + "run:\n  - name: a\n    src: .\n    factory: f\n    planted: x\n",
		"spec of a run": head + "run:\n  - name: a\n    src: .\n    factory: f\n    spec:\n      planted: x\n",
		"engine":        head + "engines:\n  - alias: a\n    engine: ./cmd/a\n    planted: x\n",
		"builder":       head + "engines:\n  - alias: a\n    type: builder\n    builder:\n      - engine: forge://go-build\n        planted: x\n",
		"testenv":       head + "engines:\n  - alias: a\n    type: testenv\n    testenv:\n      - engine: forge://testenv-kind\n        planted: x\n",
		"factory":       head + "factory:\n  planted: x\n",
	} {
		t.Run(name, func(t *testing.T) {
			require.Contains(t, refusalOf(t, text), `the key "planted" is unknown, the keys are `)
		})
	}
}

func TestEveryMistakeOfForgeYamlIsNamedWithItsPlace(t *testing.T) {
	_, err := readText(t, `artifactStorePath: ""
build:
  - name: a
    src: .
    engine: go-build
    platforms:
      - linux
test:
  - name: unit
    runner: forge://go-test
    needs:
      - b
    manual: yes
`)

	var refusal *documentcontroller.Refusal
	require.True(t, errors.As(err, &refusal))

	places := make([]string, len(refusal.Findings))
	for i, finding := range refusal.Findings {
		places[i] = finding.Field + " " + finding.Message
		require.Equal(t, "forge.yaml", filepath.Base(finding.Path))
	}

	require.ElementsMatch(t, []string{
		`name the key "name" is missing, add name`,
		`artifactStorePath the text has 0 characters, write at least 1 character`,
		`build[0].engine the value "go-build" does not match the pattern ://, write a text that matches the pattern`,
		`build[0].platforms[0] the value "linux" does not match the pattern ^[^/]+/[^/]+$, write a text that matches the pattern`,
		`test[0].needs[0] the artifact "b" is unknown, the artifacts are a`,
		`test[0].manual the value yes is no boolean, write true or false without quotes`,
	}, places)
	require.Contains(t, err.Error(), `forge.yaml:5:13: the value "go-build" does not match`)
}

func TestASettingThatWouldReachTheEngineWithAnotherMeaningIsRefused(t *testing.T) {
	for setting, repair := range map[string]string{
		"<<: *base":                      `forge.yaml:13:7: the key "<<" is unknown, no reader merges keys`,
		"mode: 0755":                     `forge.yaml:13:13: the value 0755 is 493 in YAML 1.1 and 755 in YAML 1.2, write 493 to keep the old meaning or "0755" for a text`,
		"cache: no":                      `forge.yaml:13:14: the value no is false in YAML 1.1`,
		"x:\n        ? - a\n        : c": `forge.yaml:14:13: the value is no string`,
	} {
		text := head + `build:
  - name: a
    src: .
    engine: forge://a
    spec: &base
      a: 1
  - name: b
    src: .
    engine: forge://a
    spec:
      ` + setting + "\n"
		require.Contains(t, refusalOf(t, text), repair)
	}
}

func TestTheSettingsOfAnEngineReachTheSpecWithEveryKey(t *testing.T) {
	spec, err := readText(t, head+`build:
  - name: a
    src: .
    engine: alias://both
    spec:
      cu: 1
      context: ./b
engines:
  - alias: both
    type: builder
    builder:
      - engine: forge://go-build
        spec:
          tags:
            - x
          env:
            A: b
      - engine: forge://generic-builder
  - alias: stack
    type: testenv
    testenv:
      - engine: forge://testenv-kind
        deferTemplates: true
        spec:
          waitTimeout: 5
`)

	require.NoError(t, err)
	require.Equal(t, map[string]any{"cu": 1.0, "context": "./b"}, spec.Build[0].Spec)
	require.Equal(t, map[string]any{"tags": []any{"x"}, "env": map[string]any{"A": "b"}}, spec.Engines[0].Builder[0].Spec)
	require.True(t, spec.Engines[1].Testenv[0].DeferTemplates)
	require.Equal(t, map[string]any{"waitTimeout": 5.0}, spec.Engines[1].Testenv[0].Spec)
}

func TestARemovedKeyIsNamedWithItsRepair(t *testing.T) {
	for text, repair := range map[string]string{
		"cu:\n  compoURL: x\n":              `the key "cu" is unknown, .*\. forge\.yaml lost this key, delete the key, forge has no command cu`,
		"kindenv:\n  namespace: x\n":        `the key "kindenv" is unknown, .*\. forge\.yaml lost this key, write the settings into spec of testenv-kind below engines\[\]\.testenv\[\]`,
		"localContainerRegistry:\n  x: y\n": `forge\.yaml lost this key, write the settings into spec of testenv-lcr below engines\[\]\.testenv\[\]`,
		"generateOpenAPI:\n  x: y\n":        `forge\.yaml lost this key, follow docs/migration-go-gen-openapi\.md`,
		"build:\n  - name: a\n    src: .\n    engine: forge://go-build\n    context: ../b\n":                                           `forge\.yaml:7:5:.*\. forge\.yaml lost this key, build the artifact in the repository that holds its source`,
		"test:\n  - name: a\n    runner: forge://go-test\n    envPropagation:\n      disabled: true\n":                                 `forge\.yaml lost this key, write the filter into spec of the item below engines\[\]\.testenv\[\]`,
		"run:\n  - name: a\n    src: .\n    factory: f\n  - name: b\n    src: .\n    factory: f\n    engine: forge://generic-runner\n": `forge\.yaml:10:5: .*\. forge\.yaml lost this key, delete the key, forge starts spec\.command itself`,
		"engines:\n  - alias: a\n    type: test-runner\n    testRunner:\n      - engine: forge://go-test\n":                            `forge\.yaml lost this key, delete the alias and write its engine and its spec into the test stage`,
		"engines:\n  - alias: a\n    type: dependency-detector\n    dependencyDetector:\n      - engine: forge://x\n":                  `forge\.yaml lost this key, delete the alias, no program uses it`,
		"build:\n  - name: a\n    src: .\n    engine: forge://go-build\n    depends:\n      - b\n":                                     `forge\.yaml:7:5:.*\. forge\.yaml lost this key, delete the key, forge builds the artifacts in the order of the list`,
	} {
		require.Regexp(t, repair, refusalOf(t, head+text))
	}
}

func TestAnEntryOfEnginesNamesOneEngineOrOneGroup(t *testing.T) {
	for _, target := range []string{"./cmd/mine", "../tools/cmd/mine", "/abs/cmd/mine", "forge://example.invalid/tools/cmd/mine@v1.0.0"} {
		spec, err := readText(t, head+"engines:\n  - alias: mine\n    engine: "+target+"\n")
		require.NoError(t, err, target)
		require.Equal(t, map[string]string{"mine": target}, spec.Registry())
	}

	for entry, reason := range map[string]string{
		"":                    "type is required",
		"    engine: cmd/a\n": "does not match the pattern",
		"    engine: ./cmd/a\n    type: builder\n":                                "names an engine",
		"    type: builder\n":                                                     "type=builder requires at least one builder",
		"    type: testenv\n    testenv: []\n":                                    "type=testenv requires at least one testenv",
		"    type: builder\n    testenv:\n      - engine: forge://testenv-kind\n": "type=builder but contains testenv",
		"    type: testenv\n    builder:\n      - engine: forge://go-build\n":     "type=testenv but contains builder",
	} {
		require.Contains(t, refusalOf(t, head+"engines:\n  - alias: a\n"+entry), reason, entry)
	}
}

func TestAnEmptyFileLacksEveryRequiredKey(t *testing.T) {
	message := refusalOf(t, "")

	require.Contains(t, message, `forge.yaml:1:1: the key "artifactStorePath" is missing`)
	require.Contains(t, message, `forge.yaml:1:1: the key "name" is missing`)
}

func TestAnAddressOfAnEngineThatHoldsALoginIsRefusedWithoutTheLogin(t *testing.T) {
	const login = "forge://user:SECRET@evil.com/a/b"

	for place, text := range map[string]string{
		"build[0].engine":              "build:\n  - name: a\n    src: .\n    engine: https://user:SECRET@evil.com/a/b\n",
		"test[0].runner":               "test:\n  - name: a\n    runner: " + login + "\n",
		"test[0].testenv":              "test:\n  - name: a\n    runner: forge://go-test\n    testenv: " + login + "\n",
		"engines[0].engine":            "engines:\n  - alias: a\n    engine: " + login + "\n",
		"engines[0].builder[0].engine": "engines:\n  - alias: a\n    type: builder\n    builder:\n      - engine: " + login + "\n",
		"engines[0].testenv[0].engine": "engines:\n  - alias: a\n    type: testenv\n    testenv:\n      - engine: " + login + "\n",
	} {
		refusal := refusalOf(t, head+text)
		require.Contains(t, refusal, place+": the address ", place)
		require.Contains(t, refusal, "://evil.com/a/b holds a login, a query, a fragment or a wrong host", place)
		require.NotContains(t, refusal, "SECRET", place)
	}

	for _, address := range []string{"forge://SECRET@evil.com/a/b", "forge://user%3ASECRET@evil.com/a/b", "forge://evil.com/a/b?token=SECRET"} {
		refusal := refusalOf(t, head+"build:\n  - name: a\n    src: .\n    engine: "+address+"\n")
		require.Contains(t, refusal, "build[0].engine: the address forge://evil.com/a/b holds a login")
		require.NotContains(t, refusal, "SECRET")
	}
}

func TestTheAddressOfADependencyDetectorHoldsNoLogin(t *testing.T) {
	_, err := ParseDependsOn(map[string]any{"dependsOn": []any{map[string]any{"engine": "forge://SECRET@evil.com/a/b"}}})
	require.ErrorContains(t, err, "dependsOn[0].engine: the address forge://evil.com/a/b holds a login")
}

func TestAnAddressWithAPortAndAVersionHoldsNoLogin(t *testing.T) {
	for _, address := range []string{"forge://git.example.com:8443/a/b/cmd/x@v1.0.0", "forge://go-build@v1.0.0"} {
		_, err := readText(t, head+"build:\n  - name: a\n    src: .\n    engine: "+address+"\n")
		require.NoError(t, err, address)
	}
}
