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
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/mcpcaller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"gopkg.in/yaml.v3"
)

type GeneratorModel struct {
	Name        string                 `json:"name"`
	Version     string                 `json:"version"`
	Description string                 `json:"description,omitempty"`
	Kind        string                 `json:"kind"`
	Language    string                 `json:"language,omitempty"`
	PackageName string                 `json:"packageName"`
	Layout      map[string]interface{} `json:"layout,omitempty"`
	Runtime     *RuntimeConfig         `json:"runtime,omitempty"`
	OpenAPISpec string                 `json:"openapiSpec,omitempty"`
	ProtoSpec   string                 `json:"protoSpec,omitempty"`
	WiringSpec  string                 `json:"wiringSpec,omitempty"`
	Checksum    string                 `json:"checksum"`
	SrcDir      string                 `json:"srcDir"`
}

type GeneratorOutput struct {
	Files    []GeneratedFile    `json:"files,omitempty"`
	Refusals []GeneratorRefusal `json:"refusals,omitempty"`
	Manifest bool               `json:"manifest,omitempty"`
	Reads    []string           `json:"reads,omitempty"`
}

type GeneratedFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func layoutMap(c *Config) map[string]interface{} {
	if c.Layout == nil {
		return nil
	}

	out := map[string]interface{}{}

	for k, v := range c.Layout.Extra {
		out[k] = v
	}

	if len(c.Layout.Tools) > 0 {
		tools := []interface{}{}
		for _, t := range c.Layout.Tools {
			tools = append(tools, map[string]interface{}{
				"name": t.Name, "description": t.Description,
				"input": t.Input, "output": t.Output, "useSpec": t.UseSpec,
			})
		}

		out["tools"] = tools
	}

	if len(c.Layout.Commands) > 0 {
		commands := []interface{}{}
		for _, cmd := range c.Layout.Commands {
			commands = append(commands, map[string]interface{}{
				"name": cmd.Name, "description": cmd.Description,
			})
		}

		out["commands"] = commands
	}

	return out
}

type generatorCaller interface {
	ResolveEngine(engineURI string) (string, []string, error)
	CallMCP(command string, args []string, toolName string, params interface{}) (interface{}, error)
}

var newGeneratorCaller = func() generatorCaller {
	return mcpcaller.NewCaller(Version)
}

type externalCall struct {
	files      *cellFiles
	srcDir     string
	config     *Config
	generator  string
	checksum   string
	openAPI    cellDocument
	outputDir  string
	configOnly bool
}

type cellPaths struct {
	written []string
	read    []string
}

