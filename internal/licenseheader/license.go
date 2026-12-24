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
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const licenseName = "LICENSE"

//go:embed apache-2.0.txt
var apacheLicense string

var (
	apacheTitle       = regexp.MustCompile(`Apache License\s+Version 2\.0, January 2004`)
	apachePlaceholder = regexp.MustCompile(`\[yyyy\] \[name of copyright owner\]|\{yyyy\} \{name of copyright owner\}`)
	anyPlaceholder    = regexp.MustCompile(`(?i)[\[{<](?:yyyy|year|name|fullname|owner|copyright)[^\]}>\n]*[\]}>]`)
	otherLicenseName  = regexp.MustCompile(`(?i)^(?:licen[cs]e|copying)(?:\.(?:md|txt|rst))?$`)
)

type licenseFile struct {
	otherName string
	info      fs.FileInfo
	text      string
}

func readLicense(root string, paths []string) (licenseFile, error) {
	var license licenseFile

	if index := slices.IndexFunc(paths, func(path string) bool {
		return path != licenseName && otherLicenseName.MatchString(path)
	}); index >= 0 {
		license.otherName = paths[index]
	}

	info, err := os.Lstat(filepath.Join(root, licenseName))
	if errors.Is(err, os.ErrNotExist) {
		return license, nil
	}
	if err != nil {
		return license, fmt.Errorf("reading the kind of %s: %w", licenseName, err)
	}

	if !slices.Contains(paths, licenseName) {
		return license, fmt.Errorf("git ignores %s: take the name out of .gitignore", licenseName)
	}

	if !info.Mode().IsRegular() {
		return license, fmt.Errorf("%s is not a regular file: replace the link or directory with the text of the license", licenseName)
	}

	text, err := os.ReadFile(filepath.Join(root, licenseName))
	if err != nil {
		return license, fmt.Errorf("reading %s: %w", licenseName, err)
	}

	license.info = info
	license.text = string(text)

	return license, nil
}

func (l licenseFile) exists() bool {
	return l.info != nil
}

func (l licenseFile) mode() fs.FileMode {
	if l.exists() {
		return l.info.Mode()
	}

	return 0o644
}

func (l licenseFile) isApache() bool {
	return apacheTitle.MatchString(l.text)
}

func (l licenseFile) completedFor(holder string, year int) ([]byte, error) {
	text := l.text

	switch {
	case !l.exists() && l.otherName != "":
		return nil, errors.New(l.problem())
	case !l.exists():
		text = apacheLicense
	case !l.isApache():
		return nil, fmt.Errorf("%s is not the Apache License 2.0: the engine writes Apache headers only and changed nothing", licenseName)
	case !apachePlaceholder.MatchString(text):
		return nil, nil
	}

	return []byte(apachePlaceholder.ReplaceAllLiteralString(text, fmt.Sprintf("%d %s", year, holder))), nil
}

func (l licenseFile) problem() string {
	switch {
	case !l.exists() && l.otherName != "":
		return fmt.Sprintf("%s is missing and the license stands in %s. Rename the file: git mv %s %s", licenseName, l.otherName, l.otherName, licenseName)
	case !l.exists():
		return licenseName + " is missing. Run: " + RepairCommand
	case namesAHolder(l.text):
		return ""
	case l.isApache() && apachePlaceholder.MatchString(l.text):
		return licenseName + " still holds the placeholder of the copyright holder. Run: " + RepairCommand
	case l.isApache():
		return licenseName + " names no copyright holder. Delete the file, then run: " + RepairCommand
	default:
		return licenseName + " names no copyright holder. Write the line by hand: Copyright YEAR HOLDER"
	}
}

func (l licenseFile) missingHeaderProblem(path string) string {
	if l.exists() && !l.isApache() {
		return path + " has no license header. Write the header of your " + licenseName + " by hand, because " + RepairCommand + " writes Apache headers only"
	}

	return path + " has no license header. Run: " + RepairCommand
}

func namesAHolder(text string) bool {
	for line := range strings.Lines(text) {
		line = strings.TrimLeftFunc(line, func(r rune) bool { return !unicode.IsLetter(r) })

		rest, found := strings.CutPrefix(line, "Copyright ")
		if !found || anyPlaceholder.MatchString(rest) {
			continue
		}

		rest = strings.TrimPrefix(strings.ToLower(rest), "(c)")
		if strings.ContainsFunc(rest, unicode.IsLetter) {
			return true
		}
	}

	return false
}
