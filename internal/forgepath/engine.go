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

package forgepath

import (
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
)

type Engine struct {
	Directory string
	Release   string
	command   func() (string, []string, error)
}

func (e Engine) Command() (string, []string, error) {
	return e.command()
}

func (e Engine) StartedFrom(program func() (file string, found bool, err error)) Engine {
	compiled := e.command

	e.command = func() (string, []string, error) {
		file, found, err := program()
		if err != nil {
			return "", nil, err
		}

		if !found {
			return compiled()
		}

		return file, nil, nil
	}

	return e
}

func AddressOfEngine(name string) string {
	return forgeModule + "/cmd/" + name
}

func EngineInDirectory(dir, name string) Engine {
	return Engine{Directory: dir, command: func() (string, []string, error) {
		bin, err := BuildEngineFromSource(dir, name)

		return bin, nil, err
	}}
}

func EngineOfWorkspaceMember(packagePath string) Engine {
	module, dir, _ := workspaceMemberOf(packagePath)

	return Engine{
		Directory: filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(packagePath, module))),
		command:   func() (string, []string, error) { return RunWorkspaceMember(packagePath) },
	}
}

func ReleasedEngine(packagePath, version string) Engine {
	return EngineStartedBy(packagePath+"@"+version, "go", "run", packagePath+"@"+version)
}

func EngineStartedBy(address, command string, args ...string) Engine {
	engine := Engine{command: func() (string, []string, error) { return command, args, nil }}

	if _, version, _ := strings.Cut(address, "@"); semver.IsValid(version) && semver.Canonical(version) == version {
		engine.Release = address
	}

	return engine
}

func LocateEngine(packageName, forgeVersion string) (Engine, error) {
	if RunLocal() {
		baseDir, err := LocalCheckout()

		return engineOfCheckout(baseDir, packageName), err
	}

	if packageName == "" {
		return Engine{}, fmt.Errorf("package name cannot be empty")
	}

	if IsForgeWorkspaceMember() {
		return EngineOfWorkspaceMember(AddressOfEngine(packageName)), nil
	}

	if forgeVersion == "" {
		return Engine{}, fmt.Errorf("forge version cannot be empty")
	}

	if !IsReleaseTag(forgeVersion) {
		baseDir, err := sourceCheckout(packageName, forgeVersion)

		return engineOfCheckout(baseDir, packageName), err
	}

	return ReleasedEngine(AddressOfEngine(packageName), trimDirty(forgeVersion)), nil
}

func engineOfCheckout(baseDir, packageName string) Engine {
	return EngineInDirectory(filepath.Join(baseDir, "cmd", packageName), packageName)
}
