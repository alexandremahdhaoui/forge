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
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"sigs.k8s.io/yaml"
)

const (
	httpTimeout   = 10 * time.Second
	docsListURL   = "https://raw.githubusercontent.com/alexandremahdhaoui/forge/refs/heads/main/docs/docs-list.yaml"
	localDocsList = "docs/docs-list.yaml"
)

type DocStore struct {
	Version string     `yaml:"version"`
	BaseURL string     `yaml:"baseURL"`
	Docs    []DocEntry `yaml:"docs"`
}

type DocEntry struct {
	Name        string   `yaml:"name"`
	Title       string   `yaml:"title"`
	Description string   `yaml:"description"`
	URL         string   `yaml:"url"`
	Tags        []string `yaml:"tags"`
}

func (s DocStore) find(name string) (DocEntry, error) {
	for _, doc := range s.Docs {
		if doc.Name == name {
			return doc, nil
		}
	}

	return DocEntry{}, fmt.Errorf("document not found: %s\nRun 'forge docs list' to see available documentation", name)
}

func runDocs(args []string) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: forge docs <list|get> [args...]\n\n" +
			"Commands:\n" +
			"  list              List all engines with documentation\n" +
			"  list <engine>     List docs for a specific engine\n" +
			"  list all          List all docs from all engines\n" +
			"  get <name>        Get a specific document\n\n" +
			"Options:\n" +
			"  --format=<fmt>    Output format: table (default), json, yaml\n" +
			"  -o <fmt>          Short form of --format")
	}

	operation := args[0]

	switch operation {
	case "list":
		return docsListCommand(args[1:])
	case "get":
		if len(args) < 2 {
			return fmt.Errorf("usage: forge docs get <doc-name>")
		}
		return docsGet(args[1])
	default:
		return fmt.Errorf("unknown operation: %s (valid: list, get)", operation)
	}
}

func docsListCommand(args []string) error {
	format, remaining := parseOutputFormat(args)

	if len(remaining) == 0 {
		engines, err := listEngines()
		if err != nil {
			return fmt.Errorf("failed to list engines: %w", err)
		}
		formatEnginesOutput(engines, format)
		return nil
	}

	target := remaining[0]

	if target == "all" {
		docs, err := listAllDocs()
		if err != nil {
			return fmt.Errorf("failed to list all docs: %w", err)
		}
		formatDocsOutput(docs, "", format)
		return nil
	}

	docs, err := listDocsByEngine(target)
	if err != nil {
		return fmt.Errorf("failed to list docs for engine '%s': %w", target, err)
	}
	formatDocsOutput(docs, target, format)
	return nil
}

func docsGet(name string) error {
	store, err := fetchDocsStore()
	if err != nil {
		return fmt.Errorf("failed to fetch docs list: %w", err)
	}

	doc, err := store.find(name)
	if err != nil {
		return err
	}

	origin := "Source: local (" + doc.URL + ")"
	content, err := os.ReadFile(doc.URL)
	if err != nil {
		docURL := store.BaseURL + "/" + doc.URL
		origin = "URL: " + docURL

		fetched, err := fetchURL(docURL)
		if err != nil {
			return fmt.Errorf("failed to fetch document: %w", err)
		}
		content = []byte(fetched)
	}

	fmt.Printf("# %s\n# %s\n# %s\n\n%s", doc.Title, doc.Description, origin, content)

	return nil
}

func fetchDocsStore() (*DocStore, error) {
	content, err := os.ReadFile(localDocsList)
	if err != nil {
		fetched, err := fetchURL(docsListURL)
		if err != nil {
			return nil, err
		}
		content = []byte(fetched)
	}

	var store DocStore
	if err := yaml.Unmarshal(content, &store); err != nil {
		return nil, fmt.Errorf("failed to parse docs list: %w", err)
	}

	return &store, nil
}

