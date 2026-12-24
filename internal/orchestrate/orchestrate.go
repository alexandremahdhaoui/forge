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

package orchestrate

// MCPCaller is a function type for calling MCP engines.
// It abstracts the actual MCP communication so orchestrators can be tested
// with mock implementations.
// Updated to support go run: accepts (command, args, toolName, params)
type MCPCaller func(command string, args []string, toolName string, params interface{}) (interface{}, error)

// EngineResolver is a function type for resolving engine URIs to command and args.
// It handles both direct URIs (e.g., "forge://go-build") and alias URIs (e.g., "alias://my-builder").
// Updated to return (command, args, error) to support go run.
type EngineResolver func(engineURI string) (command string, args []string, err error)
