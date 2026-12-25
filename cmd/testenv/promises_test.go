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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

const shopThenBrowser = `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://shop
        spec:
          port: '{{ allocateOpenPort "127.0.0.1" "shop-port" }}'
      - engine: forge://browser
        spec:
          address: "{{.Env.SHOP_ADDR}} {{.Env.PORTALLOC_SHOP_PORT}}"
test:
  - name: integration
    runner: forge://e2e
    testenv: alias://setup
    spec:
      cases: cases.yaml
`

func provides(names ...string) map[string]any {
	listed := []any{}
	for _, name := range names {
		listed = append(listed, map[string]any{"name": name, "kind": "address"})
	}

	return map[string]any{"valid": true, "provides": listed}
}

func returns(names ...string) map[string]any {
	env := map[string]any{}
	for _, name := range names {
		env[name] = "value of " + name
	}

	return map[string]any{"env": env}
}

func answersOfTheShop() map[engineCall]any {
	return map[engineCall]any{
		{"forge://shop", "config-validate"}:    provides("SHOP_ADDR"),
		{"forge://shop", "create"}:             returns("SHOP_ADDR"),
		{"forge://browser", "config-validate"}: provides("BROWSER_ADDR"),
		{"forge://browser", "create"}:          returns("BROWSER_ADDR"),
	}
}

func TestTheRunnerSeesEachPromisedNameBeforeAnythingStarts(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	projectOf(t, shopThenBrowser)

	answers := answersOfTheShop()
	answers[engineCall{"forge://e2e", "config-validate"}] = map[string]any{
		"valid":  false,
		"errors": []any{map[string]any{"field": "cases.yaml:4", "message": "SHOP_ADR is no name of the environment"}},
	}

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.EqualError(t, err, "the spec of the stage integration for forge://e2e is wrong, so nothing was created: cases.yaml:4: SHOP_ADR is no name of the environment")
	assert.Equal(t, []any{
		map[string]any{"name": "PORTALLOC_SHOP_PORT", "kind": "text"},
		map[string]any{"name": "SHOP_ADDR", "kind": "address"},
		map[string]any{"name": "BROWSER_ADDR", "kind": "address"},
	}, inputs[engineCall{"forge://e2e", "config-validate"}]["provides"])
	assert.Equal(t, map[string]any{"cases": "cases.yaml"}, inputs[engineCall{"forge://e2e", "config-validate"}]["spec"])
	assert.NotContains(t, inputs, engineCall{"forge://shop", "create"})
	assert.NoFileExists(t, "artifact-store.yaml")
}

func TestAnEnvironmentKeepsTheNamesAndTheKindsOfItsVariables(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	projectOf(t, shopThenBrowser)

	_, err := recordedInputs{}.commands(t, answersOfTheShop()).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)

	env := singleRecordedEnvironment(t, "artifact-store.yaml")
	assert.Equal(t, []forge.ProvidedName{
		{Name: "PORTALLOC_SHOP_PORT", Kind: "text"},
		{Name: "SHOP_ADDR", Kind: "address"},
		{Name: "BROWSER_ADDR", Kind: "address"},
	}, env.Provides)
	assert.Equal(t, "value of SHOP_ADDR", env.Env["SHOP_ADDR"])
}

func TestAWrongNameInAnEnvironmentCreatesNothing(t *testing.T) {
	for name, test := range map[string]struct {
		engine string
		answer map[string]any
		want   string
	}{
		"a template with a name that nobody provides": {"forge://shop", provides("SHOP"), "the spec of forge://browser is wrong, so nothing was created: template expansion failed: variable 'SHOP_ADDR' not found"},
		"two engines with one name":                   {"forge://browser", provides("SHOP_ADDR"), "forge://shop and forge://browser both provide SHOP_ADDR, change the name in one of the two entries"},
		"a name that is no variable":                  {"forge://browser", provides("BROWSER-ADDR"), `reading the names of forge://browser: "BROWSER-ADDR" is no name of an environment variable`},
	} {
		t.Run(name, func(t *testing.T) {
			projectOf(t, shopThenBrowser)

			answers := answersOfTheShop()
			answers[engineCall{test.engine, "config-validate"}] = test.answer

			inputs := recordedInputs{}
			_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
			require.ErrorContains(t, err, test.want)
			assert.NotContains(t, inputs, engineCall{"forge://shop", "create"})
			assert.NotContains(t, inputs, engineCall{"forge://e2e", "config-validate"})
		})
	}
}

