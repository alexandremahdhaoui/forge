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

package godeps

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/gosource"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"golang.org/x/mod/modfile"
)

const (
	goFiles  = "[^._]*.go"
	cFiles   = "[^._]*.[cfhmFsS]|[^._]*.cc|[^._]*.hh|[^._]*.[ch]pp|[^._]*.[ch]xx|[^._]*.for|[^._]*.f90"
	restOfGo = "[^._]*.sx|[^._]*.syso|[^._]*.swig|[^._]*.swigcxx"

	namesThatGoReads = goFiles + "|" + cFiles + "|" + restOfGo
)

type dependencyTracker struct {
	settings        settings
	recorded        map[string]bool
	visitedPackages map[string]bool
	modules         map[string]string
	dependencies    []mcptypes.Dependency
}

func DetectDependencies(input mcptypes.DetectDependenciesInput) (mcptypes.DetectDependenciesOutput, error) {
	absFilePath, err := filepath.Abs(input.FilePath)
	if err != nil {
		return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("failed to resolve absolute path for %s: %w", input.FilePath, err)
	}

	goModPath, err := findGoMod(absFilePath)
	if err != nil {
		return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("go.mod not found: %w", err)
	}

	moduleDir := filepath.Dir(goModPath)

	settings, err := settingsOf(input.Spec)
	if err != nil {
		return mcptypes.DetectDependenciesOutput{}, err
	}

	if alternative := settings.moduleFile(); alternative != "" {
		goModPath, err = filepath.Abs(alternative)
		if err != nil {
			return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("resolving the module file %s: %w", alternative, err)
		}
	}

	goModData, err := parseGoMod(goModPath)
	if err != nil {
		return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("failed to parse go.mod: %w", err)
	}

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, absFilePath, nil, parser.ParseComments)
	if err != nil {
		return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("failed to parse file %s: %w", absFilePath, err)
	}

	funcFound := false
	ast.Inspect(file, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == input.FuncName {
			funcFound = true
		}
		return true
	})
	if !funcFound {
		return mcptypes.DetectDependenciesOutput{}, fmt.Errorf("function %s not found in %s", input.FuncName, absFilePath)
	}

	tracker := &dependencyTracker{
		settings:        settings,
		recorded:        make(map[string]bool),
		visitedPackages: make(map[string]bool),
	}

	tracker.record(goModPath)
	tracker.record(strings.TrimSuffix(goModPath, ".mod") + ".sum")
	tracker.record(filepath.Join(filepath.Dir(absFilePath), "default.pgo"))

	if err := tracker.readModules(moduleDir, goModData); err != nil {
		return mcptypes.DetectDependenciesOutput{}, err
	}

	if err := tracker.processPackage(filepath.Dir(absFilePath)); err != nil {
		return mcptypes.DetectDependenciesOutput{}, err
	}

	return mcptypes.DetectDependenciesOutput{
		Dependencies: tracker.dependencies,
	}, nil
}

func (t *dependencyTracker) record(path string) {
	if t.recorded[path] {
		return
	}
	t.recorded[path] = true

	dependency, err := forge.DependencyOf(path)
	if errors.Is(err, fs.ErrNotExist) {
		dependency, err = forge.ArtifactDependency{Path: path, Digest: forge.DigestOfNoFile}, nil
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
		return
	}

	t.dependencies = append(t.dependencies, mcptypes.Dependency(dependency))
}

func (t *dependencyTracker) processPackage(dir string) error {
	files, err := gosource.ListGoFiles(dir)
	if err != nil {
		return err
	}

	t.record(filepath.Join(dir, namesThatGoReads))

	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if forge.MatchesPattern(cFiles+"|"+restOfGo, entry.Name()) {
			t.record(filepath.Join(dir, entry.Name()))
		}
	}

	var errs []error
	for _, file := range files {
		errs = append(errs, t.processFile(file))
	}

	return errors.Join(errs...)
}

func (t *dependencyTracker) processFile(filePath string) error {
	t.record(filePath)

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filePath, nil, parser.ParseComments)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: failed to parse %s: %v\n", filePath, err)
		return nil
	}

	for _, pattern := range embedPatterns(file) {
		t.recordEmbedded(filepath.Dir(filePath), strings.Split(pattern, "/"))
	}

	var errs []error

	for _, importPath := range extractImports(file) {
		if importPath == "C" || t.visitedPackages[importPath] {
			continue
		}
		t.visitedPackages[importPath] = true

		pkgDir, known := t.directoryOf(importPath)

		if !known && !isStandardLibrary(importPath) {
			errs = append(errs, fmt.Errorf("package %s not found in go.mod", importPath))
		}

		if pkgDir == outsideOfThisMachine {
			continue
		}

		if err := t.processPackage(pkgDir); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to process package %s: %v\n", importPath, err)
		}
	}

	return errors.Join(errs...)
}

func extractImports(file *ast.File) []string {
	var imports []string
	for _, imp := range file.Imports {
		importPath := strings.Trim(imp.Path.Value, `"`)
		imports = append(imports, importPath)
	}
	return imports
}

func isStandardLibrary(pkgPath string) bool {
	if pkgPath == "C" {
		return false
	}

	firstSegment := pkgPath
	if idx := strings.Index(pkgPath, "/"); idx != -1 {
		firstSegment = pkgPath[:idx]
	}

	return !strings.Contains(firstSegment, ".")
}

func findGoMod(startPath string) (string, error) {
	dir := startPath
	if !filepath.IsAbs(dir) {
		var err error
		dir, err = filepath.Abs(dir)
		if err != nil {
			return "", err
		}
	}

	info, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		dir = filepath.Dir(dir)
	}

	for {
		goModPath := filepath.Join(dir, "go.mod")
		if _, err := os.Stat(goModPath); err == nil {
			return goModPath, nil
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found in any parent directory of %s", startPath)
		}
		dir = parent
	}
}

func parseGoMod(goModPath string) (*modfile.File, error) {
	data, err := os.ReadFile(goModPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read go.mod: %w", err)
	}

	modFile, err := modfile.Parse(goModPath, data, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to parse go.mod: %w", err)
	}

	return modFile, nil
}
