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
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

//go:embed README.md *.yaml
var list embed.FS

const usage = "write one of: answers, list DIRECTORY"

type caseFile struct {
	Documents map[string]string `yaml:"documents"`
	Cases     []struct {
		Name  string `yaml:"name"`
		Files []struct {
			Path     string `yaml:"path"`
			Document string `yaml:"document"`
			Schema   string `yaml:"schema"`
			Text     string `yaml:"text"`
		} `yaml:"files"`
	} `yaml:"cases"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "answers":
		return writeAnswers(out)
	case len(args) == 2 && args[0] == "list":
		return writeList(args[1])
	default:
		return fmt.Errorf("reading the arguments %q: %s", args, usage)
	}
}

func writeList(directory string) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return fmt.Errorf("creating the directory of the cases: %w", err)
	}

	return eachFile("*", func(name string, content []byte) error {
		if err := os.WriteFile(filepath.Join(directory, name), content, 0o644); err != nil {
			return fmt.Errorf("writing the case file %s: %w", name, err)
		}

		return nil
	})
}

func writeAnswers(out io.Writer) error {
	answers := map[string][]documenttypes.Finding{}

	err := eachFile("*.yaml", func(name string, content []byte) error {
		var file caseFile
		if err := yaml.Unmarshal(content, &file); err != nil {
			return fmt.Errorf("reading the case file %s: %w", name, err)
		}

		return answer(file, answers)
	})
	if err != nil {
		return err
	}

	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	return encoder.Encode(answers)
}

func eachFile(pattern string, do func(name string, content []byte) error) error {
	entries, err := list.ReadDir(".")
	if err != nil {
		return fmt.Errorf("reading the list of cases: %w", err)
	}

	for _, entry := range entries {
		if fits, _ := filepath.Match(pattern, entry.Name()); !fits {
			continue
		}

		content, err := list.ReadFile(entry.Name())
		if err != nil {
			return fmt.Errorf("reading the case file %s: %w", entry.Name(), err)
		}

		if err := do(entry.Name(), content); err != nil {
			return err
		}
	}

	return nil
}

func answer(file caseFile, answers map[string][]documenttypes.Finding) error {
	documents := map[string]*documenttypes.Document{}
	for address, text := range file.Documents {
		documents[address] = documentcontroller.ReadDocument(address, text)
	}

	lookup := func(address string) (*documenttypes.Document, error) {
		if document, ok := documents[address]; ok {
			return document, nil
		}

		return nil, errors.New(`no engine has the address "` + address + `"`)
	}

	for _, one := range file.Cases {
		if _, twice := answers[one.Name]; twice {
			return fmt.Errorf("two cases have the name %s", one.Name)
		}

		var sources []documenttypes.Source

		for _, written := range one.Files {
			document, err := lookup(written.Document)
			if err != nil {
				return fmt.Errorf("reading the case %s: %w", one.Name, err)
			}

			sources = append(sources, documenttypes.Source{Path: written.Path, Text: written.Text, Document: document, Schema: written.Schema})
		}

		answers[one.Name] = append([]documenttypes.Finding{}, documentcontroller.Check(sources, lookup)...)
	}

	return nil
}
