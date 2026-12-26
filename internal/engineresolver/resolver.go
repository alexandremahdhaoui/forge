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

package engineresolver

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
	"github.com/alexandremahdhaoui/forge/pkg/toolresolver"
)

const (
	EngineTypeMCP   = "mcp"
	EngineTypeAlias = "alias"
)

const GoSchemeError = "the go:// scheme is removed; use forge://. " +
	"forge://<name> runs the engine with this name of the repository, of the workspace or of the registry of the toolchain. " +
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
		if e.action != "" {
			err = fmt.Errorf("%s: %w", e.action, err)
		}

		return Invocation{}, err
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
	bare, version, err := split(engineURI)
	if err != nil {
		return Engine{}, err
	}

	switch {
	case forgepath.IsForgeModulePath(bare):
		return locateBuiltin(engineURI, bare, version, forgeVersion)
	case forgepath.IsExternalModule(bare):
		return locateMember(engineURI, bare, version, forgeVersion)
	default:
		return locateShortName(engineURI, bare, version, forgeVersion, func(address string) (Engine, error) {
			return Locate(address, forgeVersion)
		})
	}
}

func split(engineURI string) (bare, version string, err error) {
	address, ok := strings.CutPrefix(engineURI, "forge://")
	if !ok {
		shown := allowlist.WithoutLogin(engineURI)

		return "", "", fmt.Errorf("%w: %s is not the address of an engine. Write a forge:// address, for example forge://%s", ErrProtocol, shown, path.Base(shown))
	}

	if err := allowlist.RefuseLogin(engineURI); err != nil {
		return "", "", err
	}

	if address == "" {
		return "", "", fmt.Errorf("empty engine path after forge://")
	}

	bare, version, versioned := strings.Cut(address, "@")
	if versioned && version == "" {
		return "", "", fmt.Errorf("%s names no version after the @", engineURI)
	}

	return bare, version, nil
}

func locateShortName(engineURI, name, version, forgeVersion string, locateAddress func(address string) (Engine, error)) (Engine, error) {
	if target, dir, ok := registry().Lookup(name); ok {
		return locateRegistered(name, target, dir, version, locateAddress)
	}

	if broken := registry().broken[name]; broken != nil {
		return Engine{}, fmt.Errorf("resolving %s: the declaration of this engine is broken: %w", engineURI, broken)
	}

	address, found, err := registry().member(name)
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if found && version != "" {
		address += "@" + version
	}

	if found {
		return locateAddress("forge://" + address)
	}

	own, err := isOwnEngine(name)
	if err != nil {
		return Engine{}, err
	}

	if own {
		return locateBuiltin(engineURI, name, version, forgeVersion)
	}

	return locateInRegistry(engineURI, name, version, forgeVersion)
}

func locateInRegistry(engineURI, name, version, forgeVersion string) (Engine, error) {
	if version == "" {
		release, ok := forgepath.ReleaseBefore(forgeVersion)
		if !ok {
			return Engine{}, fmt.Errorf("resolving %s: forge has the version %q, which belongs to no release, so no registry fits. Name a release after %s behind the address", engineURI, forgeVersion, engineregistry.LastReleaseWithoutRegistry)
		}

		version = release
	}

	if err := refuseMovingVersion(version); err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	index, err := readRegistry(version)
	if errors.Is(err, engineregistry.ErrNoRegistry) {
		return Engine{}, fmt.Errorf("resolving %s: %w. Write the complete address of the engine", engineURI, err)
	}

	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	tool, err := engineregistry.Find(index, name)
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if err := allowlist.Address(tool.Address); err != nil {
		return Engine{}, fmt.Errorf("forge does not start %s: %w", engineURI, err)
	}

	if checkout, ok := checkoutOf(tool.Address); ok {
		return checkout, nil
	}

	return releasedEngine(tool.Address, version)
}

func locateMember(engineURI, bare, version, forgeVersion string) (Engine, error) {
	if err := allowlist.Address(bare); err != nil {
		return Engine{}, fmt.Errorf("forge does not start %s: %w", engineURI, err)
	}

	if checkout, ok := checkoutOf(bare); ok {
		checkout.action = "forge does not start " + engineURI

		return checkout, nil
	}

	module, member := forgepath.WorkspaceModuleOf(bare)
	if !member {
		return locateForeignEngine(engineURI, bare, version, forgeVersion)
	}

	if version != "" {
		engine, err := engineOfVersion(bare, version, forgeVersion)
		if err != nil {
			return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
		}

		return engine, nil
	}

	workDir, err := workdir.Current()
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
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
		engine, err := engineOfVersion(bare, declared, forgeVersion)
		if err != nil {
			return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
		}

		return engine, nil
	}

	return Engine{}, fmt.Errorf("resolving %s: package %s sits in go.work module %s, which declares no version: "+
		"add `version: <Go pseudo version of a pushed commit>` on the member of module %s in forge-factory.yaml, "+
		"or set %s=true to run the checkout", engineURI, bare, module, module, forgepath.RunLocalEnabledEnv)
}

