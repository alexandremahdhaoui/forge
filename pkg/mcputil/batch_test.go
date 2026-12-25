//go:build unit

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

package mcputil

import (
	"context"
	"errors"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type testSpec struct {
	Name       string
	ShouldFail bool
}

func TestHandleBatchBuild_AllSuccess(t *testing.T) {
	specs := []testSpec{
		{Name: "spec1", ShouldFail: false},
		{Name: "spec2", ShouldFail: false},
		{Name: "spec3", ShouldFail: false},
	}

	handler := func(ctx context.Context, spec testSpec) (*mcp.CallToolResult, any, error) {
		if spec.ShouldFail {
			return ErrorResult("failed"), nil, nil
		}
		return SuccessResult("success"), spec.Name + "-artifact", nil
	}

	artifacts, errorMsgs := HandleBatchBuild(context.Background(), specs, handler)

	if len(artifacts) != 3 {
		t.Errorf("Expected 3 artifacts, got %d", len(artifacts))
	}
	if len(errorMsgs) != 0 {
		t.Errorf("Expected 0 errors, got %d: %v", len(errorMsgs), errorMsgs)
	}
}

func TestHandleBatchBuild_AllFailures(t *testing.T) {
	specs := []testSpec{
		{Name: "spec1", ShouldFail: true},
		{Name: "spec2", ShouldFail: true},
	}

	handler := func(ctx context.Context, spec testSpec) (*mcp.CallToolResult, any, error) {
		return ErrorResult("build failed"), nil, nil
	}

	artifacts, errorMsgs := HandleBatchBuild(context.Background(), specs, handler)

	if len(artifacts) != 0 {
		t.Errorf("Expected 0 artifacts, got %d", len(artifacts))
	}
	if len(errorMsgs) != 2 {
		t.Errorf("Expected 2 errors, got %d", len(errorMsgs))
	}
}

func TestHandleBatchBuild_MixedResults(t *testing.T) {
	specs := []testSpec{
		{Name: "spec1", ShouldFail: false},
		{Name: "spec2", ShouldFail: true},
		{Name: "spec3", ShouldFail: false},
		{Name: "spec4", ShouldFail: true},
	}

	handler := func(ctx context.Context, spec testSpec) (*mcp.CallToolResult, any, error) {
		if spec.ShouldFail {
			return ErrorResult("failed"), nil, nil
		}
		return SuccessResult("success"), spec.Name + "-artifact", nil
	}

	artifacts, errorMsgs := HandleBatchBuild(context.Background(), specs, handler)

	if len(artifacts) != 2 {
		t.Errorf("Expected 2 artifacts, got %d", len(artifacts))
	}
	if len(errorMsgs) != 2 {
		t.Errorf("Expected 2 errors, got %d", len(errorMsgs))
	}
}

func TestHandleBatchBuild_EmptySpecs(t *testing.T) {
	specs := []testSpec{}

	handler := func(ctx context.Context, spec testSpec) (*mcp.CallToolResult, any, error) {
		return SuccessResult("success"), "artifact", nil
	}

	artifacts, errorMsgs := HandleBatchBuild(context.Background(), specs, handler)

	if len(artifacts) != 0 {
		t.Errorf("Expected 0 artifacts, got %d", len(artifacts))
	}
	if len(errorMsgs) != 0 {
		t.Errorf("Expected 0 errors, got %d", len(errorMsgs))
	}
}

func TestHandleBatchBuild_HandlerReturnsError(t *testing.T) {
	specs := []testSpec{{Name: "spec1"}}

	handler := func(ctx context.Context, spec testSpec) (*mcp.CallToolResult, any, error) {
		return nil, nil, errors.New("handler error")
	}

	artifacts, errorMsgs := HandleBatchBuild(context.Background(), specs, handler)

	if len(artifacts) != 0 {
		t.Errorf("Expected 0 artifacts, got %d", len(artifacts))
	}
	if len(errorMsgs) != 1 {
		t.Errorf("Expected 1 error, got %d", len(errorMsgs))
	}
	if errorMsgs[0] != "handler error" {
		t.Errorf("Expected error message 'handler error', got '%s'", errorMsgs[0])
	}
}

func TestFormatBatchResult_WithErrors(t *testing.T) {
	artifacts := []any{"artifact1"}
	errorMsgs := []string{"error1", "error2"}

	result, returnedArtifacts := FormatBatchResult("binaries", artifacts, errorMsgs)

	if !result.IsError {
		t.Error("Expected IsError to be true")
	}

	// returnedArtifacts is now a BatchResult object, not a bare array
	batchResult, ok := returnedArtifacts.(BatchResult)
	if !ok {
		t.Fatalf("Expected returnedArtifacts to be BatchResult, got %T", returnedArtifacts)
	}
	if len(batchResult.Artifacts) != 1 {
		t.Errorf("Expected 1 artifact in BatchResult, got %d", len(batchResult.Artifacts))
	}
	if batchResult.Count != 1 {
		t.Errorf("Expected Count to be 1, got %d", batchResult.Count)
	}
	if want := "Batch build completed with errors:\nerror1\nerror2"; batchResult.Summary != want {
		t.Errorf("each error stands on its own line, got %q", batchResult.Summary)
	}
}

func TestFormatBatchResult_Success(t *testing.T) {
	artifacts := []any{"artifact1", "artifact2"}
	errorMsgs := []string{}

	result, returnedArtifacts := FormatBatchResult("containers", artifacts, errorMsgs)

	if result.IsError {
		t.Error("Expected IsError to be false")
	}

	// returnedArtifacts is now a BatchResult object, not a bare array
	batchResult, ok := returnedArtifacts.(BatchResult)
	if !ok {
		t.Fatalf("Expected returnedArtifacts to be BatchResult, got %T", returnedArtifacts)
	}
	if len(batchResult.Artifacts) != 2 {
		t.Errorf("Expected 2 artifacts in BatchResult, got %d", len(batchResult.Artifacts))
	}
	if batchResult.Count != 2 {
		t.Errorf("Expected Count to be 2, got %d", batchResult.Count)
	}
}
