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
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/internal/adapter/enginedocumentadapter"
	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type DocumentsInput struct {
	Addresses []string `json:"addresses" jsonschema:"Addresses of engines as forge.yaml writes them, for example forge://go-build or alias://setup"`
	CWD       string   `json:"cwd,omitempty" jsonschema:"Absolute or relative path to the project directory containing forge.yaml. Overrides the server working directory."`
}

type EngineDocument struct {
	Address  string `json:"address"`
	Document string `json:"document,omitempty"`
	Refusal  string `json:"refusal,omitempty"`
}

type DocumentsOutput struct {
	Documents []EngineDocument `json:"documents"`
}

var errSeveralEngines = fmt.Errorf("%w of its own, because the alias starts several engines", enginedocumentadapter.ErrNoDocument)

func handleDocumentsTool(ctx context.Context, _ *mcp.CallToolRequest, input DocumentsInput) (*mcp.CallToolResult, any, error) {
	cleanup, err := setupCWD(ctx, input.CWD)
	if err != nil {
		return mcputil.ErrorResult(err.Error()), nil, nil
	}
	defer cleanup()

	if _, err := allowlist.Directory("."); err != nil {
		return mcputil.ErrorResult(fmt.Sprintf("forge starts no engine here: %v", err)), nil, nil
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

	result, artifact := mcputil.SuccessResultWithArtifact(fmt.Sprintf("Answered for %d address(es)", len(output.Documents)), output)

	return result, artifact, nil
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

type engineDocuments struct {
	documents map[string]*documenttypes.Document
	refused   map[string]error
	warnings  []string
}

func readEngineDocuments(spec *forge.Spec) *engineDocuments {
	d := &engineDocuments{documents: map[string]*documenttypes.Document{}, refused: map[string]error{}}
	texts := readTexts(addressesIn(spec), spec)

	for _, address := range slices.Sorted(maps.Keys(texts)) {
		switch text, err := texts[address].text, texts[address].err; {
		case err == nil:
			d.documents[address] = documentcontroller.ReadDocument(address, text)
		case errors.Is(err, enginedocumentadapter.ErrNoDocument):
			d.documents[address] = &documenttypes.Document{Address: address, Schemas: map[string]*documenttypes.Schema{"Spec": {}}}

			if !errors.Is(err, errSeveralEngines) {
				d.warnings = append(d.warnings, err.Error())
			}
		default:
			d.refused[address] = fmt.Errorf("%w. %s", err, envFileDidNotRun(spec))
		}
	}

	return d
}

func (d *engineDocuments) of(address string) (*documenttypes.Document, error) {
	if document, read := d.documents[address]; read {
		return document, nil
	}

	return nil, cmp.Or(d.refused[address], fmt.Errorf("the address %q names no engine", address))
}
