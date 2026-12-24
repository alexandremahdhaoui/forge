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
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	RepairCommand = "forge build license-headers"

	templatesDir = "templates"

	byExcludeList    = "exclude list"
	asGenerated      = "generated files"
	asEmptyOrBinary  = "empty or binary files"
	asNestedGitRepos = "nested git repositories"
)

type fileState int

const (
	leftOut fileState = iota
	unknownLanguage
	licensed
	unlicensed
	notUTF8
)

type sourceFile struct {
	path    string
	state   fileState
	reason  string
	lang    language
	content []byte
}

type Counts map[string]int

type AddResult struct {
	Licensed        int
	Added           []string
	LeftOut         Counts
	UnknownLanguage Counts
	License         string
}

type LintResult struct {
	Checked         int
	Problems        []string
	LeftOut         Counts
	UnknownLanguage Counts
}

type repository struct {
	root    string
	paths   []string
	license licenseFile
	files   []sourceFile
}

var holderThatBreaksAComment = regexp.MustCompile(`[\r\n]|\*/|--|\}\}`)

func defaultSkippedDirs() []string {
	return []string{"vendor", "node_modules", "target", "testdata", templatesDir}
}

func (c Counts) String() string {
	if len(c) == 0 {
		return "nothing"
	}

	var parts []string
	for _, name := range slices.Sorted(maps.Keys(c)) {
		parts = append(parts, fmt.Sprintf("%s %d", name, c[name]))
	}

	return strings.Join(parts, ", ")
}

func AddToRepository(ctx context.Context, root, holder string, exclude []string, year int) (AddResult, error) {
	if strings.TrimSpace(holder) == "" || holderThatBreaksAComment.MatchString(holder) {
		return AddResult{}, fmt.Errorf(
			"holder %q cannot stand in a comment: give a name on one line without */, -- or }}", holder,
		)
	}

	repo, err := readRepository(ctx, root, exclude)
	if err != nil {
		return AddResult{}, err
	}

	completeLicense, err := repo.license.completedFor(holder, year)
	if err != nil {
		return AddResult{}, err
	}

	for _, file := range repo.files {
		if file.state == notUTF8 {
			return AddResult{}, errors.New(notUTF8Problem(file.path))
		}
	}

	result := AddResult{LeftOut: repo.count(leftOut), UnknownLanguage: repo.count(unknownLanguage), License: "kept"}

	for _, file := range repo.files {
		if file.state == licensed {
			result.Licensed++
		}
		if file.state != unlicensed {
			continue
		}

		updated := insertHeader(file.lang, file.content, holder, year)
		if err := replaceContent(filepath.Join(root, file.path), updated); err != nil {
			return result, fmt.Errorf("writing header to %s: %w", file.path, err)
		}
		result.Added = append(result.Added, file.path)
	}

	if completeLicense != nil {
		if err := os.WriteFile(filepath.Join(root, licenseName), completeLicense, repo.license.mode()); err != nil {
			return result, fmt.Errorf("writing %s: %w", licenseName, err)
		}
		result.License = "written"
	}

	return result, nil
}

func LintRepository(ctx context.Context, root string, exclude []string) (LintResult, error) {
	repo, err := readRepository(ctx, root, exclude)
	if err != nil {
		return LintResult{}, err
	}

	result := LintResult{Checked: 1, LeftOut: repo.count(leftOut), UnknownLanguage: repo.count(unknownLanguage)}
	if problem := repo.license.problem(); problem != "" {
		result.Problems = append(result.Problems, problem)
	}

	for _, file := range repo.files {
		switch file.state {
		case unlicensed:
			result.Checked++
			result.Problems = append(result.Problems, repo.license.missingHeaderProblem(file.path))
		case notUTF8:
			result.Checked++
			result.Problems = append(result.Problems, notUTF8Problem(file.path))
		case licensed:
			result.Checked++
		case leftOut, unknownLanguage:
		}
	}

	return result, nil
}

func notUTF8Problem(path string) string {
	return path + " is UTF-16 text and a header is UTF-8 text. Save the file as UTF-8, then run: " + RepairCommand
}

func readRepository(ctx context.Context, root string, exclude []string) (repository, error) {
	repo := repository{root: root}

	var err error

	if repo.paths, err = listFiles(ctx, root); err != nil {
		return repo, err
	}

	if repo.license, err = readLicense(root, repo.paths); err != nil {
		return repo, err
	}

	excluded, err := repo.matchExcludeList(exclude)
	if err != nil {
		return repo, err
	}

	for _, path := range repo.paths {
		file, isRegular, err := repo.readSourceFile(path, excluded)
		if err != nil {
			return repo, err
		}

		if isRegular && path != licenseName {
			repo.files = append(repo.files, file)
		}
	}

	return repo, nil
}

