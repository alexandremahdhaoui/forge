// Copyright 2024 Alexandre Mahdhaoui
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

// Package engineresolver provides shared engine URI parsing functionality.
// This package handles the parsing of engine URIs (forge://, alias://) and
// returns the engine type, command, and args for execution.
//
// IMPORTANT: This package ONLY parses URIs. For alias:// URIs, it returns
// EngineTypeAlias - the caller must handle alias resolution separately.
package engineresolver

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

const (
	// EngineTypeMCP indicates a forge:// URI that should be executed as an MCP server.
	EngineTypeMCP = "mcp"
	// EngineTypeAlias indicates an alias:// URI that requires resolution by the caller.
	EngineTypeAlias = "alias"
)

const GoSchemeError = "the go:// scheme is removed; use forge://. " +
	"forge://<name> runs the engine the registry names for it, or else one of forge's own engines. " +
	"forge://<module-path>[@version] runs a go.work member from its checkout in run local mode or inside its own repository, " +
	"and otherwise at the URI version or at the version .forge/engines.yaml declares for its module. " +
	"forge://<module-path>[@version] for a module go.work does not carry runs through forge-factory run"

func ParseEngineURI(engineURI, forgeVersion string) (engineType string, inv Invocation, err error) {
	if strings.HasPrefix(engineURI, "alias://") {
		aliasName := strings.TrimPrefix(engineURI, "alias://")
		if aliasName == "" {
			return "", Invocation{}, fmt.Errorf("empty alias name after alias://")
		}

		return EngineTypeAlias, Invocation{Command: aliasName}, nil
	}

	if strings.HasPrefix(engineURI, "go://") {
		return "", Invocation{}, fmt.Errorf("%s: %s", allowlist.WithoutLogin(engineURI), GoSchemeError)
	}

	inv, err = ResolveForgeURI(engineURI, forgeVersion)
	if err != nil {
		return "", Invocation{}, err
	}

	return EngineTypeMCP, inv, nil
}

type Invocation struct {
	Command string
	Args    []string
	Dir     string
}

type Engine struct {
	forgepath.Engine
	ThroughFactory bool
	action         string
	builtin        bool
}

func (e Engine) Start() (Invocation, error) {
	command, args, err := e.Command()
	if err != nil {
		return Invocation{}, fmt.Errorf("%s: %w", e.action, err)
	}

	if !e.builtin {
		return Invocation{Command: command, Args: args}, nil
	}

	return Invocation{Command: command, Args: args, Dir: forgeModuleDirForGoRun(command, args)}, nil
}

func ResolveForgeURI(engineURI, forgeVersion string) (Invocation, error) {
	engine, err := Locate(engineURI, forgeVersion)
	if err != nil {
		return Invocation{}, err
	}

	return engine.Start()
}

func Locate(engineURI, forgeVersion string) (Engine, error) {
	if !strings.HasPrefix(engineURI, "forge://") {
		return Engine{}, fmt.Errorf("unsupported engine protocol: %s (must start with forge:// or alias://)", allowlist.WithoutLogin(engineURI))
	}

	if err := allowlist.RefuseLogin(engineURI); err != nil {
		return Engine{}, err
	}

	path := strings.TrimPrefix(engineURI, "forge://")
	if path == "" {
		return Engine{}, fmt.Errorf("empty engine path after forge://")
	}

	bare, version, _ := strings.Cut(path, "@")
	if forgepath.IsExternalModule(bare) && !forgepath.IsForgeModulePath(bare) {
		return locateMember(engineURI, path, bare, version)
	}

	if !forgepath.IsExternalModule(bare) {
		if target, dir, ok := registry().Lookup(bare); ok {
			return locateRegistered(bare, target, dir, forgeVersion)
		}
	}

	return locateBuiltin(engineURI, bare, forgeVersion)
}

func locateMember(engineURI, path, bare, version string) (Engine, error) {
	if err := allowlist.Address(bare); err != nil {
		return Engine{}, fmt.Errorf("forge does not start %s: %w", engineURI, err)
	}

	module, member := forgepath.WorkspaceModuleOf(bare)
	if !member {
		return locateThroughForgeFactory(engineURI, path)
	}

	workDir, err := workdir.Current()
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if forgepath.RunLocal() || runsInsideOwnRepository(workDir, bare) {
		return Engine{Engine: forgepath.EngineOfWorkspaceMember(bare), action: "forge does not start " + engineURI}, nil
	}

	if version != "" {
		return Engine{Engine: forgepath.ReleasedEngine(bare, version)}, nil
	}

	root, inFactory := factoryRoot(workDir)
	if !inFactory {
		return Engine{}, fmt.Errorf("resolving %s: package %s sits in go.work module %s, and no forge-factory.yaml was found above %s to declare its version: "+
			"run inside a forge factory that declares a version for module %s, or set %s=true to run the checkout",
			engineURI, bare, module, workDir.Path(), module, forgepath.RunLocalEnabledEnv)
	}

	declared, err := declaredModuleVersion(root, module)
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if declared != "" {
		return Engine{Engine: forgepath.ReleasedEngine(bare, declared)}, nil
	}

	return Engine{}, fmt.Errorf("resolving %s: package %s sits in go.work module %s, which declares no version: "+
		"add `version: <Go pseudo version of a pushed commit>` on the member of module %s in forge-factory.yaml, "+
		"or set %s=true to run the checkout", engineURI, bare, module, module, forgepath.RunLocalEnabledEnv)
}

func runsInsideOwnRepository(workDir workdir.Directory, packagePath string) bool {
	root, ok := forgepath.ModuleRootOf(workDir)
	if !ok {
		return false
	}

	return gosource.ModuleCarries(forgepath.ReadModulePath(filepath.Join(root.Path(), "go.mod")), packagePath)
}

func locateThroughForgeFactory(engineURI, path string) (Engine, error) {
	factory, err := toolresolver.ForgeFactory()
	if err != nil {
		return Engine{}, fmt.Errorf("resolving forge-factory for %s: %w", engineURI, err)
	}

	args := append(append([]string{}, factory.Args...), "run", "--quiet", path, "--", "--mcp")

	return Engine{Engine: forgepath.EngineStartedBy(path, factory.Path, args...), ThroughFactory: true}, nil
}

func locateBuiltin(engineURI, bare, forgeVersion string) (Engine, error) {
	packageName := bare
	if idx := strings.LastIndex(bare, "/"); idx != -1 {
		packageName = bare[idx+1:]
	}

	if packageName == "" {
		return Engine{}, fmt.Errorf("could not extract package name from engine URI: %s", engineURI)
	}

	if err := refuseRemovedEngine(engineURI, packageName); err != nil {
		return Engine{}, err
	}

	action := "failed to resolve engine command for " + packageName

	located, err := forgepath.LocateEngine(packageName, forgeVersion)
	if err != nil {
		return Engine{}, fmt.Errorf("%s: %w", action, err)
	}

	return Engine{Engine: located, action: action, builtin: true}, nil
}

func forgeModuleDirForGoRun(command string, args []string) string {
	if command != "go" || len(args) == 0 || args[0] != "run" {
		return ""
	}

	if forgepath.IsForgeWorkspaceMember() {
		return ""
	}

	forgeRepo, err := forgepath.FindForgeRepo()
	if err != nil {
		return ""
	}

	return forgeRepo
}
