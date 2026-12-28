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
	"cmp"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const (
	defaultVersion      = "v2.9.0"
	sourceFileTemplate  = "%s.%s.yaml"
	zzGeneratedFilename = "zz_generated.oapi-codegen.go"

	clientTemplate = `---
package: %[1]s
output: %[2]s
generate:
  client: true
  models: true
  embedded-spec: true
output-options:
  skip-prune: true
`

	serverTemplate = `---
package: %[1]s
output: %[2]s
generate:
  embedded-spec: true
  models: true
  std-http-server: true
  strict-server: true
output-options:
  skip-prune: true
`
)

func Build(ctx context.Context, input mcptypes.BuildInput, spec *Spec) ([]forge.Artifact, error) {
	log.Printf("Generating OpenAPI code for: %s", input.Name)

	config, err := extractOpenAPIConfig(spec.ToMap())
	if err != nil {
		return nil, fmt.Errorf("failed to extract config: %w", err)
	}

	demandedVersion := cmp.Or(os.Getenv("OAPI_CODEGEN_VERSION"), spec.OapiCodegenVersion)

	executable, err := exec.LookPath("oapi-codegen")
	if err != nil || demandedVersion != "" {
		executable = "go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@" + cmp.Or(demandedVersion, defaultVersion)
	}

	if err := doGenerate(executable, *config, input.RootDir); err != nil {
		return nil, fmt.Errorf("generation failed: %w", err)
	}

	return engineframework.One(engineframework.CreateArtifact(
		input.Name,
		forge.TypeGenerated,
		config.Specs[0].DestinationDir,
	)), nil
}

func doGenerate(executable string, config forge.GenerateOpenAPIConfig, rootDir string) error {
	cmdName, args := parseExecutable(executable)
	errChan := make(chan error, 100)
	wg := &sync.WaitGroup{}

	for i := range config.Specs {
		i := i

		versions := config.Specs[i].Versions
		if len(versions) == 0 {
			sourcePath := config.Specs[i].Source

			if config.Specs[i].Client.Enabled {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := generatePackage(cmdName, args, config, i, "", config.Specs[i].Client, clientTemplate, sourcePath, rootDir); err != nil {
						errChan <- err
					}
				}()
			}

			if config.Specs[i].Server.Enabled {
				wg.Add(1)
				go func() {
					defer wg.Done()
					if err := generatePackage(cmdName, args, config, i, "", config.Specs[i].Server, serverTemplate, sourcePath, rootDir); err != nil {
						errChan <- err
					}
				}()
			}
		} else {
			for _, version := range versions {
				version := version

				sourcePath := templateSourcePath(config, i, version)

				if config.Specs[i].Client.Enabled {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if err := generatePackage(cmdName, args, config, i, version, config.Specs[i].Client, clientTemplate, sourcePath, rootDir); err != nil {
							errChan <- err
						}
					}()
				}

				if config.Specs[i].Server.Enabled {
					wg.Add(1)
					go func() {
						defer wg.Done()
						if err := generatePackage(cmdName, args, config, i, version, config.Specs[i].Server, serverTemplate, sourcePath, rootDir); err != nil {
							errChan <- err
						}
					}()
				}
			}
		}
	}

	go func() {
		wg.Wait()
		close(errChan)
	}()

	var errors []string
	for err := range errChan {
		if err != nil {
			errors = append(errors, err.Error())
		}
	}

	if len(errors) > 0 {
		return fmt.Errorf("generation failed: %s", strings.Join(errors, "; "))
	}

	fmt.Fprintln(os.Stderr, "Successfully generated OpenAPI code")
	return nil
}

func generatePackage(cmdName string, baseArgs []string, config forge.GenerateOpenAPIConfig, specIndex int, version string, opts forge.GenOpts, template string, sourcePath string, rootDir string) error {
	outputPath := templateOutputPath(config, specIndex, opts.PackageName)
	templatedConfig := fmt.Sprintf(template, opts.PackageName, outputPath)

	path, cleanup, err := writeTempCodegenConfig(templatedConfig)
	if err != nil {
		return fmt.Errorf("failed to write temp config: %w", err)
	}
	defer cleanup()

	actualOutputPath := outputPath
	if rootDir != "" && !filepath.IsAbs(outputPath) {
		actualOutputPath = filepath.Join(rootDir, outputPath)
	}

	if err := os.MkdirAll(filepath.Dir(actualOutputPath), 0o755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	args := append(baseArgs, "--config", path, sourcePath)
	cmd := exec.Command(cmdName, args...)

	if rootDir != "" {
		cmd.Dir = rootDir
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("oapi-codegen failed for %s: %w", opts.PackageName, err)
	}

	return nil
}

func parseExecutable(executable string) (string, []string) {
	split := strings.Split(executable, " ")
	return split[0], split[1:]
}

func writeTempCodegenConfig(templatedConfig string) (string, func(), error) {
	tempFile, err := os.CreateTemp("", "oapi-codegen-*.yaml")
	if err != nil {
		return "", nil, fmt.Errorf("failed to create temp file: %w", err)
	}

	cleanup := func() {
		_ = os.RemoveAll(tempFile.Name())
	}

	if _, err := tempFile.WriteString(templatedConfig); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to write temp file: %w", err)
	}

	if err := tempFile.Close(); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("failed to close temp file: %w", err)
	}

	return tempFile.Name(), cleanup, nil
}

func templateOutputPath(config forge.GenerateOpenAPIConfig, index int, packageName string) string {
	destDir := config.Defaults.DestinationDir
	if config.Specs[index].DestinationDir != "" {
		destDir = config.Specs[index].DestinationDir
	}

	return filepath.Join(destDir, packageName, zzGeneratedFilename)
}

func templateSourcePath(config forge.GenerateOpenAPIConfig, index int, version string) string {
	if source := config.Specs[index].Source; source != "" {
		return source
	}

	sourceFile := fmt.Sprintf(sourceFileTemplate, config.Specs[index].Name, version)

	sourceDir := config.Defaults.SourceDir
	if config.Specs[index].SourceDir != "" {
		sourceDir = config.Specs[index].SourceDir
	}

	return filepath.Join(sourceDir, sourceFile)
}