func checkoutOf(address string) (Engine, bool) {
	workDir, err := workdir.Current()
	if err != nil {
		return Engine{}, false
	}

	own, inside := ownRepository(workDir, address)
	_, inGoWork := forgepath.WorkspaceModuleOf(address)

	switch directory, listed := registry().directoryOf(address); {
	case !inside && !forgepath.RunLocal():
		return Engine{}, false
	case inGoWork:
		return Engine{Engine: forgepath.EngineOfWorkspaceMember(address)}, true
	case inside:
		return Engine{Engine: forgepath.EngineInDirectory(own, path.Base(address))}, true
	case listed:
		return Engine{Engine: forgepath.EngineInDirectory(directory, path.Base(address))}, true
	}

	return Engine{}, false
}

func ownRepository(workDir workdir.Directory, address string) (string, bool) {
	root, ok := forgepath.ModuleRootOf(workDir)
	if !ok {
		return "", false
	}

	module := forgepath.ReadModulePath(filepath.Join(root.Path(), "go.mod"))
	if !gosource.ModuleCarries(module, address) {
		return "", false
	}

	return filepath.Join(root.Path(), filepath.FromSlash(strings.TrimPrefix(address, module))), true
}

func locateForeignEngine(engineURI, bare, version, forgeVersion string) (Engine, error) {
	release, released := forgepath.ReleaseBefore(forgeVersion)
	if !released || !engineregistry.HasRegistry(release) {
		return locateThroughForgeFactory(engineURI, bare, version)
	}

	index, err := readRegistry(release)
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if _, listed := engineregistry.FindAddress(index, bare); !listed {
		return locateThroughForgeFactory(engineURI, bare, version)
	}

	engine, err := releasedEngine(bare, cmp.Or(version, release))
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	return engine, nil
}

func locateThroughForgeFactory(engineURI, path, version string) (Engine, error) {
	factory, err := toolresolver.ForgeFactory()
	if err != nil {
		return Engine{}, fmt.Errorf("resolving forge-factory for %s: %w", engineURI, err)
	}

	if version != "" {
		path += "@" + version
	}

	args := append(append([]string{}, factory.Args...), "run", "--quiet", path, "--", "--mcp")

	return Engine{Engine: forgepath.EngineStartedBy(path, factory.Path, args...), ThroughFactory: true}, nil
}

func locateBuiltin(engineURI, bare, version, forgeVersion string) (Engine, error) {
	name := path.Base(bare)

	if version != "" && !forgepath.RunLocal() {
		engine, err := releasedEngine(forgepath.AddressOfEngine(name), version)
		if err != nil {
			return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
		}

		return engine, nil
	}

	own, err := isOwnEngine(name)
	if err != nil {
		return Engine{}, err
	}

	if !own {
		return Engine{}, refuseUnknownOwnEngine(engineURI, bare)
	}

	action := "failed to resolve engine command for " + name

	located, err := forgepath.LocateEngine(name, forgeVersion)
	if err != nil {
		return Engine{}, fmt.Errorf("%s: %w", action, err)
	}

	engine := Engine{Engine: located}

	if address, release, isReleased := strings.Cut(located.Release, "@"); isReleased {
		engine, err = releasedEngine(address, release)
	}

	if err != nil {
		return Engine{}, fmt.Errorf("%s: %w", action, err)
	}

	engine.action, engine.builtin = action, true

	return engine, nil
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

var newReader = engineregistry.NewReader

func readRegistry(version string) (registrytypes.Index, error) {
	reader, err := newReader()
	if err != nil {
		return registrytypes.Index{}, err
	}

	return reader.Read(context.Background(), version)
}

var commitHash = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

func refuseMovingVersion(version string) error {
	if semver.IsValid(version) && semver.Canonical(version)+semver.Build(version) == version || commitHash.MatchString(version) {
		return nil
	}

	return fmt.Errorf("the version %s can move to another commit. Name a complete version such as %s or a commit", version, engineregistry.LastReleaseWithoutRegistry)
}

func engineOfVersion(address, version, ownVersion string) (Engine, error) {
	release, released := forgepath.ReleaseBefore(ownVersion)
	if forgepath.IsForgeModulePath(address) || !released || !engineregistry.HasRegistry(release) {
		return releasedEngine(address, version)
	}

	index, err := readRegistry(release)
	if err != nil {
		return Engine{}, err
	}

	if _, ofTheToolchain := engineregistry.FindAddress(index, address); ofTheToolchain {
		return releasedEngine(address, version)
	}

	return Engine{Engine: forgepath.ReleasedEngine(address, version)}, refuseMovingVersion(version)
}

func releasedEngine(address, version string) (Engine, error) {
	if err := refuseMovingVersion(version); err != nil || !engineregistry.HasRegistry(version) {
		return Engine{Engine: forgepath.ReleasedEngine(address, version)}, err
	}

	return Engine{Engine: forgepath.ReleasedEngine(address, version).StartedFrom(func() (string, bool, error) {
		index, err := readRegistry(version)
		if err != nil {
			return "", false, fmt.Errorf("starting %s@%s: %w", address, version, err)
		}

		tool, listed := engineregistry.FindAddress(index, address)
		if !listed {
			return "", false, nil
		}

		reader, err := newReader()
		if err != nil {
			return "", false, err
		}

		return reader.Program(context.Background(), index, tool, runtime.GOOS+"/"+runtime.GOARCH)
	})}, nil
}
