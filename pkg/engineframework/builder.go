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

package engineframework

import (
	"context"
	"fmt"
	"log"

	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcpserver"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type BuilderFunc func(ctx context.Context, input mcptypes.BuildInput) ([]forge.Artifact, error)

type BuilderConfig struct {
	Name         string
	Version      string
	BuildFunc    BuilderFunc
	Capabilities Capabilities
}

func RegisterBuilderTools(server *mcpserver.Server, config BuilderConfig) error {
	mcpserver.RegisterTool(server, &mcp.Tool{
		Name:        "build",
		Description: fmt.Sprintf("Build a single artifact using %s. Called by forge with parameters from forge.yaml build[] entries.", config.Name),
	}, makeBuildHandler(config))

	mcpserver.RegisterTool(server, &mcp.Tool{
		Name:        "buildBatch",
		Description: fmt.Sprintf("Build multiple artifacts in a single batch call using %s. Forge uses this when multiple forge.yaml build[] entries share the same engine.", config.Name),
	}, makeBatchBuildHandler(config))

	return nil
}

func makeBuildHandler(config BuilderConfig) func(context.Context, *mcp.CallToolRequest, mcptypes.BuildInput) (*mcp.CallToolResult, any, error) {
	return func(ctx context.Context, req *mcp.CallToolRequest, input mcptypes.BuildInput) (*mcp.CallToolResult, any, error) {
		log.Printf("Building %s using %s", input.Name, config.Name)

		if result := mcputil.ValidateRequiredWithPrefix("Build failed", map[string]string{
			"name":   input.Name,
			"engine": input.Engine,
		}); result != nil {
			return result, nil, nil
		}

		if err := RefusePlatforms(config.Name, config.Capabilities, input.Platforms); err != nil {
			return mcputil.ErrorResult(fmt.Sprintf("Build failed: %v", err)), nil, nil
		}

		if err := RefuseFrozen(config.Name, config.Capabilities, input.Frozen); err != nil {
			return mcputil.ErrorResult(fmt.Sprintf("Build failed: %v", err)), nil, nil
		}

		artifacts, err := config.BuildFunc(ctx, input)
		if err != nil {
			return mcputil.ErrorResult(fmt.Sprintf("Build failed: %v", err)), nil, nil
		}

		for _, artifact := range artifacts {
			if err := artifact.Validate(); err != nil {
				return mcputil.ErrorResult(fmt.Sprintf("Build failed: %s answered an invalid artifact: %v", config.Name, err)), nil, nil
			}
		}

		result, returned := mcputil.SuccessResultWithArtifact(
			fmt.Sprintf("Build succeeded: %s (%d artifact(s))", input.Name, len(artifacts)),
			mcptypes.BuildOutput{Artifacts: artifacts},
		)
		return result, returned, nil
	}
}

func makeBatchBuildHandler(config BuilderConfig) func(context.Context, *mcp.CallToolRequest, mcptypes.BatchBuildInput) (*mcp.CallToolResult, any, error) {
	return func(ctx context.Context, req *mcp.CallToolRequest, input mcptypes.BatchBuildInput) (*mcp.CallToolResult, any, error) {
		log.Printf("Building %d artifacts in batch using %s", len(input.Specs), config.Name)

		singleBuildHandler := makeBuildHandler(config)

		outputs, errorMsgs := mcputil.HandleBatchBuild(ctx, input.Specs, func(ctx context.Context, spec mcptypes.BuildInput) (*mcp.CallToolResult, any, error) {
			return singleBuildHandler(ctx, req, spec)
		})

		artifacts := []any{}

		for _, out := range outputs {
			if output, ok := out.(mcptypes.BuildOutput); ok {
				for _, artifact := range output.Artifacts {
					artifacts = append(artifacts, artifact)
				}
			}
		}

		result, returnedArtifacts := mcputil.FormatBatchResult("artifacts", artifacts, errorMsgs)
		return result, returnedArtifacts, nil
	}
}
