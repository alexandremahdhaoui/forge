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
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/require"
)

func TestTheSchemaTextLinksOnlyToTheSpecFileOfTheCell(t *testing.T) {
	link := regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	withSpec := func(path string) string {
		return languageServerWithoutCommands + "openapi:\n  specPath: " + path + "\n"
	}

	for name, test := range map[string]struct {
		config string
		want   [][]string
	}{
		"the spec file beside forge-dev.yaml": {withSpec("./spec.openapi.yaml"), [][]string{{"[spec.openapi.yaml](../spec.openapi.yaml)", "spec.openapi.yaml", "../spec.openapi.yaml"}}},
		"a spec file above the cell":          {withSpec("../api/menu.v1.yaml"), [][]string{{"[menu.v1.yaml](../../api/menu.v1.yaml)", "menu.v1.yaml", "../../api/menu.v1.yaml"}}},
		"no spec file":                        {languageServerWithoutCommands, nil},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "cell")
			require.NoError(t, os.MkdirAll(filepath.Join(root, "api"), 0o750))
			require.NoError(t, os.Mkdir(dir, 0o750))
			writeKindFixture(t, dir, test.config)
			require.NoError(t, os.WriteFile(filepath.Join(root, "api", "menu.v1.yaml"), []byte(minimalSpec), 0o600))
			withStubGenerator(t, &stubGeneratorCaller{answer: answerFiles(headeredFile("zz_generated_program.rs"))})

			_, err := generate(context.Background(), mcptypes.BuildInput{Name: "menu", Src: dir, Engine: "forge://forge-dev"})
			require.NoError(t, err)

			text, err := os.ReadFile(filepath.Join(dir, "docs", "schema.md"))
			require.NoError(t, err)

			found := link.FindAllStringSubmatch(string(text), -1)
			require.Equal(t, test.want, found)
			require.Equal(t, test.want != nil, strings.Contains(string(text), "Full OpenAPI specification"))

			for _, match := range found {
				require.FileExists(t, filepath.Join(dir, "docs", match[2]))
			}
		})
	}
}
