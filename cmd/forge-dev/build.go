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

package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/alexandremahdhaoui/forge/internal/licenseheader"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const (
	GeneratedSpecFile       = "zz_generated.spec.go"
	GeneratedMCPFile        = "zz_generated.mcp.go"
	GeneratedMainFile       = "zz_generated.main.go"
	GeneratedDocsFile       = "zz_generated.docs.go"
	GeneratedConfigSpecFile = "zz_generated_config_spec.yaml"
	replacedValidateFile    = "zz_generated.validate.go"
)

func openAPIDocumentOfConfigGenerator(files *cellFiles, srcDir string, config *Config) (cellDocument, error) {
	path := filepath.Join(srcDir, GeneratedConfigSpecFile)

	found, err := files.exists(path)
	if err != nil {
		return cellDocument{}, fmt.Errorf("looking for %s: %w", GeneratedConfigSpecFile, err)
	}

	if !found {
		return config.openAPIDocument(files, srcDir)
	}

	content, err := readSpecText(files, path)

	return cellDocument{"openapi", path, content}, err
}

type generatedCell struct {
	srcDir   string
	checksum string
	inputs   []string
	outputs  []string

	everyInputIsKnown bool
}

func Build(ctx context.Context, input mcptypes.BuildInput, _ *Spec) ([]forge.Artifact, error) {
	artifact, err := generate(ctx, input)
	if err != nil {
		return nil, err
	}

	return []forge.Artifact{*artifact}, nil
}

func generate(_ context.Context, input mcptypes.BuildInput) (*forge.Artifact, error) {
	log.Printf("forge-dev: generating code for %s", input.Src)

	files := newCellFiles(nil)

	cell, err := generateCellInto(files, input.Src)
	if err != nil {
		return nil, err
	}

	if err := files.save(); err != nil {
		return nil, err
	}

	log.Printf("forge-dev: successfully generated %d files for %s", len(cell.outputs), cell.srcDir)

	dependencies, err := recordedFiles(append(cell.inputs, cell.outputs...))
	if err != nil {
		return nil, err
	}

	if !cell.everyInputIsKnown {
		dependencies = nil
	}

	return &forge.Artifact{
		Name:                     input.Name,
		Type:                     forge.TypeGenerated,
		Location:                 cell.srcDir,
		Timestamp:                time.Now().UTC().Format(time.RFC3339),
		Version:                  cell.checksum,
		Dependencies:             dependencies,
		DependencyDetectorEngine: "forge://forge-dev",
	}, nil
}

