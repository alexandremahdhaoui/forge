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
	"strings"

	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
)

var ErrNoVersion = errors.New("nothing pins a version")

type Tool struct {
	Module    string
	Version   string
	Installed func(address, version string, sameBuild bool) (file string, found bool)
}

func LocateForTool(engineURI string, tool Tool) (Engine, error) {
	bare, version, err := split(engineURI)
	if err != nil {
		return Engine{}, err
	}

	if !forgepath.IsExternalModule(bare) {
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
	if !named {
		version, err = tool.versionOf(bare)
	}

	if err != nil {
		return Engine{}, fmt.Errorf("resolving %s: %w", engineURI, err)
	}

	sameBuild := gosource.ModuleCarries(tool.Module, bare) && version == tool.Version
	if file, found := tool.Installed(bare, version, sameBuild); found {
		return Engine{Engine: forgepath.EngineStartedBy(bare+"@"+version, file)}, nil
	}

	if !named && !semver.IsValid(version) {
		return Engine{}, fmt.Errorf("resolving %s: %w. This program has the version %q, which belongs to no release, and PATH holds no %s of the same build. Name a version, for example %s@v0.59.0",
			engineURI, ErrNoVersion, tool.Version, path.Base(bare), engineURI)
	}

	return releasedEngine(bare, version), nil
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

	return release, nil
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
