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

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestTheDemandedVersionOfOapiCodegenRunsBeforeTheInstalledProgram(t *testing.T) {
	const throughGo = "go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@"

	for _, test := range []struct {
		name        string
		installed   bool
		ofTheSpec   string
		environment string
		want        string
	}{
		{"nothing is demanded or installed", false, "", "", throughGo + "v2.9.0"},
		{"only a program is installed", true, "", "", "oapi-codegen"},
		{"the spec demands a version", true, "v2.3.0", "", throughGo + "v2.3.0"},
		{"the environment demands another version than the spec", true, "v2.3.0", "v2.5.0", throughGo + "v2.5.0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			programs := t.TempDir()
			written := filepath.Join(programs, "calls")

			names := []string{"go"}
			if test.installed {
				names = append(names, "oapi-codegen")
			}

			for _, name := range names {
				script := "#!/bin/sh\necho \"" + name + " $*\" >> " + written + "\n"
				require.NoError(t, os.WriteFile(filepath.Join(programs, name), []byte(script), 0o755))
			}

			t.Setenv("PATH", programs)
			t.Setenv("OAPI_CODEGEN_VERSION", test.environment)

			_, err := Build(t.Context(), mcptypes.BuildInput{RootDir: t.TempDir()}, &Spec{
				OapiCodegenVersion: test.ofTheSpec,
				SourceFile:         "pets.yaml",
				Client:             GeneratedPackage{Enabled: true, PackageName: "pets"},
			})
			require.NoError(t, err)

			calls, err := os.ReadFile(written)
			require.NoError(t, err)
			assert.Contains(t, string(calls), test.want+" --config ")
		})
	}
}