func generateExternal(call externalCall) (*cellPaths, error) {
	srcDir, config, generatorURI := call.srcDir, call.config, allowlist.WithoutLogin(call.generator)

	model := GeneratorModel{
		Name:        config.Name,
		Version:     config.Version,
		Description: config.Description,
		Kind:        config.Kind,
		Language:    config.Language,
		PackageName: config.Generate.PackageName,
		Runtime:     config.Runtime,
		OpenAPISpec: call.openAPI.text,
		Checksum:    call.checksum,
		SrcDir:      srcDir,
	}

	if !call.configOnly {
		protoSpec, err := config.protoSpecText(call.files, srcDir)
		if err != nil {
			return nil, err
		}

		wiringSpec, err := config.wiringSpecText(call.files, srcDir)
		if err != nil {
			return nil, err
		}

		model.Layout = layoutMap(config)
		model.ProtoSpec = protoSpec
		model.WiringSpec = wiringSpec
	}

	documents, err := documentsOf(call, model)
	if err != nil {
		return nil, err
	}

	caller := newGeneratorCaller()

	command, args, err := caller.ResolveEngine(call.generator)
	if err != nil {
		return nil, call.refuseTheGenerator(fmt.Errorf("resolving generator %s: %w", generatorURI, err))
	}

	raw, err := caller.CallMCP(command, args, "generate", model)

	var refused *mcpcaller.RefusedCall
	if errors.As(err, &refused) {
		refusals := config.absentSpecsIn(refused.Message)
		if len(refusals) == 0 {
			refusals = []GeneratorRefusal{{Document: documents[0].name, Message: refused.Message}}
		}

		return nil, call.refuseAsTheGenerator(generatorURI, refusals, documents)
	}

	if err != nil {
		return nil, call.refuseTheGenerator(fmt.Errorf("calling generator %s: %w", generatorURI, err))
	}

	encoded, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("encoding the generator answer: %w", err)
	}

	var output GeneratorOutput
	if err := json.Unmarshal(encoded, &output); err != nil {
		return nil, fmt.Errorf("decoding the generator answer: %w", err)
	}

	switch {
	case len(output.Refusals) > 0 && len(output.Files) > 0:
		return nil, fmt.Errorf("generator %s answered files and refusals, an answer holds only one of them", generatorURI)
	case len(output.Refusals) > 0:
		return nil, call.refuseAsTheGenerator(generatorURI, output.Refusals, documents, output.Reads...)
	case len(output.Files) == 0:
		return nil, fmt.Errorf("generator %s answered no files", generatorURI)
	}

	placed := make([]GeneratedFile, 0, len(output.Files))

	for _, file := range output.Files {
		clean, err := placeAnsweredPath(generatorURI, call.outputDir, file.Path)
		if err != nil {
			return nil, err
		}

		placed = append(placed, GeneratedFile{Path: clean, Content: file.Content})
	}

	if err := checkGeneratedPaths(generatorURI, placed); err != nil {
		return nil, err
	}

	read, err := existingReads(call.files, generatorURI, srcDir, output.Reads)
	if err != nil {
		return nil, err
	}

	written := []string{}

	for _, file := range placed {
		call.files.write(filepath.Join(srcDir, file.Path), []byte(file.Content))

		written = append(written, file.Path)
	}

	if err := checkGeneratedAnswer(call.files, srcDir, generatorURI, output, written); err != nil {
		return nil, err
	}

	return &cellPaths{written: written, read: read}, nil
}

func (c externalCall) refuseTheGenerator(err error) error {
	key := "generator"
	if c.configOnly {
		key = "configGenerator.engine"
	}

	return refuseConfig(c.files, c.srcDir, documenttypes.RuleUnknownEngine, ValidationError{Field: key, Message: err.Error()})
}

func existingReads(files *cellFiles, generatorURI, srcDir string, listed []string) ([]string, error) {
	if listed == nil {
		return nil, nil
	}

	paths := make([]string, 0, len(listed))

	for _, path := range listed {
		if path == "" || filepath.IsAbs(path) {
			return nil, fmt.Errorf("generator %s lists the path %q below reads, write it relative to the engine directory", generatorURI, path)
		}

		full := filepath.Join(srcDir, path)

		found, err := files.exists(full)
		if err != nil {
			return nil, fmt.Errorf("looking for %s, which generator %s lists below reads: %w", path, generatorURI, err)
		}

		if !found {
			return nil, fmt.Errorf("generator %s lists %s below reads, and %s does not exist", generatorURI, path, full)
		}

		paths = append(paths, full)
	}

	return paths, nil
}

func placeAnsweredPath(generatorURI, outputDir, answered string) (string, error) {
	clean := filepath.Clean(answered)
	if escapesEngineDir(clean) {
		return "", fmt.Errorf("generator %s answered a path outside the engine directory: %s", generatorURI, answered)
	}

	if outputDir == "" {
		return clean, nil
	}

	placed := filepath.Clean(filepath.Join(outputDir, clean))
	if escapesEngineDir(placed) {
		return "", fmt.Errorf("generator %s answered a path outside the engine directory: %s", generatorURI, placed)
	}

	return placed, nil
}

func escapesEngineDir(clean string) bool {
	return filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator))
}

const GeneratedCellManifestFile = "zz_generated_cell.yaml"

func checkGeneratedAnswer(files *cellFiles, srcDir, generatorURI string, output GeneratorOutput, written []string) error {
	if err := checkCellManifest(generatorURI, output, written); err != nil {
		return err
	}

	runnablePath := filepath.Join(srcDir, GeneratedRunnableFile)

	recorded, err := ReadGeneratedFiles(files, runnablePath)
	if err != nil {
		return err
	}

	return recordGeneratedFiles(files, runnablePath, append(append([]string{}, recorded...), written...))
}

