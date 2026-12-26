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
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func projectWithSharedFiles(t *testing.T) (project, cell string) {
	t.Helper()

	project, cell = repositoryWithCell(t, cellWithEveryDocument)

	for path, text := range map[string]string{
		"cell/hello.proto":        "syntax = \"proto3\";\n",
		"cell/wiring.yaml":        wiringWithAMistake,
		"forge.yaml":              "name: cake\n",
		"shared/controllers.yaml": "types:\n  Cake:\n    layrs: integer\n",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(project, path), []byte(text), 0o600))
	}

	return project, cell
}

func refuseReading(t *testing.T, document string, reads ...any) {
	t.Helper()

	answer := answerRefusals(refusal(document, "the key layrs is unknown, write layers", "types", "Cake", "layrs"))
	answer["reads"] = reads
	withStubGenerator(t, &stubGeneratorCaller{answer: answer})
}

func TestARefusalInAFileThatTheGeneratorOpenedStandsAtItsLineInThatFile(t *testing.T) {
	project, cell := projectWithSharedFiles(t)
	refuseReading(t, "../shared/controllers.yaml", "../shared/controllers.yaml")

	require.Equal(t, []string{project + "/shared/controllers.yaml:3:5: the key layrs is unknown, write layers"}, lintCell(t, LintInput{Src: cell}))

	_, err := generateReading(t, cell)
	require.NoError(t, err, "the generator answers files again")
}

func TestARefusalInAnyOtherFileIsRefusedByName(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.yaml")
	require.NoError(t, os.WriteFile(secret, []byte("types: {}\n"), 0o600))

	for name, test := range map[string]struct {
		document, read, want string
	}{
		"a file that the answer does not list": {
			"../shared/controllers.yaml", "../shared/one.yaml",
			`refuses a part of the document "../shared/controllers.yaml", and this cell has only wiring, proto, openapi, config, ../shared/one.yaml`,
		},
		"a file outside of the project": {
			"OUTSIDE", "OUTSIDE", "refuses a part of OUTSIDE, which lies outside of the project PROJECT",
		},
		"a link to a file outside of the project": {
			"../shared/link.yaml", "../shared/link.yaml",
			"refuses a part of ../shared/link.yaml, which lies outside of the project PROJECT",
		},
		"a directory": {
			"../shared", "../shared", "refuses a part of ../shared: read PROJECT/shared: is a directory",
		},
		"an absolute path": {
			"ABSOLUTE", "ABSOLUTE", `lists the path "ABSOLUTE" below reads, write it relative to the engine directory`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			project, cell := projectWithSharedFiles(t)
			require.NoError(t, os.Symlink(secret, filepath.Join(project, "shared", "link.yaml")))

			relative, err := filepath.Rel(cell, secret)
			require.NoError(t, err)

			fill := strings.NewReplacer("OUTSIDE", relative, "PROJECT", project, "ABSOLUTE", secret)
			refuseReading(t, fill.Replace(test.document), fill.Replace(test.read))

			found := lintCell(t, LintInput{Src: cell})
			require.Len(t, found, 1)
			require.Contains(t, found[0], cell+"/forge-dev.yaml:1:1: ")
			require.Contains(t, found[0], fill.Replace(test.want))
		})
	}
}

func TestARefusalInAReadFileNeedsAProject(t *testing.T) {
	project, cell := projectWithSharedFiles(t)
	require.NoError(t, os.Remove(filepath.Join(project, "forge.yaml")))
	refuseReading(t, "../shared/controllers.yaml", "../shared/controllers.yaml")

	found := lintCell(t, LintInput{Src: cell})
	require.Len(t, found, 1)
	require.Contains(t, found[0], "refuses a part of ../shared/controllers.yaml, and no forge.yaml lies in "+cell+" or above it")
}
