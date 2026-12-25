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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"text/template"

	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/templateutil"
)

type promise struct {
	engine string
	names  []forge.ProvidedName
	known  bool
}

type promisedNames struct {
	owners   map[string]string
	provided []forge.ProvidedName
	complete bool
}

func (c *testenvCommands) promisesOf(ctx context.Context, config forge.Spec, stage forge.TestSpec) ([]promise, error) {
	current, err := workdir.Current()
	if err != nil {
		return nil, err
	}

	subengines := extractSubenginesFromForgeSpec(&config, stage.Name)
	if strings.HasPrefix(stage.Testenv, "forge://") {
		subengines = []forge.TestenvEngineSpec{{Engine: stage.Testenv}}
	}

	promises := make([]promise, 0, len(subengines))
	names := &promisedNames{owners: map[string]string{}, complete: true}
	refusals := []error{}

	for _, subengine := range subengines {
		one, err := c.promiseOf(ctx, subengine, names, checkOfAnEngine(&config, stage.Name, current.Path()))
		if err != nil {
			refusals = append(refusals, err)
		}

		promises = append(promises, one)
	}

	if len(subengines) > 0 && len(refusals) == 0 {
		refusals = append(refusals, c.refuseTheRunner(ctx, config, stage, names, current.Path()))
	}

	return promises, errors.Join(refusals...)
}

type checkOfASpec func(spec map[string]any) mcptypes.ConfigValidateInput

func checkOfAnEngine(config *forge.Spec, stage, rootDir string) checkOfASpec {
	return func(spec map[string]any) mcptypes.ConfigValidateInput {
		return mcptypes.ConfigValidateInput{
			Spec:            specOfTheEngine(spec),
			ForgeSpec:       config,
			SpecType:        "testenv-subengine",
			SpecName:        stage,
			DirectoryParams: &mcptypes.DirectoryParams{RootDir: rootDir},
		}
	}
}

func (c *testenvCommands) promiseOf(ctx context.Context, subengine forge.TestenvEngineSpec, names *promisedNames, check checkOfASpec) (promise, error) {
	one := promise{engine: subengine.Engine}

	propagation, err := propagationOf(subengine)
	if err != nil {
		return one, err
	}

	spec, isTemplate, err := names.expanded(subengine, "1")
	if err != nil {
		return one, fmt.Errorf("the spec of %s is wrong, so nothing was created: %w", subengine.Engine, err)
	}

	output, err := c.askForTheCheck(ctx, subengine.Engine, check(spec))
	if output == nil || err != nil {
		names.complete = false

		return one, err
	}

	if len(output.Errors) > 0 {
		names.complete = false

		if isTemplate {
			return one, nil
		}

		return one, mistakesOf(output, "the spec of "+subengine.Engine)
	}

	if output.Provides == nil {
		fmt.Fprintf(os.Stderr, "%s does not say which variables it provides, so forge checks no name of this environment before the start\n", subengine.Engine)

		names.complete = false

		return one, nil
	}

	if isTemplate && !subengine.DeferTemplates {
		followsAValue, err := c.namesFollowAValue(ctx, subengine, names, check, output.Provides)
		if err != nil {
			return one, err
		}

		if followsAValue {
			fmt.Fprintf(os.Stderr, "%s names its variables with the value of a template, so forge checks these names directly before the start of the engine\n", subengine.Engine)

			names.complete = false

			return one, nil
		}
	}

	one.names, one.known = output.Provides, true

	return one, names.add(one, propagation)
}

func (c *testenvCommands) namesFollowAValue(ctx context.Context, subengine forge.TestenvEngineSpec, names *promisedNames, check checkOfASpec, first []forge.ProvidedName) (bool, error) {
	if !names.complete {
		return true, nil
	}

	spec, _, err := names.expanded(subengine, "2")
	if err != nil {
		return false, fmt.Errorf("the spec of %s is wrong, so nothing was created: %w", subengine.Engine, err)
	}

	output, err := c.askForTheCheck(ctx, subengine.Engine, check(spec))

	return output == nil || !slices.Equal(first, output.Provides), err
}

func (c *testenvCommands) promiseBeforeTheStart(ctx context.Context, subengine forge.TestenvEngineSpec, spec map[string]any, promises []promise, index int, check checkOfASpec) (promise, error) {
	if index >= len(promises) {
		return promise{engine: subengine.Engine}, nil
	}

	isTemplate, err := holdsATemplate(subengine.Spec)
	if err != nil || !isTemplate || subengine.DeferTemplates {
		return promises[index], err
	}

	output, err := c.askForTheCheck(ctx, subengine.Engine, check(spec))
	if output == nil || err != nil {
		return promise{engine: subengine.Engine}, err
	}

	return promise{engine: subengine.Engine, names: output.Provides, known: output.Provides != nil}, nil
}

func holdsATemplate(spec map[string]any) (bool, error) {
	written, err := json.Marshal(spec)
	if err != nil {
		return false, fmt.Errorf("reading the spec: %w", err)
	}

	return strings.Contains(string(written), "{{"), nil
}

