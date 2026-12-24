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
	"strings"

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

	for i, address := range input.Addresses {
		answer := EngineDocument{Address: address}

		text, err := documentOf(address, &config)
		if strings.HasPrefix(address, "alias://") && errOfConfig != nil {
			err = fmt.Errorf("reading the alias %s: %w", address, errOfConfig)
		}

		if err != nil {
			answer.Refusal = err.Error()
		} else {
			answer.Document = text
		}

		output.Documents[i] = answer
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

type engineDocuments struct {
	spec     *forge.Spec
	read     map[string]*documenttypes.Document
	refused  map[string]error
	warnings []error
}

func newEngineDocuments(spec *forge.Spec) *engineDocuments {
	return &engineDocuments{spec: spec, read: map[string]*documenttypes.Document{}, refused: map[string]error{}}
}

func (d *engineDocuments) of(address string) (*documenttypes.Document, error) {
	if document, known := d.read[address]; known {
		return document, d.refused[address]
	}

	text, err := documentOf(address, d.spec)

	switch {
	case err == nil:
		d.read[address] = documentcontroller.ReadDocument(address, text)
	case errors.Is(err, enginedocumentadapter.ErrNoDocument):
		d.read[address] = &documenttypes.Document{Address: address, Schemas: map[string]*documenttypes.Schema{"Spec": {}}}

		if !errors.Is(err, errSeveralEngines) {
			d.warnings = append(d.warnings, err)
		}
	default:
		d.read[address] = nil
		d.refused[address] = fmt.Errorf("%w. %s", err, envFileDidNotRun(d.spec))
	}

	return d.read[address], d.refused[address]
}