func generateCellInto(files *cellFiles, srcDir string) (*generatedCell, error) {
	if srcDir == "" {
		return nil, fmt.Errorf("src directory is required")
	}

	srcDir, err := filepath.Abs(srcDir)
	if err != nil {
		return nil, fmt.Errorf("resolving the directory of the cell: %w", err)
	}

	config, err := ReadConfig(files, srcDir)
	if err != nil {
		return nil, fmt.Errorf("reading forge-dev.yaml: %w", err)
	}

	if mistakes := ValidateConfig(config); len(mistakes) > 0 {
		return nil, fmt.Errorf("invalid forge-dev.yaml: %w", refuseConfig(files, srcDir, documenttypes.RuleRefused, mistakes...))
	}

	var specTypesCtx *SpecTypesContext
	if config.Generate.SpecTypes != nil && config.Generate.SpecTypes.Enabled {
		specTypesCtx, err = ResolveSpecTypesContext(srcDir, config.Generate.SpecTypes)
		if err != nil {
			mistake := ValidationError{Field: "generate.specTypes", Message: err.Error()}

			return nil, fmt.Errorf("resolving spec types context: %w", refuseConfig(files, srcDir, documenttypes.RuleRefused, mistake))
		}
	}

	if err := config.refuseAbsentSpecs(files, srcDir); err != nil {
		return nil, err
	}

	usagePath := filepath.Join(srcDir, "docs", "usage.md")

	hasUsage, err := files.exists(usagePath)
	if err != nil {
		return nil, fmt.Errorf("looking for docs/usage.md: %w", err)
	}

	if !hasUsage {
		mistake := ValidationError{Message: fmt.Sprintf("docs/usage.md is required but not found at %s", usagePath)}

		return nil, refuseConfig(files, srcDir, documenttypes.RuleRefused, mistake)
	}

	license, err := licenseheader.LicenseAbove(srcDir)
	if err != nil {
		return nil, fmt.Errorf("reading the license for the header of the generated files: %w", err)
	}
	if license.Note != "" {
		log.Printf("forge-dev: %s", license.Note)
	}

	docsDirectory, err := docsDirectoryInRepository(srcDir)
	if err != nil {
		return nil, err
	}

	configPath := filepath.Join(srcDir, ConfigFileName)

	checksum, err := ComputeSourceChecksum(files, configPath, config.specPaths(srcDir)...)
	if err != nil {
		return nil, fmt.Errorf("computing source checksum: %w", err)
	}

	spec, types, err := loadCellTypes(files, config, srcDir)
	if err != nil {
		return nil, err
	}

	if isEngineKind(config.Kind) && config.Generator == "" {
		if mistakes := ValidateGenericTools(config, types); len(mistakes) > 0 {
			return nil, fmt.Errorf("invalid forge-dev.yaml: %w", refuseConfig(files, srcDir, documenttypes.RuleRefused, mistakes...))
		}
	}

	openAPI, err := config.openAPIDocument(files, srcDir)
	if err != nil {
		return nil, err
	}

	generatedFiles := []string{}

	runnableSchema := ForgeTypesToSpecSchema(types)

	runnablePath := filepath.Join(srcDir, GeneratedRunnableFile)

	previouslyGenerated, err := ReadGeneratedFiles(files, runnablePath)
	if err != nil {
		return nil, err
	}

	runnableContent, err := GenerateRunnableYAML(config, runnableSchema, checksum)
	if err != nil {
		return nil, fmt.Errorf("generating runnable manifest: %w", err)
	}

	write := func(name string, content []byte) {
		files.write(filepath.Join(srcDir, name), content)

		generatedFiles = append(generatedFiles, name)
	}

	write(GeneratedRunnableFile, runnableContent)

	sweepStale := func() error {
		if config.Generator == "" && !config.declaresConfigGenerator() {
			return nil
		}

		return sweepStaleGeneratedFiles(files, srcDir, previouslyGenerated)
	}

	var readByGenerators []string

	everyInputIsKnown := true

	runGenerator := func(call externalCall) error {
		answer, err := generateExternal(call)
		if err != nil {
			return err
		}

		generatedFiles = append(generatedFiles, answer.written...)
		readByGenerators = append(readByGenerators, answer.read...)

		if answer.read == nil {
			log.Printf("forge-dev: %s answered no list reads, so the record of %s names no input", call.generator, config.Name)

			everyInputIsKnown = false
		}

		return nil
	}

	finish := func() (*generatedCell, error) {
		if err := sweepStale(); err != nil {
			return nil, err
		}

		if err := generateSharedDocs(config, types, checksum, docsDirectory, write); err != nil {
			return nil, err
		}

		outputs, err := generatedPaths(files, srcDir, generatedFiles, specTypesCtx)
		if err != nil {
			return nil, err
		}

		if err := addLicenseHeaders(files, outputs, license.Copyright); err != nil {
			return nil, err
		}

		inputs := append([]string{configPath}, config.specPaths(srcDir)...)
		inputs = append(append(inputs, usagePath), readByGenerators...)
		if license.Path != "" {
			inputs = append(inputs, license.Path)
		}

		return &generatedCell{
			srcDir: srcDir, checksum: checksum, inputs: inputs, outputs: outputs, everyInputIsKnown: everyInputIsKnown,
		}, nil
	}

	generateConfig := func() error {
		if !config.declaresConfigGenerator() {
			return nil
		}

		document, err := openAPIDocumentOfConfigGenerator(files, srcDir, config)
		if err != nil {
			return err
		}

		return runGenerator(externalCall{
			files:      files,
			srcDir:     srcDir,
			config:     config,
			generator:  config.ConfigGenerator.Engine,
			checksum:   checksum,
			openAPI:    document,
			outputDir:  config.ConfigGenerator.OutputDir,
			configOnly: true,
		})
	}

	if config.Generator != "" {
		if err := runGenerator(externalCall{
			files:     files,
			srcDir:    srcDir,
			config:    config,
			generator: config.Generator,
			checksum:  checksum,
			openAPI:   openAPI,
		}); err != nil {
			return nil, err
		}

		if err := generateConfig(); err != nil {
			return nil, err
		}

		return finish()
	}

	if config.Kind == KindBinary {
		if err := generateConfig(); err != nil {
			return nil, err
		}

		return finish()
	}

	if config.Kind == KindCLI {
		cliContent, err := GenerateCLIFile(config, checksum)
		if err != nil {
			return nil, fmt.Errorf("generating cli dispatcher: %w", err)
		}

		write(GeneratedCLIFile, cliContent)

		if err := generateConfig(); err != nil {
			return nil, err
		}

		return finish()
	}

	if config.Kind == KindRestAPI {
		restContent, err := GenerateRESTFile(config, spec, checksum)
		if err != nil {
			return nil, fmt.Errorf("generating rest server: %w", err)
		}

		write(GeneratedRESTFile, restContent)

		if err := generateConfig(); err != nil {
			return nil, err
		}

		return finish()
	}

	if config.Language != "" && config.Language != "go" {
		langName, langContent, err := GenerateLangMain(config, runnableSchema, checksum, openAPI.text)
		if err != nil {
			return nil, fmt.Errorf("generating %s server: %w", config.Language, err)
		}

		write(langName, langContent)

		if err := generateConfig(); err != nil {
			return nil, err
		}

		return finish()
	}

	specContent, err := GenerateSpecFileFromTypes(types, config, checksum, specTypesCtx)
	if err != nil {
		return nil, fmt.Errorf("generating spec file: %w", err)
	}

	if specTypesCtx == nil {
		write(GeneratedSpecFile, specContent)
	} else {
		files.write(filepath.Join(specTypesCtx.OutputDir, GeneratedSpecFile), specContent)

		generatedFiles = append(generatedFiles, GeneratedSpecFile)
	}

	files.remove(filepath.Join(srcDir, replacedValidateFile))

	mcpContent, err := GenerateMCPFile(config, checksum, specTypesCtx, openAPI.text)
	if err != nil {
		return nil, fmt.Errorf("generating mcp file: %w", err)
	}

	write(GeneratedMCPFile, mcpContent)

	mainContent, err := GenerateMainFile(config, checksum, specTypesCtx)
	if err != nil {
		return nil, fmt.Errorf("generating main file: %w", err)
	}

	write(GeneratedMainFile, mainContent)

	docsContent, err := GenerateDocsFile(config, checksum, docsDirectory)
	if err != nil {
		return nil, fmt.Errorf("generating docs file: %w", err)
	}

	write(GeneratedDocsFile, docsContent)

	if err := generateConfig(); err != nil {
		return nil, err
	}

	return finish()
}