func propagationOf(subengine forge.TestenvEngineSpec) (*forge.EnvPropagation, error) {
	written, exists := subengine.Spec[keyOfTestenv]
	if !exists {
		return nil, nil
	}

	propagation, err := extractEnvPropagation(written)
	if err != nil {
		return nil, fmt.Errorf("failed to parse envPropagation for %s: %w", subengine.Engine, err)
	}

	if err := propagation.Validate(); err != nil {
		return nil, fmt.Errorf("invalid envPropagation for %s: %w", subengine.Engine, err)
	}

	return propagation, nil
}

func (c *testenvCommands) askForTheCheck(ctx context.Context, engine string, input mcptypes.ConfigValidateInput) (*mcptypes.ConfigValidateOutput, error) {
	answer, err := c.callEngine(ctx, engine, "config-validate", configValidateInputToParams(input))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s checks its spec only during its work: %v\n", engine, err)

		return nil, nil
	}

	output, err := parseConfigValidateOutput(answer)
	if err != nil {
		return nil, fmt.Errorf("reading the check of %s: %w", engine, err)
	}

	return output, nil
}

func mistakesOf(output *mcptypes.ConfigValidateOutput, what string) error {
	refusals := []error{}
	for _, mistake := range output.Errors {
		refusals = append(refusals, fmt.Errorf("%s is wrong, so nothing was created: %s: %s", what, mistake.Field, mistake.Message))
	}

	return errors.Join(refusals...)
}

func (n *promisedNames) expanded(subengine forge.TestenvEngineSpec, placeholder string) (map[string]any, bool, error) {
	isTemplate, err := holdsATemplate(subengine.Spec)
	if err != nil || !isTemplate {
		return subengine.Spec, false, err
	}

	if subengine.DeferTemplates || !n.complete {
		return subengine.Spec, true, nil
	}

	values := map[string]string{}
	for name := range n.owners {
		values[name] = placeholder
	}

	spec, err := templateutil.ExpandTemplates(subengine.Spec, values, templateutil.WithFuncMap(template.FuncMap{
		"allocateOpenPort": func(args ...any) (string, error) {
			if len(args) < 2 {
				return "", fmt.Errorf("allocateOpenPort requires at least 2 args (addr, id), got %d", len(args))
			}

			n.addPort(NormalizePortAllocEnvKey(fmt.Sprint(args[1])))

			return placeholder, nil
		},
	}))

	return spec, true, err
}

func (n *promisedNames) addPort(name string) {
	if _, isKnown := n.owners[name]; isKnown {
		return
	}

	n.owners[name] = "allocateOpenPort"
	n.provided = append(n.provided, allocatedPort(name))
}

func allocatedPort(name string) forge.ProvidedName {
	return forge.ProvidedName{Name: name, Kind: forge.ProvidedText}
}

func (n *promisedNames) add(one promise, propagation *forge.EnvPropagation) error {
	refusals := []error{}

	for _, provided := range one.names {
		if err := provided.Check(); err != nil {
			refusals = append(refusals, fmt.Errorf("reading the names of %s: %w", one.engine, err))
		}
	}

	for _, provided := range one.passing(propagation) {
		if owner, isTaken := n.owners[provided.Name]; isTaken {
			refusals = append(refusals, fmt.Errorf("%s and %s both provide %s, change the name in one of the two entries", owner, one.engine, provided.Name))
			continue
		}

		n.owners[provided.Name] = one.engine
		n.provided = append(n.provided, provided)
	}

	return errors.Join(refusals...)
}

func (c *testenvCommands) refuseTheRunner(ctx context.Context, config forge.Spec, stage forge.TestSpec, names *promisedNames, rootDir string) error {
	runner := stage.Runner

	for _, engine := range config.Engines {
		if engine.IsRegistryEntry() && "alias://"+engine.Alias == runner {
			runner = engine.Engine
		}
	}

	if !names.complete || !strings.HasPrefix(runner, "forge://") {
		return nil
	}

	output, err := c.askForTheCheck(ctx, runner, mcptypes.ConfigValidateInput{
		Spec:            stage.Spec,
		ForgeSpec:       &config,
		SpecType:        "test",
		SpecName:        stage.Name,
		DirectoryParams: &mcptypes.DirectoryParams{RootDir: rootDir},
		Provides:        names.provided,
	})
	if output == nil || err != nil {
		return err
	}

	return mistakesOf(output, fmt.Sprintf("the spec of the stage %s for %s", stage.Name, stage.Runner))
}

func (p promise) passing(propagation *forge.EnvPropagation) []forge.ProvidedName {
	return slices.DeleteFunc(slices.Clone(p.names), func(provided forge.ProvidedName) bool { return !propagation.Passes(provided.Name) })
}

func (p promise) refuseOtherNames(returned map[string]string) error {
	if !p.known {
		return nil
	}

	refusals := []error{}

	for _, name := range slices.Sorted(maps.Keys(returned)) {
		if !slices.ContainsFunc(p.names, func(provided forge.ProvidedName) bool { return provided.Name == name }) {
			refusals = append(refusals, fmt.Errorf("%s returned the variable %s and did not name it before the start", p.engine, name))
		}
	}

	for _, provided := range p.names {
		if _, isThere := returned[provided.Name]; !isThere {
			refusals = append(refusals, fmt.Errorf("%s promised the variable %s and did not return it", p.engine, provided.Name))
		}
	}

	return errors.Join(refusals...)
}