func formatEnginesOutput(engines []Engine, format outputFormat) {
	switch format {
	case outputFormatJSON:
		printJSON(map[string]interface{}{"engines": engines})
	case outputFormatYAML:
		printYAML(map[string]interface{}{"engines": engines})
	default:
		if len(engines) == 0 {
			fmt.Println("No engines with documentation found.")
			return
		}

		maxNameLen := len("ENGINE")
		for _, e := range engines {
			maxNameLen = max(maxNameLen, len(e.Name))
		}

		fmt.Printf("%-*s  %s\n", maxNameLen, "ENGINE", "DOCS")
		fmt.Printf("%-*s  %s\n", maxNameLen, strings.Repeat("-", maxNameLen), "----")

		for _, e := range engines {
			fmt.Printf("%-*s  %d\n", maxNameLen, e.Name, e.DocCount)
		}

		fmt.Printf("\nTotal: %d engine(s)\n", len(engines))
		fmt.Println("\nUsage: forge docs list <engine>  # List docs for an engine")
		fmt.Println("       forge docs list all       # List all docs")
	}
}

func formatDocsOutput(docs []EngineDoc, engineName string, format outputFormat) {
	switch format {
	case outputFormatJSON:
		if engineName != "" {
			printJSON(map[string]interface{}{"engine": engineName, "docs": docs})
		} else {
			printJSON(map[string]interface{}{"docs": docs})
		}
	case outputFormatYAML:
		if engineName != "" {
			printYAML(map[string]interface{}{"engine": engineName, "docs": docs})
		} else {
			printYAML(map[string]interface{}{"docs": docs})
		}
	default:
		if len(docs) == 0 {
			fmt.Println("No documentation found.")
			return
		}

		maxEngineLen := len("ENGINE")
		maxNameLen := len("NAME")
		maxTitleLen := len("TITLE")

		for _, d := range docs {
			maxEngineLen = max(maxEngineLen, len(d.Engine))
			maxNameLen = max(maxNameLen, len(d.Name))
			maxTitleLen = max(maxTitleLen, len(d.Title))
		}

		maxTitleLen = min(maxTitleLen, 50)

		if engineName != "" {
			fmt.Printf("Engine: %s\n\n", engineName)
			fmt.Printf("%-*s  %s\n", maxNameLen, "NAME", "TITLE")
			fmt.Printf("%-*s  %s\n", maxNameLen, strings.Repeat("-", maxNameLen), strings.Repeat("-", maxTitleLen))

			for _, d := range docs {
				fmt.Printf("%-*s  %s\n", maxNameLen, d.Name, shortTitle(d.Title))
			}
		} else {
			fmt.Printf("%-*s  %-*s  %s\n", maxEngineLen, "ENGINE", maxNameLen, "NAME", "TITLE")
			fmt.Printf("%-*s  %-*s  %s\n", maxEngineLen, strings.Repeat("-", maxEngineLen),
				maxNameLen, strings.Repeat("-", maxNameLen), strings.Repeat("-", maxTitleLen))

			for _, d := range docs {
				fmt.Printf("%-*s  %-*s  %s\n", maxEngineLen, d.Engine, maxNameLen, d.Name, shortTitle(d.Title))
			}
		}

		fmt.Printf("\nTotal: %d doc(s)\n", len(docs))
		fmt.Println("\nUsage: forge docs get <engine>/<name>  # Get a document")
	}
}

func shortTitle(title string) string {
	if len(title) > 50 {
		return title[:47] + "..."
	}

	return title
}

func aggregatedDocsGet(name string) (string, error) {
	if engineName, docName, prefixed := strings.Cut(name, "/"); prefixed {
		return getEngineDoc(engineName, docName)
	}

	return docsGetContent(name)
}

func docsGetContent(name string) (string, error) {
	store, err := fetchDocsStore()
	if err != nil {
		return "", fmt.Errorf("failed to fetch docs list: %w", err)
	}

	doc, err := store.find(name)
	if err != nil {
		return "", err
	}

	if content, err := os.ReadFile(doc.URL); err == nil {
		return string(content), nil
	}

	return fetchURL(store.BaseURL + "/" + doc.URL)
}

func fetchURL(url string) (string, error) {
	client := &http.Client{
		Timeout: httpTimeout,
	}

	resp, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("HTTP request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d: %s", resp.StatusCode, resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	return string(body), nil
}
