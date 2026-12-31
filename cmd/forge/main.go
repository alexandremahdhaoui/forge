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

package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/engineversion"
)

var (
	Version        = "dev"
	CommitSHA      = "unknown"
	BuildTimestamp = "unknown"
)

var versionInfo *engineversion.Info

var cwdOverride string

var skipWorkspaceResolution bool

func init() {
	versionInfo = engineversion.New("forge")
	versionInfo.Version = Version
	versionInfo.CommitSHA = CommitSHA
	versionInfo.BuildTimestamp = BuildTimestamp
}

func getVersion() string {
	v, _, _ := versionInfo.Get()
	return v
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	if err := startDirectory.Enter(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	verb, rest := splitLeadingFlags(os.Args[1:])

	if verb == "" {
		printUsage()
		os.Exit(1)
	}

	if err := refuseRemovedCommand(verb); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	applyCwdOverride()

	if err, handled := delegate(verb, rest); handled {
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		return
	}

	args := parseGlobalFlags(append([]string{verb}, rest...))

	if len(args) < 1 {
		printUsage()
		os.Exit(1)
	}

	applyCwdOverride()

	if err := resolveWorkspace(); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: workspace resolution failed: %v\n", err)
	}

	if err := installEngineRegistry(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	command := args[0]
	cmdArgs := args[1:]

	if startsPrograms(command, cmdArgs) {
		if err := loadProject(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	switch command {
	case "--mcp":
		if err := runMCPServer(); err != nil {
			log.Printf("MCP server error: %v", err)
			os.Exit(1)
		}
	case "build":
		if err := runBuild(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "test":
		if err := runTest(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "test-all":
		if _, err := runTestAll(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "run":
		if err := runRun(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "clone":
		if err := runClone(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "docs":
		if err := runDocs(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "config":
		if err := runConfig(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "list":
		if err := runList(cmdArgs); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	case "version", "--version", "-v":
		versionInfo.Print()
	case "help", "--help", "-h":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", command)
		printUsage()
		os.Exit(1)
	}
}

func splitLeadingFlags(args []string) (string, []string) {
	for i := 0; i < len(args); i++ {
		arg := args[i]

		if !strings.HasPrefix(arg, "-") {
			return arg, args[i+1:]
		}

		words := readGlobalFlag(args[i:])
		if words == 0 {
			return arg, args[i+1:]
		}

		i += words - 1
	}

	return "", nil
}

func readGlobalFlag(args []string) (words int) {
	name, value, isJoined := strings.Cut(args[0], "=")

	switch {
	case name == "--config":
		fmt.Fprintln(os.Stderr, `Error: unknown flag "--config", choose the directory of the project with --cwd`)
		os.Exit(1)
	case args[0] == "--skip-workspace-resolution":
		skipWorkspaceResolution = true

		return 1
	case name != "--cwd":
		return 0
	}

	words = 1
	if !isJoined && len(args) > 1 {
		value, words = args[1], 2
	}

	if value == "" {
		fmt.Fprintln(os.Stderr, "Error: --cwd requires a path argument")
		os.Exit(1)
	}

	cwdOverride = value

	return words
}

func applyCwdOverride() {
	if cwdOverride == "" {
		return
	}

	if err := enterDirectory(cwdOverride); err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot change to --cwd directory %q: %v\n", cwdOverride, err)
		os.Exit(1)
	}

	cwdOverride = ""
}

func parseGlobalFlags(args []string) []string {
	result := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(result, args[i:]...)
		}

		words := readGlobalFlag(args[i:])
		if words == 0 {
			result = append(result, args[i])

			continue
		}

		i += words - 1
	}

	return result
}

func printUsage() {
	fmt.Println(`forge - build, test and run through one front door

Usage:
  forge [global flags] <command> [args...]

Build and test (this repo's forge.yaml):
  build [artifact]                Build every artifact, or one; skips what its digests say is fresh
  test run <stage>                Run one test stage
  test-all                        Build everything, then every stage, fail-fast
  list [build|test]               Show what this repo can build and test

Run:
  run <target> [-- args...]       Run a declared target: a name, a ./path, or a module path
  clone <factory-url> [dir]       Stand up a whole workspace from its factory, from nothing

Toolchain (delegated; resolved pinned - checkout, then store, then workspace bin):
  factory <args...>               The workspace tool: sync, status, add, bump ...
  ci <args...>                    The pipeline tool: apply, bootstrap ...
  register <args...>              The package register tool: status, add, apply ...
  cache clean                     Remove the derived run cache; the next run rebuilds it

More:
  test <verb> <stage> [args]      Reports and environments: list, get, delete,
                                  list-env, get-env, create-env, delete-env
  docs <list|get> [name]          Read this project's documentation
  config validate [path]          Check a forge.yaml without running anything
  version                         What forge this is
  help                            This message

Global flags:
  --cwd <path>                    Switch to this directory first
  --skip-workspace-resolution     Ignore any enclosing Go workspace`)
}
