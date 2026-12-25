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

package enginestart

import (
	"debug/buildinfo"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/workdir"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
)

var (
	ErrScheme = errors.New("engine must start with forge://")
	ErrAlias  = errors.New("alias:// must be resolved before calling an engine")

	ErrNoVersion = engineresolver.ErrNoVersion
)

type Program struct {
	Path string
	Args []string
}

func Resolve(engineURI, toolVersion string) (Program, error) {
	self, _ := debug.ReadBuildInfo()

	return resolve(engineURI, toolVersion, self)
}

func resolve(engineURI, toolVersion string, self *debug.BuildInfo) (Program, error) {
	shown := allowlist.WithoutLogin(engineURI)

	switch {
	case strings.HasPrefix(engineURI, "alias://"):
		return Program{}, fmt.Errorf("resolving %q: %w", shown, ErrAlias)
	case !strings.HasPrefix(engineURI, "forge://") || engineURI == "forge://":
		return Program{}, fmt.Errorf("resolving %q: %w", shown, ErrScheme)
	}

	current, err := workdir.Current()
	if err != nil {
		return Program{}, fmt.Errorf("resolving %s: %w", shown, err)
	}

	registry, err := engineresolver.Load(&forge.Spec{}, current)
	if err != nil {
		return Program{}, fmt.Errorf("resolving %s: %w", shown, err)
	}

	engineresolver.Use(registry)

	tool := engineresolver.Tool{
		Version: engineresolver.WithoutDirtyMark(toolVersion),
		Installed: func(address, version string) (string, bool) {
			_, file, found := onPATH(path.Base(address), func(program *debug.BuildInfo) bool {
				return program.Path == address && semver.IsValid(version) && program.Main.Version == version
			})

			return file, found
		},
		SameBuild: func(name string) (string, string, bool) {
			return onPATH(name, func(program *debug.BuildInfo) bool { return isSameBuild(program, self) })
		},
	}

	if self != nil {
		tool.Module = self.Main.Path
	}

	engine, err := engineresolver.LocateForTool(engineURI, tool)
	if err != nil {
		return Program{}, err
	}

	start, err := engine.Start()

	return Program{Path: start.Command, Args: start.Args}, err
}

func onPATH(name string, fits func(program *debug.BuildInfo) bool) (address, file string, found bool) {
	for _, directory := range filepath.SplitList(os.Getenv("PATH")) {
		file := filepath.Join(directory, name)

		program, err := buildinfo.ReadFile(file)
		if err == nil && filepath.IsAbs(file) && path.Base(program.Path) == name && fits(program) {
			return program.Path, file, true
		}
	}

	return "", "", false
}

func isSameBuild(program, self *debug.BuildInfo) bool {
	return self != nil && program.Main == self.Main && commitOf(self)[0] != "" && commitOf(program) == commitOf(self)
}

func commitOf(program *debug.BuildInfo) [2]string {
	var commit [2]string

	for _, setting := range program.Settings {
		switch setting.Key {
		case "vcs.revision":
			commit[0] = setting.Value
		case "vcs.modified":
			commit[1] = setting.Value
		}
	}

	return commit
}
