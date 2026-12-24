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

package licenseheader

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var generatorLine = regexp.MustCompile(`^(?:Code generated |Source: |SourceChecksum: )`)

type License struct {
	Path      string
	Copyright string
	Note      string
}

func LicenseAbove(dir string) (License, error) {
	root, err := repositoryAbove(dir)
	if err != nil || root == "" {
		return License{}, err
	}

	path := filepath.Join(root, licenseName)
	noHeader := ", so the generated files get no license header"
	repair := ". Run the program license-header, then forge build --force"

	license, err := readLicense(root, []string{licenseName})

	switch {
	case err != nil:
		return License{Note: fmt.Sprintf("reading the license of %s: %v%s", root, err, noHeader)}, nil
	case !license.exists():
		return License{Note: path + " is missing" + noHeader + repair}, nil
	case license.apache && license.holder == "":
		return License{Path: path, Note: path + " names no copyright holder" + noHeader + repair}, nil
	default:
		return License{Path: path, Copyright: copyrightOfApacheLicense(license.text)}, nil
	}
}

func repositoryAbove(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("finding the repository of %s: %w", dir, err)
	}

	for {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			return dir, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("looking for the repository in %s: %w", dir, err)
		}

		if dir == filepath.Dir(dir) {
			return "", nil
		}
		dir = filepath.Dir(dir)
	}
}

func AddToGenerated(path string, content []byte, copyright string) []byte {
	lang, isKnown := languageOf(path, content)
	if !isKnown || copyright == "" {
		return content
	}
	if strings.Contains(strings.Join(strings.Fields(lang.textAtTop(content)), " "), apacheNotice) {
		return content
	}

	marks := 0
	for line := range strings.Lines(string(content)) {
		if !generatorLine.MatchString(commentText(line)) {
			break
		}
		marks += len(line)
	}
	if marks == 0 {
		return insertCopyright(lang, content, copyright)
	}

	var updated bytes.Buffer
	updated.WriteString(strings.TrimRight(string(content[:marks]), "\n") + "\n")
	if lang.header.open == "" {
		updated.WriteString(strings.TrimRight(lang.header.prefix, " ") + "\n")
	}
	updated.WriteString(renderHeader(lang.header, copyright, "\n"))
	if rest := bytes.TrimLeft(content[marks:], "\n"); len(rest) > 0 {
		updated.WriteString(lang.blankLine + "\n")
		updated.Write(rest)
	}

	return updated.Bytes()
}