func generateSharedDocs(config *Config, types []ForgeTypeDefinition, checksum, docsDirectory string, write func(name string, content []byte)) error {
	schema, err := GenerateSchemaMD(ForgeTypesToSpecSchema(types), config)
	if err != nil {
		return fmt.Errorf("generating schema.md: %w", err)
	}

	write("docs/schema.md", schema)

	list, err := GenerateListYAML(config, checksum, docsDirectory)
	if err != nil {
		return fmt.Errorf("generating list.yaml: %w", err)
	}

	write("docs/list.yaml", list)

	return nil
}

func addLicenseHeaders(files *cellFiles, paths []string, copyright string) error {
	for _, path := range paths {
		content, err := files.read(path)
		if err != nil {
			return fmt.Errorf("reading %s for the license header: %w", path, err)
		}

		files.write(path, licenseheader.AddToGenerated(path, content, copyright))
	}

	return nil
}

func generatedPaths(files *cellFiles, srcDir string, generated []string, specTypesCtx *SpecTypesContext) ([]string, error) {
	var paths []string

	for _, name := range generated {
		candidates := []string{filepath.Join(srcDir, name)}
		if specTypesCtx != nil {
			candidates = append(candidates, filepath.Join(specTypesCtx.OutputDir, name))
		}

		if filepath.IsAbs(name) {
			candidates = []string{name}
		}

		for _, candidate := range candidates {
			found, err := files.exists(candidate)
			if err != nil {
				return nil, fmt.Errorf("looking for the generated file %s: %w", candidate, err)
			}

			if found {
				paths = append(paths, candidate)

				break
			}
		}
	}

	return paths, nil
}

func recordedFiles(paths []string) ([]forge.ArtifactDependency, error) {
	seen := map[string]bool{}
	deps := make([]forge.ArtifactDependency, 0, len(paths))

	for _, path := range paths {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}

		if seen[abs] {
			continue
		}

		seen[abs] = true

		dep, err := forge.DependencyOf(abs)
		if err != nil {
			return nil, err
		}

		deps = append(deps, dep)
	}

	return deps, nil
}
