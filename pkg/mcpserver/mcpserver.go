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

package mcpserver

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/alexandremahdhaoui/forge/pkg/mcputil"
)

type Server struct {
	server *mcp.Server
}

func New(name, version string) *Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    name,
		Version: version,
	}, &mcp.ServerOptions{
		Capabilities: &mcp.ServerCapabilities{
			Tools: &mcp.ToolCapabilities{
				ListChanged: false,
			},
		},
	})

	return &Server{
		server: server,
	}
}

func RegisterTool[In any](s *Server, tool *mcp.Tool, handler func(context.Context, *mcp.CallToolRequest, In) (*mcp.CallToolResult, any, error)) {
	mcp.AddTool(s.server, tool, handler)
}

func (s *Server) Run(ctx context.Context) error {
	return logged(s.server.Run(ctx, mcputil.EngineStreams(os.Stdin, stdoutReservedForTheProtocol())))
}

func (s *Server) RunForAgents(ctx context.Context) error {
	err := s.server.Run(ctx, mcputil.AgentStreams(os.Stdin, stdoutReservedForTheProtocol()))
	if err != nil && strings.Contains(err.Error(), "maximum line length") {
		err = fmt.Errorf("a line of the agent has more than %d bytes: %w", mcputil.LongestLineOfAnAgent, err)
	}

	return logged(err)
}

func logged(err error) error {
	if err != nil {
		log.Printf("MCP server failed: %v", err)
	}

	return err
}

func stdoutReservedForTheProtocol() *os.File {
	protocol := os.Stdout
	os.Stdout = os.Stderr

	return protocol
}

func (s *Server) RunDefault() error {
	return s.Run(context.Background())
}