func TestAnEngineThatBreaksItsPromiseEndsTheEnvironment(t *testing.T) {
	for want, returned := range map[string]map[string]any{
		"forge://browser returned the variable BROWSER_PORT and did not name it before the start": returns("BROWSER_ADDR", "BROWSER_PORT"),
		"forge://browser promised the variable BROWSER_ADDR and did not return it":                returns(),
	} {
		t.Run(want, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			projectOf(t, shopThenBrowser)

			answers := answersOfTheShop()
			answers[engineCall{"forge://browser", "create"}] = returned

			inputs := recordedInputs{}
			_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
			require.ErrorContains(t, err, want)
			assert.Contains(t, inputs, engineCall{"forge://browser", "delete"})
			assert.Contains(t, inputs, engineCall{"forge://shop", "delete"})
		})
	}
}

func TestAnEngineThatNamesNothingStopsOnlyTheChecksOfTheNames(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	projectOf(t, shopThenBrowser)

	answers := answersOfTheShop()
	answers[engineCall{"forge://shop", "config-validate"}] = map[string]any{"valid": true}

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Contains(t, inputs, engineCall{"forge://browser", "create"})
	assert.NotContains(t, inputs, engineCall{"forge://e2e", "config-validate"})
}

func TestAFilterOfTheChainTakesAwayTheNameOfAnEngine(t *testing.T) {
	projectOf(t, `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://shop
        spec:
          envPropagation:
            blacklist:
              - SHOP_ADDR
      - engine: forge://browser
test:
  - name: integration
    runner: forge://e2e
    testenv: alias://setup
`)

	answers := answersOfTheShop()
	answers[engineCall{"forge://browser", "config-validate"}] = provides("SHOP_ADDR")
	answers[engineCall{"forge://browser", "create"}] = returns("SHOP_ADDR")

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Equal(t, provides("SHOP_ADDR")["provides"], inputs[engineCall{"forge://e2e", "config-validate"}]["provides"])
	assert.Equal(t, []forge.ProvidedName{{Name: "SHOP_ADDR", Kind: "address"}}, singleRecordedEnvironment(t, "artifact-store.yaml").Provides)
}

func TestAnEngineWithoutAnAliasGivesItsVariablesToTheEnvironment(t *testing.T) {
	projectOf(t, "name: test-project\nartifactStorePath: artifact-store.yaml\ntest:\n  - name: integration\n    runner: forge://e2e\n    testenv: forge://shop\n")

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answersOfTheShop()).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"SHOP_ADDR": "value of SHOP_ADDR"}, singleRecordedEnvironment(t, "artifact-store.yaml").Env)
	assert.Contains(t, inputs, engineCall{"forge://e2e", "config-validate"})
}

const enginesWithNamesFromATemplate = `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://shop
      - engine: forge://browser
        spec:
          name: "{{.Env.SHOP_ADDR}}"
      - engine: forge://mail
        spec:
          name: "{{.Env.SHOP_ADDR}}"
test:
  - name: integration
    runner: forge://e2e
    testenv: alias://setup
`

