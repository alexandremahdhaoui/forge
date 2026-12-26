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

package main

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/api"
	"github.com/alexandremahdhaoui/forge/internal/adapter/enginedocumentadapter"
	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type DocumentsInput struct {
	Addresses []string `json:"addresses,omitempty" jsonschema:"Addresses of engines as forge.yaml writes them, for example forge://go-build or alias://setup"`
	Files     []string `json:"files,omitempty" jsonschema:"Paths of files whose document you need, for example forge.yaml, forge-dev.yaml or the wiring file of a cell"`
	CWD       string   `json:"cwd,omitempty" jsonschema:"Absolute or relative path to the project directory containing forge.yaml. Overrides the server working directory."`
}

type EngineDocument struct {
	Address  string `json:"address"`
	Document string `json:"document,omitempty"`
	Refusal  string `json:"refusal,omitempty"`
}

type FileDocument struct {
	File     string `json:"file"`
	Document string `json:"document,omitempty"`
	Schema   string `json:"schema,omitempty"`
	Refusal  string `json:"refusal,omitempty"`
}

type DocumentsOutput struct {
	Documents []EngineDocument `json:"documents"`
	Files     []FileDocument   `json:"files,omitempty"`
}

var errSeveralEngines = fmt.Errorf("%w of its own, because the alias starts several engines", enginedocumentadapter.ErrNoDocument)

func handleDocumentsTool(ctx context.Context, _ *mcp.CallToolRequest, input DocumentsInput) (*mcp.CallToolResult, any, error) {
	cleanup, err := setupCWD(ctx, input.CWD)
	if err != nil {
		return mcputil.ErrorResult(err.Error()), nil, nil
	}
	defer cleanup()

	_, denied := allowlist.Directory(".")
	if denied != nil && len(input.Addresses) > 0 {
		return mcputil.ErrorResult(fmt.Sprintf("forge starts no engine here: %v", denied)), nil, nil
	}

	if err := installEngineRegistry(); err != nil {
		return mcputil.ErrorResult(err.Error()), nil, nil
	}

	config, errOfConfig := loadConfig()
	output := DocumentsOutput{Documents: make([]EngineDocument, len(input.Addresses))}
	texts := readTexts(input.Addresses, &config)

	for i, address := range input.Addresses {
		text, err := texts[address].text, texts[address].err
		if strings.HasPrefix(address, "alias://") && errOfConfig != nil {
			err = fmt.Errorf("reading the alias %s: %w", address, errOfConfig)
		}

		output.Documents[i] = EngineDocument{Address: address, Document: text}
		if err != nil {
			output.Documents[i] = EngineDocument{Address: address, Refusal: err.Error()}
		}
	}

	for _, path := range input.Files {
		output.Files = append(output.Files, documentOfFile(path, denied))
	}

	message := fmt.Sprintf("Answered for %d address(es) and %d file(s)", len(output.Documents), len(output.Files))
	result, artifact := mcputil.SuccessResultWithArtifact(message, output)

	return result, artifact, nil
}

func documentOfFile(path string, denied error) FileDocument {
	switch filepath.Base(path) {
	case forge.ConfigPath:
		return FileDocument{File: path, Document: api.Forge, Schema: "Spec"}
	case cellFileName:
		return FileDocument{File: path, Document: api.ForgeDev, Schema: "Config"}
	}

	var cells []cellOfFile

	config, errOfConfig := loadConfig()
	if errOfConfig == nil {
		cells, _ = cellsThatRead(resolvedPath(path), &config)
	}

	at := slices.IndexFunc(cells, func(cell cellOfFile) bool { return cell.isWiring && cell.generator != "" })
	if at < 0 {
		return FileDocument{File: path, Refusal: "no OpenAPI document describes this file"}
	}

	if denied != nil {
		return FileDocument{File: path, Refusal: fmt.Sprintf("forge starts no engine here: %v", denied)}
	}

	text, err := documentOf(cells[at].generator, nil)
	if err != nil {
		return FileDocument{File: path, Refusal: err.Error()}
	}

	return FileDocument{File: path, Document: text}
}

func documentOf(address string, spec *forge.Spec) (string, error) {
	if alias, isAlias := strings.CutPrefix(address, "alias://"); isAlias {
		resolved, err := resolveEngineAlias(alias, spec)
		if err != nil {
			return "", err
		}

		if resolved == address {
			return "", fmt.Errorf("the engine %s: %w", address, errSeveralEngines)
		}

		address = resolved
	}

	return enginedocumentadapter.Read(callInProgress, address, getVersion())
}

type textOfDocument struct {
	text string
	err  error
}

func readTexts(addresses []string, spec *forge.Spec) map[string]textOfDocument {
	different := slices.Compact(slices.Sorted(slices.Values(addresses)))
	texts := make([]textOfDocument, len(different))

	var readers sync.WaitGroup
	for i, address := range different {
		readers.Go(func() { texts[i].text, texts[i].err = documentOf(address, spec) })
	}

	readers.Wait()

	byAddress := map[string]textOfDocument{}
	for i, address := range different {
		byAddress[address] = texts[i]
	}

	return byAddress
}

func addressesIn(spec *forge.Spec) []string {
	var addresses []string

	for _, entry := range spec.Build {
		addresses = append(addresses, entry.Engine)
	}

	for _, stage := range spec.Test {
		addresses = append(addresses, stage.Runner, stage.Testenv)
	}

	for _, alias := range spec.Engines {
		for _, item := range alias.Builder {
			addresses = append(addresses, item.Engine)
		}

		for _, item := range alias.Testenv {
			addresses = append(addresses, item.Engine)
		}
	}

	return slices.DeleteFunc(addresses, func(address string) bool { return address == "" })
}

