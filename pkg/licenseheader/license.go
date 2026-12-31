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
)

const licenseName = "LICENSE"

//go:embed apache-2.0.txt
var apacheLicense string

var (
	apachePlaceholder = regexp.MustCompile(`\[yyyy\] \[name of copyright owner\]|\{yyyy\} \{name of copyright owner\}`)
	holderInLicense   = regexp.MustCompile(
		`^Copyright (?:(?:\([cC]\)|©) ?)?(?:` + yearsPattern + `,? )?(.*?)\.?(?: All rights reserved\.?)?$`,
	)
	otherLicenseName = regexp.MustCompile(
		`(?i)^(?:un)?licen[cs]e(?:[-_.](?:md|txt|rst|mit|apache|bsd|isc|[al]?gpl|mpl|cc0|cc|by|zlib|boost|\d[\w.]*))*$|^copying(?:[-_.]\w+)*$`,
	)
	noticeName = regexp.MustCompile(`(?i)^notice(?:\.(?:md|txt))?$`)
)

type licenseFile struct {
	info   fs.FileInfo
	text   string
	apache bool
	holder string
}

func readLicense(root string, paths []string) (licenseFile, error) {
	var license licenseFile

	path := filepath.Join(root, licenseName)

	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return license, nil
	}
	if err != nil {
		return license, fmt.Errorf("reading the kind of %s: %w", path, err)
	}

	if !slices.Contains(paths, licenseName) {
		return license, fmt.Errorf("git ignores %s: take the name out of .gitignore", licenseName)
	}

	if !info.Mode().IsRegular() {
		return license, fmt.Errorf("reading %s: the license is not a regular file, so nobody can use it: "+
			"replace the link or directory with the text of the license", path)
	}

	text, err := os.ReadFile(path)
	if err != nil {
		return license, fmt.Errorf("reading %s: %w", path, err)
	}

	license.info = info
	license.text = string(text)
	license.holder, license.apache = holderOfApacheLicense(license.text)

	return license, nil
}

func copyrightOfApacheLicense(text string) string {
	aboveOriginal, belowOriginal, _ := aroundCopyrightLine(apacheLicense, func(string, string) bool { return true })

	_, _, line := aroundCopyrightLine(text, func(above, below string) bool {
		return above == aboveOriginal && below == belowOriginal
	})

	return line
}

func holderOfApacheLicense(text string) (string, bool) {
	line := copyrightOfApacheLicense(text)
	if line == "" {
		return "", false
	}

	if apachePlaceholder.MatchString(line) {
		return "", true
	}

	holder := holderInLicense.FindStringSubmatch(line)[1]

	return holder, holder != ""
}

func aroundCopyrightLine(text string, matches func(above, below string) bool) (above, below, line string) {
	lines := strings.Split(text, "\n")

	for index, candidate := range lines {
		candidate = strings.Join(strings.Fields(candidate), " ")
		if !strings.HasPrefix(candidate, "Copyright ") {
			continue
		}

		above = strings.Join(strings.Fields(strings.Join(lines[:index], " ")), " ")
		below = strings.Join(strings.Fields(strings.Join(lines[index+1:], " ")), " ")
		if matches(above, below) {
			return above, below, candidate
		}
	}

	return "", "", ""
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

func (l licenseFile) completedFor(holder string, year int, others []string) ([]byte, error) {
	text := l.text

	switch {
	case l.exists() && l.holder == "" && l.apache:
	case !l.exists() && len(others) == 0:
		text = apacheLicense
	case !l.exists(), !l.apache:
		return nil, errors.New(l.problem(others))
	case l.holder != strings.Join(strings.Fields(holder), " "):
		return nil, fmt.Errorf("%s names the holder %q and the setting holder names %q: correct one of both names", licenseName, l.holder, holder)
	default:
		return nil, nil
	}

	return []byte(apachePlaceholder.ReplaceAllLiteralString(text, fmt.Sprintf("%d %s", year, holder))), nil
}

func (l licenseFile) problem(others []string) string {
	switch {
	case !l.exists() && len(others) > 0:
		return fmt.Sprintf(
			"%s is missing and the license stands in %s. Rename the file: git mv %s %s", licenseName, others[0], others[0], licenseName,
		)
	case !l.exists():
		return licenseName + " is missing. Run: " + RepairCommand
	case !l.apache:
		return licenseName + " is not the text of the Apache License 2.0 with one line Copyright YEAR HOLDER. " +
			"Delete " + licenseName + " only when you choose the Apache License 2.0, then run: " + RepairCommand
	case l.holder == "":
		return licenseName + " still holds the placeholder of the copyright holder. Run: " + RepairCommand
	default:
		return ""
	}
}

func isAnotherLicense(name, text, holder string) bool {
	if noticeName.MatchString(name) {
		return namesAnotherHolder(text, holder)
	}

	if !otherLicenseName.MatchString(name) {
		return false
	}

	found, apache := holderOfApacheLicense(text)

	return !apache || found != holder
}

func namesAnotherHolder(text, holder string) bool {
	own := copyrightLineOf(holder)

	for line := range strings.Lines(text) {
		line = strings.Join(strings.Fields(line), " ")
		if copyrightMark.MatchString(line) && !own.MatchString(line) {
			return true
		}
	}

	return false
}