func answersWithNamesFromTheSpec(mail string) map[engineCall]any {
	named := func(prefix string, answer func(...string) map[string]any) func(map[string]any) any {
		return func(inputs map[string]any) any {
			name, _ := inputs["spec"].(map[string]any)["name"].(string)

			return answer(prefix + "_" + name + "_ADDR")
		}
	}

	return map[engineCall]any{
		{"forge://shop", "config-validate"}:    provides("SHOP_ADDR"),
		{"forge://shop", "create"}:             map[string]any{"env": map[string]any{"SHOP_ADDR": "RED"}},
		{"forge://browser", "config-validate"}: named("BROWSER", provides),
		{"forge://browser", "create"}:          named("BROWSER", returns),
		{"forge://mail", "config-validate"}:    named(mail, provides),
		{"forge://mail", "create"}:             named(mail, returns),
	}
}

func TestANameThatFollowsAValueIsCheckedWithTheRealValue(t *testing.T) {
	projectOf(t, enginesWithNamesFromATemplate)

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answersWithNamesFromTheSpec("MAIL")).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.NotContains(t, inputs, engineCall{"forge://e2e", "config-validate"})
	assert.Equal(t, []forge.ProvidedName{
		{Name: "SHOP_ADDR", Kind: "address"},
		{Name: "BROWSER_RED_ADDR", Kind: "address"},
		{Name: "MAIL_RED_ADDR", Kind: "address"},
	}, singleRecordedEnvironment(t, "artifact-store.yaml").Provides)
}

func TestTwoEnginesWithOneNameFromATemplateEndTheEnvironmentBeforeTheSecondStarts(t *testing.T) {
	projectOf(t, enginesWithNamesFromATemplate)

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answersWithNamesFromTheSpec("BROWSER")).cmdCreate(t.Context(), "integration")
	require.ErrorContains(t, err, "forge://browser and forge://mail both provide BROWSER_RED_ADDR, change the name in one of the two entries")
	assert.NotContains(t, inputs, engineCall{"forge://mail", "create"})
	assert.Contains(t, inputs, engineCall{"forge://browser", "delete"})
}

func TestAnEngineWithoutNamesStopsTheChecksOfTheLaterNames(t *testing.T) {
	refused := map[string]any{"valid": false, "errors": []any{map[string]any{"field": "port", "message": "1 is too small"}}}

	for name, answer := range map[string]any{
		"the engine does not know the check":           errors.New("unknown tool config-validate"),
		"the engine refuses the value of the template": refused,
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			projectOf(t, shopThenBrowser)

			answers := answersOfTheShop()
			answers[engineCall{"forge://shop", "config-validate"}] = answer

			inputs := recordedInputs{}
			_, err := inputs.commands(t, answers).cmdCreate(t.Context(), "integration")
			require.NoError(t, err)
			assert.NotContains(t, inputs, engineCall{"forge://e2e", "config-validate"})
		})
	}
}

func TestTheCheckLeavesATemplateToTheEngineThatDefersIt(t *testing.T) {
	projectOf(t, `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://shop
        deferTemplates: true
        spec:
          address: "{{.Env.OWN_NAME}}"
test:
  - name: integration
    runner: forge://e2e
    testenv: alias://setup
`)

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answersOfTheShop()).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"address": "{{.Env.OWN_NAME}}"}, inputs[engineCall{"forge://shop", "config-validate"}]["spec"])
	assert.Contains(t, inputs, engineCall{"forge://e2e", "config-validate"})
}

func TestARunnerBehindAnAliasOfTheRegistryIsChecked(t *testing.T) {
	projectOf(t, `name: test-project
artifactStorePath: artifact-store.yaml
engines:
  - alias: setup
    type: testenv
    testenv:
      - engine: forge://shop
  - alias: cases
    engine: forge://e2e
test:
  - name: integration
    runner: alias://cases
    testenv: alias://setup
`)

	inputs := recordedInputs{}
	_, err := inputs.commands(t, answersOfTheShop()).cmdCreate(t.Context(), "integration")
	require.NoError(t, err)
	assert.Contains(t, inputs, engineCall{"forge://e2e", "config-validate"})
}