var filterOfTestenv = regexp.MustCompile(`^engines\[\d+\]\.testenv\[\d+\]\.spec\.` + keyOfTestenv + `$`)

func refuseMistakes(path, text string, spec *forge.Spec, notAsked ...string) (warnings []string, err error) {
	documents := readEngineDocuments(spec, notAsked)
	findings := findingsOf(forge.RefuseText(path, text, documents.of))
	findings = append(findings, documents.mistakesBelowAliases(path, text, spec, findings)...)
	findings = append(findings, documents.absentSpecs(path, text, spec)...)
	findings = slices.DeleteFunc(findings, func(finding documenttypes.Finding) bool {
		isFilter := finding.Rule == documenttypes.RuleUnknownKey && filterOfTestenv.MatchString(finding.Field)

		return isFilter || finding.Message == errNotAsked.Error()
	})
	findings = documents.withOneFindingForEachFailedDownload(findings)

	if len(findings) == 0 {
		return documents.warnings, nil
	}

	return documents.warnings, &documentcontroller.Refusal{Findings: documentcontroller.Sorted(findings)}
}

func findingsOf(err error) []documenttypes.Finding {
	var refusal *documentcontroller.Refusal
	if errors.As(err, &refusal) {
		return refusal.Findings
	}

	return nil
}

func (d *engineDocuments) mistakesBelowAliases(path, text string, spec *forge.Spec, known []documenttypes.Finding) []documenttypes.Finding {
	var findings []documenttypes.Finding

	for _, config := range spec.Engines {
		if len(config.Builder) < 2 {
			continue
		}

		alias := "alias://" + config.Alias

		for _, item := range config.Builder {
			document, read := d.documents[item.Engine]
			if !read || len(item.Spec) > 0 {
				continue
			}

			below := findingsOf(forge.RefuseText(path, text, func(address string) (*documenttypes.Document, error) {
				if address == alias {
					return document, nil
				}

				return d.of(address)
			}))

			for _, finding := range below {
				if !slices.Contains(known, finding) {
					finding.Message = fmt.Sprintf("%s passes this spec to %s: %s", alias, item.Engine, finding.Message)
					findings = append(findings, finding)
				}
			}
		}
	}

	return findings
}

func (d *engineDocuments) absentSpecs(path, text string, spec *forge.Spec) []documenttypes.Finding {
	var findings []documenttypes.Finding

	for _, ref := range everyEngineOf(spec) {
		document, read := d.documents[ref.URI]
		if !read || len(ref.Spec) > 0 || document.Schemas["Spec"] == nil {
			continue
		}

		key, reason := "spec", "%s requires a spec: "
		if ref.SpecType == "testenv" {
			key, reason = "", "%s gets no spec as the testenv of a stage: "
		}

		entry, absent := documentcontroller.EntryWithout(key, path, text, ref.Steps...)
		if !absent {
			continue
		}

		for _, mistake := range documentcontroller.CheckValue(document, "Spec", map[string]any{}) {
			if mistake.Path == "" {
				entry.Message = fmt.Sprintf(reason, ref.URI) + mistake.Message
				mistake = entry
			}

			findings = append(findings, mistake)
		}
	}

	return findings
}

var errNotAsked = errors.New("this command asks only one engine")

type engineDocuments struct {
	spec      *forge.Spec
	documents map[string]*documenttypes.Document
	refused   map[string]error
	missing   failedDownloads
	warnings  []string
}

func readEngineDocuments(spec *forge.Spec, notAsked []string) *engineDocuments {
	d := &engineDocuments{spec: spec, documents: map[string]*documenttypes.Document{}, refused: map[string]error{}, missing: failedDownloads{}}

	for _, address := range notAsked {
		d.refused[address] = errNotAsked
	}

	texts := readTexts(addressesIn(spec), spec)
	for _, address := range slices.Sorted(maps.Keys(texts)) {
		d.keep(address, texts[address])
	}

	return d
}

func (d *engineDocuments) keep(address string, answer textOfDocument) {
	switch err := answer.err; {
	case err == nil:
		d.documents[address] = documentcontroller.ReadDocument(address, answer.text)
	case errors.Is(err, enginedocumentadapter.ErrNoDocument):
		d.documents[address] = &documenttypes.Document{Address: address, Schemas: map[string]*documenttypes.Schema{"Spec": {}}}

		if !errors.Is(err, errSeveralEngines) {
			d.warnings = append(d.warnings, err.Error())
		}
	case errors.Is(err, engineresolver.ErrProtocol), d.missing.add(address, err):
		d.refused[address] = err
	default:
		d.refused[address] = fmt.Errorf("%w. %s", err, envFileDidNotRun(d.spec))
	}
}

func (d *engineDocuments) of(address string) (*documenttypes.Document, error) {
	_, read := d.documents[address]
	if !read && d.refused[address] == nil {
		d.keep(address, documentBelowAnEngine(address))
	}

	return d.documents[address], d.refused[address]
}

func documentBelowAnEngine(address string) textOfDocument {
	if strings.HasPrefix(address, "alias://") {
		return textOfDocument{err: fmt.Errorf("%w: the spec of an engine cannot name %s, because the engine does not know the aliases of forge.yaml. Write the forge:// address behind the alias",
			engineresolver.ErrProtocol, allowlist.WithoutLogin(address))}
	}

	text, err := enginedocumentadapter.ReadBelowAnEngine(callInProgress, address, getVersion())

	return textOfDocument{text: text, err: err}
}
