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
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

const listOfForge = `version: "1.0"
baseURL: https://example.com
docs:
  - name: architecture
    title: Forge Architecture
    description: Overview of forge
    url: docs/architecture.md
    tags:
      - overview
`

func projectWithDocuments(t *testing.T, engines ...string) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")

	writeDocument(t, "docs/docs-list.yaml", listOfForge)
	writeDocument(t, "docs/architecture.md", "Architecture content.")
	require.NoError(t, os.MkdirAll("cmd", 0o755))

	for _, engine := range engines {
		directory := "cmd/" + engine + "/docs/"
		writeDocument(t, directory+"list.yaml", "engine: "+engine+"\ndocs:\n  - name: usage\n    title: Usage\n    url: "+directory+"usage.md\n  - name: schema\n    title: Schema\n    url: "+directory+"schema.md\n")
		writeDocument(t, directory+"usage.md", "Usage of "+engine)
	}
}

func writeDocument(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func TestAWrongDocsCommandIsRefusedWithItsUsage(t *testing.T) {
	for want, args := range map[string][]string{
		"usage: forge docs <list|get>":     {},
		"usage: forge docs get <doc-name>": {"get"},
		"unknown operation: unknown":       {"unknown"},
	} {
		require.ErrorContains(t, runDocs(args), want)
	}
}

func TestEveryDocumentOfForgeIsCompleteAndTrackedByGit(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("..", "..", "docs", "docs-list.yaml"))
	require.NoError(t, err)

	var store DocStore
	require.NoError(t, yaml.Unmarshal(content, &store))
	require.NotEmpty(t, store.Version)
	require.NotEmpty(t, store.BaseURL)
	require.NotEmpty(t, store.Docs)

	for _, doc := range store.Docs {
		assert.NotEmpty(t, doc.Name, doc.URL)
		assert.NotEmpty(t, doc.Title, doc.Name)
		assert.NotEmpty(t, doc.Description, doc.Name)
		assert.NotEmpty(t, doc.Tags, doc.Name)

		tracked := exec.Command("git", "ls-files", "--error-unmatch", filepath.Clean(doc.URL))
		tracked.Dir = filepath.Join("..", "..")
		output, err := tracked.CombinedOutput()
		assert.NoError(t, err, "%s: %s", doc.Name, output)
	}
}

func TestOnlyADirectoryWithAListOfDocumentsIsAnEngineWithDocuments(t *testing.T) {
	projectWithDocuments(t, "go-build", "testenv", "forge")
	require.NoError(t, os.MkdirAll("cmd/without-docs", 0o755))

	homes, err := discoverEngineDocs()
	require.NoError(t, err)
	require.Equal(t, []engineHome{
		{Name: "go-build", Directory: filepath.Join("cmd", "go-build")},
		{Name: "testenv", Directory: filepath.Join("cmd", "testenv")},
	}, homes)
}

func TestInLocalModeADirectoryWithoutCmdIsRefused(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "true")

	_, err := discoverEngineDocs()
	require.ErrorContains(t, err, "failed to read cmd directory")
}

func TestWithoutACheckoutTheDocumentsComeFromTheRepositoryOfEachEngine(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("FORGE_RUN_LOCAL_ENABLED", "")

	homes, err := enginesOfTheToolchain()
	require.NoError(t, err)
	require.Contains(t, homes, engineHome{
		Name: "go-build", Directory: "cmd/go-build",
		BaseURL: "https://raw.githubusercontent.com/alexandremahdhaoui/forge/refs/heads/main",
	})

	repository, directory := repositoryAndDirectory("github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-kind")
	require.Equal(t, "alexandremahdhaoui/forge-engine-kubernetes", repository)
	require.Equal(t, "cmd/testenv-kind", directory)

	_, directory = repositoryAndDirectory("example.org/a/b/cmd/c")
	require.Empty(t, directory)
}

func TestADocumentIsReadByItsNameOrByEngineAndName(t *testing.T) {
	projectWithDocuments(t, "go-build")

	for name, want := range map[string]string{"go-build/usage": "Usage of go-build", "architecture": "Architecture content."} {
		content, err := aggregatedDocsGet(name)
		require.NoError(t, err)
		require.Equal(t, want, content)
	}

	require.NoError(t, docsGet("architecture"))
}

func TestAnUnknownDocumentOrEngineIsRefusedByName(t *testing.T) {
	projectWithDocuments(t, "go-build")
	writeDocument(t, "cmd/broken/docs/list.yaml", "invalid: [yaml")

	for name, want := range map[string]string{
		"nonexistent/usage":    "engine 'nonexistent' not found",
		"go-build/nonexistent": "document 'nonexistent' not found in engine 'go-build'",
		"go-build/schema":      "document file not found: cmd/go-build/docs/schema.md",
		"broken/usage":         "failed to parse list.yaml for engine 'broken'",
		"nonexistent":          "document not found: nonexistent",
	} {
		_, err := aggregatedDocsGet(name)
		require.ErrorContains(t, err, want, name)
	}

	require.ErrorContains(t, docsGet("nonexistent"), "document not found")
	require.ErrorContains(t, docsListCommand([]string{"nonexistent"}), "engine 'nonexistent' not found")
}

func TestTheEnginesAreListedByNameWithTheirNumberOfDocuments(t *testing.T) {
	projectWithDocuments(t, "zebra", "alpha")
	writeDocument(t, "cmd/broken/docs/list.yaml", "invalid: [yaml")

	engines, err := listEngines()
	require.NoError(t, err)
	require.Equal(t, []Engine{{Name: "alpha", DocCount: 2}, {Name: "forge", DocCount: 1}, {Name: "zebra", DocCount: 2}}, engines)
}

func TestWithoutEnginesOnlyForgeIsListed(t *testing.T) {
	projectWithDocuments(t)

	engines, err := listEngines()
	require.NoError(t, err)
	require.Equal(t, []Engine{{Name: "forge", DocCount: 1}}, engines)

	require.NoError(t, os.Remove("cmd"))

	docs, err := listAllDocs()
	require.NoError(t, err)
	require.Len(t, docs, 1)
}

func TestTheDocumentsAreListedForOneEngineAndForAll(t *testing.T) {
	projectWithDocuments(t, "go-build", "testenv")

	docs, err := listDocsByEngine("go-build")
	require.NoError(t, err)
	require.Equal(t, []EngineDoc{
		{Engine: "go-build", Name: "usage", Title: "Usage", Path: "cmd/go-build/docs/usage.md"},
		{Engine: "go-build", Name: "schema", Title: "Schema", Path: "cmd/go-build/docs/schema.md"},
	}, docs)

	docs, err = listDocsByEngine("forge")
	require.NoError(t, err)
	require.Equal(t, []EngineDoc{{
		Engine: "forge", Name: "architecture", Title: "Forge Architecture", Description: "Overview of forge",
		Path: "docs/architecture.md", Tags: []string{"overview"},
	}}, docs)

	docs, err = listAllDocs()
	require.NoError(t, err)

	order := make([]string, 0, len(docs))
	for _, doc := range docs {
		order = append(order, doc.Engine+"/"+doc.Name)
	}
	require.Equal(t, []string{"forge/architecture", "go-build/schema", "go-build/usage", "testenv/schema", "testenv/usage"}, order)
}

func TestTheListOfDocumentsIsPrintedInEveryFormat(t *testing.T) {
	projectWithDocuments(t, "go-build")

	for _, args := range [][]string{nil, {"go-build"}, {"all"}, {"--format=json"}, {"all", "-o", "yaml"}, {"go-build", "-o", "json"}} {
		require.NoError(t, docsListCommand(args))
	}
}
