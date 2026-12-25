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
	"fmt"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/allowlist"
	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
)

// ResolveDetector parses a detector URI and returns the command and args to execute it.
// Detectors only support forge:// URIs.
//
// Parameters:
//   - detectorURI: URI of the detector (e.g., "forge://go-dependency-detector")
//   - forgeVersion: Version of forge to use (e.g., "v0.9.0")
//
// Returns:
//   - cmd: The command to execute (always "go")
//   - args: Arguments for the command (e.g., ["run", "github.com/.../cmd/detector@v0.9.0"])
//   - err: Error if the URI is invalid or resolution fails
//
// Example usage:
//
//	cmd, args, err := ResolveDetector("forge://go-dependency-detector", "v0.9.0")
//	// cmd = "go"
//	// args = ["run", "github.com/alexandremahdhaoui/forge/cmd/go-dependency-detector@v0.9.0"]
func ResolveDetector(detectorURI, forgeVersion string) (cmd string, args []string, err error) {
	if err := allowlist.RefuseLogin(detectorURI); err != nil {
		return "", nil, err
	}

	if strings.HasPrefix(detectorURI, "go://") {
		return "", nil, fmt.Errorf("%s: %s", detectorURI, engineresolver.GoSchemeError)
	}

	if !strings.HasPrefix(detectorURI, "forge://") {
		return "", nil, fmt.Errorf("unsupported detector protocol: %s (must start with forge://)", detectorURI)
	}

	detectorName := strings.TrimPrefix(detectorURI, "forge://")
	if detectorName == "" {
		return "", nil, fmt.Errorf("empty detector name after forge://")
	}

	// Build the go run command using forgepath
	cmd, runArgs, err := forgepath.EngineCommand(detectorName, forgeVersion)
	if err != nil {
		return "", nil, fmt.Errorf("failed to resolve detector command for %s: %w", detectorName, err)
	}

	return cmd, runArgs, nil
}
