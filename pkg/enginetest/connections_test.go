//go:build unit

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

package enginetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestForgeOpensEachConnectionInOnePlace(t *testing.T) {
	assert.Greater(t, TestEveryConnection(t, "../.."), 100)
}

func TestAnOwnConnectionIsFound(t *testing.T) {
	const (
		plain   = "package main\n\nimport \"github.com/modelcontextprotocol/go-sdk/mcp\"\n\n"
		renamed = "package main\n\nimport sdk \"github.com/modelcontextprotocol/go-sdk/mcp\"\n\n"
		foreign = "package main\n\nimport \"example.com/mcp\"\n\n"
	)

	for text, want := range map[string]int{
		plain + "var a = &mcp.CommandTransport{}\n":                       1,
		plain + "var a, b = mcp.IOTransport{}, new(mcp.StdioTransport)\n": 2,
		renamed + "var a = &sdk.StdioTransport{}\n":                       1,
		plain + "var a = mcp.NewClient(nil, nil)\n":                       0,
		foreign + "var a = &mcp.CommandTransport{}\n":                     0,
		plain + "var a = &mcp.CommandTransport{MaxLineLength: -1}\n":      0,
		plain + "var a = &mcp.IOTransport{MaxLineLength: unlimited}\n":    0,
		plain + "var a = &mcp.CommandTransport{MaxLineLength: 1024}\n":    1,
		plain + "var a = &mcp.CommandTransport{Command: nil}\n":           1,
	} {
		assert.Len(t, ownConnections(t, "main.go", text), want, text)
	}
}