func sweepStaleGeneratedFiles(files *cellFiles, srcDir string, previous []string) error {
	kept, err := ReadGeneratedFiles(files, filepath.Join(srcDir, GeneratedRunnableFile))
	if err != nil {
		return err
	}

	removeStaleGeneratedFiles(files, srcDir, previous, kept)

	return nil
}

var generatedRootNames = map[string]bool{
	"lib.rs":             true,
	"main.rs":            true,
	"mod.rs":             true,
	"__init__.py":        true,
	"index.ts":           true,
	"Chart.yaml":         true,
	"values.yaml":        true,
	"values.schema.json": true,
}

func checkGeneratedPaths(generatorURI string, placed []GeneratedFile) error {
	for _, file := range placed {
		base := filepath.Base(file.Path)
		if strings.HasPrefix(base, "zz_generated") {
			continue
		}

		if !generatedRootNames[base] {
			return fmt.Errorf(
				"checking the answer of generator %s: %s is not named zz_generated",
				generatorURI, file.Path)
		}

		if !HasGeneratedHeader(file.Content) {
			return fmt.Errorf(
				"checking the answer of generator %s: the generated root %s is missing the generated header",
				generatorURI, file.Path)
		}
	}

	return nil
}

func checkCellManifest(generatorURI string, output GeneratorOutput, written []string) error {
	if !output.Manifest {
		return nil
	}

	for _, path := range written {
		if filepath.Base(path) == GeneratedCellManifestFile {
			return nil
		}
	}

	return fmt.Errorf(
		"checking the answer of generator %s: manifest is true and no %s was answered",
		generatorURI, GeneratedCellManifestFile)
}

func removeStaleGeneratedFiles(files *cellFiles, srcDir string, previous, written []string) {
	kept := map[string]bool{}
	for _, path := range written {
		kept[path] = true
	}

	for _, path := range previous {
		if kept[path] {
			continue
		}

		if !removableGeneratedPath(files, srcDir, path) {
			log.Printf("forge-dev: skipped the recorded entry %s, it is not removable, it must be named zz_generated or be a generated root carrying the generated header, and stay inside the engine directory", path)

			continue
		}

		files.remove(filepath.Join(srcDir, path))

		files.note("forge-dev: removed the stale generated file %s", path)
	}
}

func removableGeneratedPath(files *cellFiles, srcDir, path string) bool {
	clean := filepath.Clean(path)
	if escapesEngineDir(clean) {
		return false
	}

	base := filepath.Base(clean)
	if strings.HasPrefix(base, "zz_generated") {
		return true
	}

	if !generatedRootNames[base] {
		return false
	}

	raw, err := files.read(filepath.Join(srcDir, clean))
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}

	return err == nil && HasGeneratedHeader(string(raw))
}

func recordGeneratedFiles(files *cellFiles, runnablePath string, written []string) error {
	raw, err := files.read(runnablePath)
	if err != nil {
		return fmt.Errorf("reading the runnable manifest %s: %w", runnablePath, err)
	}

	body := strings.TrimRight(stripFilesBlock(string(raw)), "\n") + "\nfiles:\n"
	for _, path := range written {
		body += "  - " + path + "\n"
	}

	files.write(runnablePath, []byte(body))

	return nil
}

func stripFilesBlock(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "files:" {
			return strings.Join(lines[:i], "\n")
		}
	}

	return text
}

func ReadGeneratedFiles(files *cellFiles, runnablePath string) ([]string, error) {
	raw, err := files.read(runnablePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, fmt.Errorf("reading the runnable manifest %s: %w", runnablePath, err)
	}

	var recorded struct {
		Files []string `yaml:"files"`
	}

	if err := yaml.Unmarshal(raw, &recorded); err != nil {
		return nil, fmt.Errorf("parsing the runnable manifest %s: %w", runnablePath, err)
	}

	return recorded.Files, nil
}
