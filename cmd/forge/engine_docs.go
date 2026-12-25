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
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	"github.com/alexandremahdhaoui/forge/internal/engineresolver"
	"github.com/alexandremahdhaoui/forge/internal/forgepath"
	"github.com/alexandremahdhaoui/forge/pkg/enginedocs"
)

const (
	rawFilesURL     = "https://raw.githubusercontent.com/"
	githubAddress   = "github.com/"
	branchOfNoTag   = "refs/heads/main"
	engineOfTheDocs = "forge"
)

type Engine struct {
	Name     string `json:"name" yaml:"name"`
	DocCount int    `json:"docCount" yaml:"docCount"`
}

type EngineDoc struct {
	Engine      string   `json:"engine" yaml:"engine"`
	Name        string   `json:"name" yaml:"name"`
	Title       string   `json:"title" yaml:"title"`
	Description string   `json:"description" yaml:"description"`
	Path        string   `json:"path" yaml:"path"`
	Tags        []string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

type engineHome struct {
	Name      string
	Directory string
	BaseURL   string
}

func discoverEngineDocs() ([]engineHome, error) {
	if forgepath.RunLocal() {
		return enginesOfTheDirectoryCmd()
	}

	return enginesOfTheToolchain()
}

func enginesOfTheDirectoryCmd() ([]engineHome, error) {
	entries, err := os.ReadDir("cmd")
	if err != nil {
		return nil, fmt.Errorf("failed to read cmd directory: %w", err)
	}

	var homes []engineHome

	for _, entry := range entries {
		home := engineHome{Name: entry.Name(), Directory: filepath.Join("cmd", entry.Name())}
		if entry.IsDir() && entry.Name() != engineOfTheDocs && home.isLocal() {
			homes = append(homes, home)
		}
	}

	return homes, nil
}

func enginesOfTheToolchain() ([]engineHome, error) {
	engines, release, err := engineresolver.EnginesOfTheToolchain(getVersion())
	if err != nil {
		return nil, fmt.Errorf("listing the engines of the toolchain: %w", err)
	}

	if release == "" {
		release = branchOfNoTag
	}

	homes := make([]engineHome, 0, len(engines))

	for _, engine := range engines {
		repository, directory := repositoryAndDirectory(engine.Address)
		if directory != "" {
			homes = append(homes, engineHome{Name: engine.Name, Directory: directory, BaseURL: rawFilesURL + repository + "/" + release})
		}
	}

	return homes, nil
}

func repositoryAndDirectory(address string) (repository, directory string) {
	path, onGitHub := strings.CutPrefix(address, githubAddress)

	parts := strings.SplitN(path, "/", 3)
	if !onGitHub || len(parts) < 3 {
		return "", ""
	}

	return parts[0] + "/" + parts[1], parts[2]
}

func (h engineHome) list() string {
	return filepath.Join(h.Directory, "docs", "list.yaml")
}

func (h engineHome) isLocal() bool {
	_, err := os.Stat(h.list())

	return err == nil
}

func (h engineHome) readDocs() (enginedocs.DocStore, error) {
	content, err := os.ReadFile(h.list())

	if errors.Is(err, fs.ErrNotExist) && h.BaseURL != "" {
		var text string

		text, err = fetchURL(h.BaseURL + "/" + filepath.ToSlash(h.list()))
		content = []byte(text)
	}

	if err != nil {
		return enginedocs.DocStore{}, fmt.Errorf("reading the list of documents of the engine %s: %w", h.Name, err)
	}

	var store enginedocs.DocStore
	if err := yaml.Unmarshal(content, &store); err != nil {
		return enginedocs.DocStore{}, fmt.Errorf("failed to parse list.yaml for engine '%s': %w", h.Name, err)
	}

	if store.BaseURL == "" {
		store.BaseURL = h.BaseURL
	}

	return store, nil
}

func homeOfEngine(name string) (engineHome, error) {
	if home := (engineHome{Name: name, Directory: filepath.Join("cmd", name)}); home.isLocal() {
		return home, nil
	}

	homes, err := discoverEngineDocs()
	if err != nil {
		return engineHome{}, fmt.Errorf("engine '%s' not found: %w", name, err)
	}

	for _, home := range homes {
		if home.Name == name {
			return home, nil
		}
	}

	return engineHome{}, fmt.Errorf("engine '%s' not found", name)
}

func documentsOf(engine string, store enginedocs.DocStore) []EngineDoc {
	docs := make([]EngineDoc, 0, len(store.Docs))

	for _, doc := range store.Docs {
		docs = append(docs, EngineDoc{
			Engine:      engine,
			Name:        doc.Name,
			Title:       doc.Title,
			Description: doc.Description,
			Path:        doc.URL,
			Tags:        doc.Tags,
		})
	}

	return docs
}

func documentsOfForge() ([]EngineDoc, error) {
	store, err := fetchDocsStore()
	if err != nil {
		return nil, fmt.Errorf("failed to load forge docs: %w", err)
	}

	docs := make([]EngineDoc, 0, len(store.Docs))

	for _, doc := range store.Docs {
		docs = append(docs, EngineDoc{
			Engine:      engineOfTheDocs,
			Name:        doc.Name,
			Title:       doc.Title,
			Description: doc.Description,
			Path:        doc.URL,
			Tags:        doc.Tags,
		})
	}

	return docs, nil
}

func documentsByEngine() (map[string][]EngineDoc, error) {
	documents := map[string][]EngineDoc{}

	if docs, err := documentsOfForge(); err == nil && len(docs) > 0 {
		documents[engineOfTheDocs] = docs
	}

	homes, err := discoverEngineDocs()
	if err != nil && len(documents) > 0 {
		fmt.Fprintf(os.Stderr, "Warning: only the documents of forge are listed: %v\n", err)

		return documents, nil
	}

	if err != nil {
		return nil, fmt.Errorf("failed to discover engines: %w", err)
	}

	var (
		reads sync.WaitGroup
		write sync.Mutex
	)

	for _, home := range homes {
		reads.Go(func() {
			store, err := home.readDocs()

			write.Lock()
			defer write.Unlock()

			if err != nil {
				fmt.Fprintf(os.Stderr, "Warning: %v\n", err)

				return
			}

			documents[home.Name] = documentsOf(home.Name, store)
		})
	}

	reads.Wait()

	return documents, nil
}

func listEngines() ([]Engine, error) {
	documents, err := documentsByEngine()
	if err != nil {
		return nil, err
	}

	engines := make([]Engine, 0, len(documents))
	for name, docs := range documents {
		engines = append(engines, Engine{Name: name, DocCount: len(docs)})
	}

	sort.Slice(engines, func(i, j int) bool { return engines[i].Name < engines[j].Name })

	return engines, nil
}

func listAllDocs() ([]EngineDoc, error) {
	documents, err := documentsByEngine()
	if err != nil {
		return nil, err
	}

	var all []EngineDoc
	for _, docs := range documents {
		all = append(all, docs...)
	}

	sort.Slice(all, func(i, j int) bool {
		if all[i].Engine != all[j].Engine {
			return all[i].Engine < all[j].Engine
		}

		return all[i].Name < all[j].Name
	})

	return all, nil
}

func listDocsByEngine(engineName string) ([]EngineDoc, error) {
	if engineName == engineOfTheDocs {
		return documentsOfForge()
	}

	home, err := homeOfEngine(engineName)
	if err != nil {
		return nil, err
	}

	store, err := home.readDocs()
	if err != nil {
		return nil, err
	}

	return documentsOf(engineName, store), nil
}

func getEngineDoc(engineName, docName string) (string, error) {
	home, err := homeOfEngine(engineName)
	if err != nil {
		return "", err
	}

	store, err := home.readDocs()
	if err != nil {
		return "", err
	}

	for _, doc := range store.Docs {
		if doc.Name != docName {
			continue
		}

		if content, err := os.ReadFile(doc.URL); err == nil {
			return string(content), nil
		}

		if store.BaseURL == "" {
			return "", fmt.Errorf("document file not found: %s", doc.URL)
		}

		return fetchURL(store.BaseURL + "/" + doc.URL)
	}

	return "", fmt.Errorf("document '%s' not found in engine '%s'\nRun 'forge docs list' to see available documentation", docName, engineName)
}
