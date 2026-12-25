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

package engineframework

import (
	"context"
	"fmt"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type Description struct {
	Name         string
	Kind         string
	Document     string
	Capabilities *Capabilities
	Check        func(mcptypes.ConfigValidateInput) *mcptypes.ConfigValidateOutput
	Provides     func(mcptypes.ConfigValidateInput) ([]forge.ProvidedName, error)
}

func RegisterDescriptionTools(server *mcpserver.Server, engine Description) {
	mcpserver.RegisterTool(server, &mcp.Tool{
		Name:        mcptypes.OpenAPITool,
		Description: fmt.Sprintf("Return the OpenAPI document that describes the spec of %s.", engine.Name),
	}, engine.answerOpenAPI)

	mcpserver.RegisterTool(server, &mcp.Tool{
		Name:        "config-validate",
		Description: fmt.Sprintf("Check one spec for %s and return every mistake.", engine.Name),
	}, engine.answerConfigValidate)
}

func (d Description) answerOpenAPI(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
	return nil, mcptypes.OpenAPIOutput{Document: d.Document}, nil
}

func (d Description) answerConfigValidate(_ context.Context, _ *mcp.CallToolRequest, input mcptypes.ConfigValidateInput) (*mcp.CallToolResult, any, error) {
	output := d.validate(input)

	message := "Configuration is valid"
	if !output.Valid {
		message = fmt.Sprintf("Configuration validation failed with %d error(s)", len(output.Errors))
	}

	result, answer := mcputil.SuccessResultWithArtifact(message, output)

	return result, answer, nil
}

func (d Description) validate(input mcptypes.ConfigValidateInput) *mcptypes.ConfigValidateOutput {
	output := ValidateSpec(d.Document, input.Spec)
	output.Kind = d.Kind

	if d.Capabilities != nil {
		output.Capabilities = d.Capabilities.Declaration()

		if len(input.Platforms) > 0 {
			if err := RefusePlatforms(d.Name, *d.Capabilities, input.Platforms); err != nil {
				output.Errors = append(output.Errors, mcptypes.ValidationError{Field: "platforms", Message: err.Error()})
			}
		}
	}

	if d.Check != nil {
		checked := d.Check(input)
		output.Errors = append(output.Errors, checked.Errors...)
		output.Warnings = append(output.Warnings, checked.Warnings...)
	}

	callerKnowsTheProject := input.DirectoryParams != nil
	if d.Provides != nil && callerKnowsTheProject && len(output.Errors) == 0 {
		names, err := d.Provides(input)
		if err != nil {
			output.Errors = append(output.Errors, mcptypes.ValidationError{Field: "spec", Message: err.Error()})
		} else {
			output.Provides = append([]forge.ProvidedName{}, names...)
		}
	}

	output.Valid = len(output.Errors) == 0

	return output
}
