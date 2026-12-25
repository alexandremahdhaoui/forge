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

package engineresolver

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	repository "github.com/alexandremahdhaoui/forge"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

const FactoryEnginesPath = ".forge/engines.yaml"

type Registry struct {
	inner    map[string]string
	innerDir string
	broken   map[string]error
	outer    map[string]string
	outerDir string
	members  []registrytypes.Engine
}

func (r Registry) Lookup(alias string) (target, dir string, ok bool) {
	if t, ok := r.inner[alias]; ok {
		return t, r.innerDir, true
	}

	if t, ok := r.outer[alias]; ok {
		return t, r.outerDir, true
	}

	return "", "", false
}

func (r Registry) declares(name string) bool {
	_, _, mapped := r.Lookup(name)
	isMember := slices.ContainsFunc(r.members, func(member registrytypes.Engine) bool { return member.Name == name })

	return mapped || isMember || r.broken[name] != nil
}

func (r Registry) member(name string) (address string, found bool, err error) {
	for _, member := range r.members {
		switch {
		case member.Name != name:
		case found && member.Address != address:
			return "", false, fmt.Errorf("two members of the workspace have an engine %s, so its short name is unclear. Write forge://%s or forge://%s", name, address, member.Address)
		default:
			address, found = member.Address, true
		}
	}

	return address, found, nil
}

func (r Registry) directoryOf(address string) (string, bool) {
	for _, member := range r.members {
		if member.Address == address {
			return filepath.Join(r.outerDir, filepath.FromSlash(member.Directory)), true
		}
	}

	return "", false
}

func Load(spec *forge.Spec, specDir workdir.Directory) (Registry, error) {
	r := Registry{innerDir: specDir.Path(), broken: map[string]error{}}

	if spec != nil {
		r.inner = spec.Registry()

		if err := r.addEnginesOfTheRepository(); err != nil {
			return Registry{}, err
		}
	}

	root, ok := factoryRoot(specDir)
	if !ok {
		return r, nil
	}

	doc, err := readFactoryEngines(root)
	if err != nil {
		return Registry{}, err
	}

	r.outer = map[string]string{}
	r.outerDir = root
	r.members = doc.Members

	for _, e := range doc.Engines {
		r.outer[e.Alias] = e.Engine
	}

	return r, nil
}

func (r Registry) addEnginesOfTheRepository() error {
	engines, broken, err := engineregistry.ReadableEngines(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(r.innerDir, filepath.FromSlash(name)))
	})
	if err != nil {
		return fmt.Errorf("listing the engines of the repository %s: %w", r.innerDir, err)
	}

	owner := map[string]string{}

	for _, engine := range engines {
		_, mapped := r.inner[engine.Name]

		switch other := owner[engine.Name]; {
		case other != "":
			delete(r.inner, engine.Name)
			r.broken[engine.Name] = fmt.Errorf("%s and %s have the same last word. Write the complete address of one engine", other, engine.Directory)
		case !mapped:
			r.inner[engine.Name], owner[engine.Name] = "./"+engine.Directory, engine.Directory
		}
	}

	for _, declaration := range broken {
		r.broken[declaration.Name] = declaration.Err
	}

	return nil
}

func readFactoryEngines(root string) (registrytypes.Workspace, error) {
	path := filepath.Join(root, filepath.FromSlash(FactoryEnginesPath))

	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return registrytypes.Workspace{}, nil
	}

	if err != nil {
		return registrytypes.Workspace{}, fmt.Errorf("reading %s: %w", path, err)
	}

	var doc registrytypes.Workspace
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return registrytypes.Workspace{}, fmt.Errorf("parsing %s: %w", path, err)
	}

	return doc, nil
}

func declaredModuleVersion(root, module string) (string, error) {
	doc, err := readFactoryEngines(root)
	if err != nil {
		return "", err
	}

	for _, m := range doc.Modules {
		if m.Module == module {
			return m.Version, nil
		}
	}

	return "", nil
}

func factoryRoot(from workdir.Directory) (string, bool) {
	root, ok := from.NearestAbove(workdir.Holds("forge-factory.yaml"))

	return root.Path(), ok
}

var (
	currentMu sync.RWMutex
	current   Registry
)

func Use(r Registry) {
	currentMu.Lock()
	defer currentMu.Unlock()

	current = r
}

func registry() Registry {
	currentMu.RLock()
	defer currentMu.RUnlock()

	return current
}

func locateRegistered(alias, target, dir, version string, locateAddress func(address string) (Engine, error)) (Engine, error) {
	if forge.IsEnginePath(target) {
		if version != "" {
			return Engine{}, fmt.Errorf("forge://%s@%s names a version, and the engine %s runs from the directory %s. Remove @%s", alias, version, alias, target, version)
		}

		pkgDir := target
		if !filepath.IsAbs(pkgDir) {
			pkgDir = filepath.Join(dir, pkgDir)
		}

		return Engine{
			Engine: forgepath.EngineInDirectory(pkgDir, alias),
			action: fmt.Sprintf("engine %s registered at %s", alias, target),
		}, nil
	}

	bare, _, _ := strings.Cut(strings.TrimPrefix(target, "forge://"), "@")
	if !forgepath.IsExternalModule(bare) {
		return Engine{}, fmt.Errorf("engine %s is registered as %s, which is another short name; a registry entry names a module path or a source directory", alias, target)
	}

	if version != "" {
		target = "forge://" + bare + "@" + version
	}

	return locateAddress(target)
}

var OwnEngines = sync.OnceValues(func() ([]registrytypes.Engine, error) {
	return engineregistry.DeclaredEngines(repository.Declarations.ReadFile)
})

func EnginesOfTheToolchain(forgeVersion string) (engines []registrytypes.Engine, release string, err error) {
	own, err := OwnEngines()
	engines = slices.Clone(own)

	release, released := forgepath.ReleaseBefore(forgeVersion)
	if err != nil || !released || !engineregistry.HasRegistry(release) {
		return engines, "", err
	}

	index, err := readRegistry(release)
	for _, tool := range index.Tools {
		if tool.Address != "" && !forgepath.IsForgeModulePath(tool.Address) {
			engines = append(engines, registrytypes.Engine{Name: tool.Name, Address: tool.Address, Kind: tool.Kind})
		}
	}

	return engines, release, err
}

func isOwnEngine(name string) (bool, error) {
	engines, err := OwnEngines()

	return slices.ContainsFunc(engines, func(engine registrytypes.Engine) bool { return engine.Name == name }), err
}

func refuseUnknownOwnEngine(engineURI, bare string) error {
	engines, err := OwnEngines()
	if err != nil {
		return err
	}

	names := make([]string, 0, len(engines))
	for _, engine := range engines {
		names = append(names, engine.Name)
	}

	name := path.Base(bare)

	return fmt.Errorf("%s: %w: the repository forge has no engine %s. Write forge://%s when the engine lives in another repository of the toolchain. Similar names in forge: %s",
		engineURI, engineregistry.ErrUnknownEngine, name, name, engineregistry.Similar(name, names))
}