func listFiles(ctx context.Context, root string) ([]string, error) {
	prefix, err := gitOutput(ctx, root, "rev-parse", "--show-prefix")
	if err != nil {
		return nil, fmt.Errorf("finding the git repository of %q: %w", root, err)
	}

	if inside := strings.TrimSpace(prefix); inside != "" {
		return nil, fmt.Errorf("%q is the directory %s of a git repository: name the root of the repository", root, inside)
	}

	listing, err := gitOutput(ctx, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, fmt.Errorf("listing the files of the git repository %q: %w", root, err)
	}

	paths := strings.FieldsFunc(listing, func(r rune) bool { return r == 0 })
	slices.Sort(paths)

	return slices.Compact(paths), nil
}

func gitOutput(ctx context.Context, root string, args ...string) (string, error) {
	var stdout, stderr bytes.Buffer

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("running git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}

func (r repository) matchExcludeList(exclude []string) (map[string]bool, error) {
	excluded := make(map[string]bool)

	for _, entry := range exclude {
		pattern, err := excludePattern(entry)
		if err != nil {
			return nil, fmt.Errorf("reading the exclude entry %q: %w", entry, err)
		}

		matched := false
		for _, path := range r.paths {
			if pattern.MatchString(path) {
				excluded[path] = true
				matched = true
			}
		}

		if !matched {
			return nil, fmt.Errorf("the exclude entry %q matches no file of the repository: correct or remove the entry", entry)
		}
	}

	return excluded, nil
}

func excludePattern(entry string) (*regexp.Regexp, error) {
	wildcards := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`, `\?`, `[^/]`)

	return regexp.Compile(`^` + wildcards.Replace(regexp.QuoteMeta(path.Clean(entry))) + `(?:/.*)?$`)
}

func (r repository) readSourceFile(path string, excluded map[string]bool) (sourceFile, bool, error) {
	file := sourceFile{path: path}

	info, err := os.Lstat(filepath.Join(r.root, path))
	if errors.Is(err, os.ErrNotExist) {
		return file, false, nil
	}
	if err != nil {
		return file, false, fmt.Errorf("reading the kind of %s: %w", path, err)
	}

	if info.IsDir() {
		file.reason = asNestedGitRepos
		return file, true, nil
	}
	if !info.Mode().IsRegular() {
		return file, false, nil
	}

	content, err := os.ReadFile(filepath.Join(r.root, path))
	if err != nil {
		return file, false, fmt.Errorf("reading %s: %w", path, err)
	}

	lang, isKnown := languageOf(path, content)

	inChart := lang.goTemplates && r.isChartTemplate(path)
	if inChart {
		lang.header = goTemplateHeader
	}

	file.lang = lang
	file.content = content
	file.reason = r.reasonToLeaveOut(path, inChart, excluded)
	if file.reason == "" {
		file.state, file.reason = stateOf(path, lang, content)
	}
	if file.state != leftOut && !isKnown {
		file.state, file.reason = unknownLanguage, endingOf(path)
	}

	return file, true, nil
}

func endingOf(file string) string {
	name := path.Base(file)
	if extension := extensionOf(name); extension != "" && !lockFileName.MatchString(name) {
		return extension
	}

	return name
}

func (r repository) isChartTemplate(file string) bool {
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		chart := path.Join(path.Dir(dir), "Chart.yaml")
		if path.Base(dir) == templatesDir && slices.Contains(r.paths, chart) {
			return true
		}
	}

	return false
}

func (r repository) reasonToLeaveOut(path string, inChart bool, excluded map[string]bool) string {
	if excluded[path] {
		return byExcludeList
	}

	segments := strings.Split(path, "/")
	for depth, dir := range segments[:len(segments)-1] {
		if dir == templatesDir && inChart {
			continue
		}
		if slices.Contains(defaultSkippedDirs(), dir) {
			return dir
		}

		nested := filepath.Join(r.root, filepath.Join(segments[:depth+1]...), ".git")
		if _, err := os.Lstat(nested); err == nil {
			return asNestedGitRepos
		}
	}

	return ""
}

func stateOf(path string, lang language, content []byte) (fileState, string) {
	switch {
	case bytes.HasPrefix(content, []byte("\xff\xfe")), bytes.HasPrefix(content, []byte("\xfe\xff")):
		return notUTF8, ""
	case bytes.IndexByte(content, 0) >= 0, len(bytes.TrimSpace(withoutByteOrderMark(content))) == 0:
		return leftOut, asEmptyOrBinary
	case isGenerated(path, lang, content):
		return leftOut, asGenerated
	case carriesHeader(lang, content):
		return licensed, ""
	default:
		return unlicensed, ""
	}
}

func (r repository) count(state fileState) Counts {
	counts := make(Counts)

	for _, file := range r.files {
		if file.state == state {
			counts[file.reason]++
		}
	}

	return counts
}
