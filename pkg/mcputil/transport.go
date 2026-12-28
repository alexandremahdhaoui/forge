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

package mcputil

import (
	"io"
	"os/exec"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	LongestLineOfAnAgent = mcp.DefaultMaxLineLength

	withoutALimit = -1
)

func EngineCommand(command *exec.Cmd) *mcp.CommandTransport {
	return &mcp.CommandTransport{Command: command, MaxLineLength: withoutALimit}
}

func EngineStreams(input io.ReadCloser, output io.WriteCloser) *mcp.IOTransport {
	return &mcp.IOTransport{Reader: input, Writer: output, MaxLineLength: withoutALimit}
}

func AgentStreams(input io.ReadCloser, output io.WriteCloser) *mcp.IOTransport {
	return &mcp.IOTransport{Reader: input, Writer: output, MaxLineLength: LongestLineOfAnAgent}
}
