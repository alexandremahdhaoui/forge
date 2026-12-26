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
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

var (
	ErrNoVersion = errors.New("nothing pins a version")
	ErrProtocol  = errors.New("unsupported engine protocol")
)

type Tool struct {
	Module    string
	Version   string
	Installed func(address, version string) (file string, found bool)
	SameBuild func(name string) (address, file string, found bool)
}

func LocateForTool(engineURI string, tool Tool) (Engine, error) {
	bare, version, err := split(engineURI)
	if err != nil {
		return Engine{}, err
	}

	if !forgepath.IsExternalModule(bare) {
		if address, found := tool.engineOfTheSameBuild(bare, version); found {
			return LocateForTool("forge://"+address, tool)
		}

		return locateShortName(engineURI, bare, version, tool.Version, func(address string) (Engine, error) {
			return LocateForTool(address, tool)
		})
	}

	if err := allowlist.Address(bare); err != nil {
		return Engine{}, fmt.Errorf("forge does not start %s: %w", engineURI, err)
	}

	if checkout, ok := checkoutOf(bare); ok {
		return checkout, nil
	}

	named := version != ""
	if named {
		err = refuseMovingVersion(version)
	} else {
		version, err = tool.versionOf(bare)
	}

	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	if file, found := tool.unreleasedProgram(bare, version); found {
		return Engine{Engine: forgepath.EngineStartedBy(bare+"@"+version, file)}, nil
	}

	if !named && !semver.IsValid(version) {
		return Engine{}, fmt.Errorf("resolving %s: %w. This program has the version %q, which belongs to no release, and PATH holds no %s of the same build. Name a release behind the address",
			engineURI, ErrNoVersion, tool.Version, path.Base(bare))
	}

	engine, err := engineOfVersion(bare, version, tool.Version)
	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	return engine, nil
}

func (t Tool) unreleasedProgram(address, version string) (string, bool) {
	if forgepath.IsReleaseTag(version) {
		return "", false
	}

	if version == t.Version {
		if built, file, found := t.SameBuild(path.Base(address)); found && built == address {
			return file, true
		}
	}

	return t.Installed(address, version)
}

func (t Tool) engineOfTheSameBuild(name, version string) (address string, found bool) {
	if version != "" || forgepath.IsReleaseTag(t.Version) || registry().declares(name) {
		return "", false
	}

	address, _, found = t.SameBuild(name)

	return address, found
}

func (t Tool) versionOf(address string) (string, error) {
	declared, err := versionInTheWorkspace(address)
	if err != nil || declared != "" {
		return declared, err
	}

	if gosource.ModuleCarries(t.Module, address) {
		return t.Version, nil
	}

	release, _ := forgepath.ReleaseBefore(t.Version)
	if !engineregistry.HasRegistry(release) {
		return release, nil
	}

	index, err := readRegistry(release)
	if err != nil {
		return "", err
	}

	belongsToTheToolchain := slices.ContainsFunc(index.Tools, func(listed registrytypes.Tool) bool {
		return repositoryOf(listed.Address) == repositoryOf(address)
	})
	if !belongsToTheToolchain {
		return "", fmt.Errorf("%w. The engine belongs to another repository, so write its version behind the address, for example forge://%s@v1.2.3", ErrNoVersion, address)
	}

	return release, nil
}

func repositoryOf(address string) string {
	segments := strings.Split(address, "/")

	return path.Join(segments[:min(3, len(segments))]...)
}

func versionInTheWorkspace(address string) (string, error) {
	module, member := forgepath.WorkspaceModuleOf(address)
	if !member {
		return "", nil
	}

	current, err := workdir.Current()
	if err != nil {
		return "", err
	}

	root, inFactory := factoryRoot(current)
	if !inFactory {
		return "", nil
	}

	return declaredModuleVersion(root, module)
}

func WithoutDirtyMark(version string) string {
	return strings.TrimSuffix(strings.TrimSuffix(version, "-dirty"), "+dirty")
}
