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
	"bytes"
	"cmp"
	"fmt"
	"path/filepath"

	"github.com/alexandremahdhaoui/forge/internal/licenseheader"
)

type ListYAMLTemplateData struct {
	ChecksumHeader string
	EngineName     string
	BaseURL        string
	LocalDir       string
}

func docsDirectoryInRepository(srcDir string) (string, error) {
	root, err := licenseheader.RepositoryAbove(srcDir)
	if err != nil {
		return "", err
	}

	inRepository, err := filepath.Rel(cmp.Or(root, srcDir), filepath.Join(srcDir, "docs"))
	if err != nil {
		return "", fmt.Errorf("finding the documents of %s in its repository: %w", srcDir, err)
	}

	return filepath.ToSlash(inRepository), nil
}

func GenerateListYAML(config *Config, checksum, docsDirectory string) ([]byte, error) {
	data := ListYAMLTemplateData{
		ChecksumHeader: "# SourceChecksum: " + checksum,
		EngineName:     config.Name,
		BaseURL:        config.GetDocsBaseURL(),
		LocalDir:       docsDirectory,
	}

	tmpl, err := parseTemplate("list.yaml.tmpl")
	if err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
