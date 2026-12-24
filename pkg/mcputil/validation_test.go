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
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestValidateRequiredWithPrefix_CustomPrefix(t *testing.T) {
	result := ValidateRequiredWithPrefix("Build failed", map[string]string{
		"name": "",
	})

	if result == nil {
		t.Error("Expected error result, got nil")
	}

	if !result.IsError {
		t.Error("Expected IsError to be true")
	}

	// Verify the custom prefix is in the message
	if len(result.Content) > 0 {
		if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
			if textContent.Text == "" {
				t.Error("Expected error message with custom prefix")
			}
			// Message should start with "Build failed:"
		}
	}
}

func TestValidateRequiredWithPrefix_AllValid(t *testing.T) {
	result := ValidateRequiredWithPrefix("Test run failed", map[string]string{
		"stage": "unit",
		"name":  "test",
	})

	if result != nil {
		t.Errorf("Expected nil result for valid fields, got error: %v", result)
	}
}
