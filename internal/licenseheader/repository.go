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
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/internal/gitutil"
)

const (
	RepairCommand = "forge build license-headers"

	templatesDir = "templates"

	byExcludeList    = "exclude list"
	asGenerated      = "generated files"
	asEmptyOrBinary  = "empty or binary files"
	asNestedGitRepos = "nested git repositories"
	asOwnLicense     = "files below another license"
	asAnsibleVault   = "files of Ansible Vault"

	ansibleVaultMark       = "$ANSIBLE_VAULT;"
	unknownOnlyCountedFrom = 20
)

type fileState int

const (
	leftOut fileState = iota
	unknownLanguage
	licensed
	unlicensed
	foreign
	notUTF8
)

type sourceFile struct {
	path    string
	state   fileState
	reason  string
	lang    language
	content []byte

	excludedSource bool
}

type Counts map[string]int

type AddResult struct {
	Licensed        int
	Added           []string
	LeftOut         Counts
	UnknownLanguage Counts
	Notes           []string
	License         string
}

type LintResult struct {
	Checked         int
	Problems        []string
	LeftOut         Counts
	UnknownLanguage Counts
	Notes           []string
}

type repository struct {
	root          string
	holder        string
	paths         []string
	license       licenseFile
	portions      map[string][]string
	otherLicenses map[string]string
	emptyLicenses []string
	files         []sourceFile
}

type change struct {
	path    string
	content []byte
	mode    fs.FileMode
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

func AddToRepository(ctx context.Context, root, holder string, exclude []string, portions []Portion, year int) (AddResult, error) {
	if strings.TrimSpace(holder) == "" || holderThatBreaksAComment.MatchString(holder) {
		return AddResult{}, fmt.Errorf(
			"holder %q cannot stand in a comment: give a name on one line without */, -- or }}", holder,
		)
	}

	repo, err := readRepository(ctx, root, holder, exclude, portions)
	if err != nil {
		return AddResult{}, err
	}

	completeLicense, err := repo.license.completedFor(holder, year, repo.otherLicensesAtRoot())
	if err != nil {
		return AddResult{}, err
	}

	result := AddResult{
		LeftOut:         repo.count(leftOut),
		UnknownLanguage: repo.count(unknownLanguage),
		Notes:           append(repo.foreignProblems(), repo.notes()...),
		License:         "kept",
	}

	var changes []change
	var added []string

	for _, file := range repo.files {
		content := file.content

		switch file.state {
		case notUTF8:
			return AddResult{}, errors.New(notUTF8Problem(file.path))
		case licensed:
			result.Licensed++
		case unlicensed:
			content = insertHeader(file.lang, content, holder, year)
		case leftOut, unknownLanguage, foreign:
			continue
		}

		missing := repo.missingNotices(file, content)

		content, isInserted := file.lang.insertNotices(content, missing)
		if !isInserted {
			for _, notice := range missing {
				result.Notes = append(result.Notes, fmt.Sprintf("%s needs the line %q in its header, write the line by hand", file.path, notice))
			}
		}

		if !bytes.Equal(content, file.content) {
			added = append(added, file.path)
			changes = append(changes, change{file.path, content, 0o644})
		}
	}

	if completeLicense != nil {
		changes = append(changes, change{licenseName, completeLicense, repo.license.mode()})
		result.License = "written"
	}

	if err := checkWritable(root, changes); err != nil {
		return AddResult{}, fmt.Errorf("checking every file before the first change, nothing is changed: %w", err)
	}

	if err := write(root, changes); err != nil {
		return AddResult{}, err
	}
	result.Added = added

	return result, nil
}

func checkWritable(root string, changes []change) error {
	for _, change := range changes {
		file, err := os.OpenFile(filepath.Join(root, change.path), os.O_WRONLY, 0)
		if errors.Is(err, os.ErrNotExist) {
			file, err = os.CreateTemp(root, ".license-header-*")
			if err == nil {
				defer func() { _ = os.Remove(file.Name()) }()
			}
		}
		if err != nil {
			return fmt.Errorf("opening %s for writing: %w", change.path, err)
		}

		if err := file.Close(); err != nil {
			return fmt.Errorf("closing %s: %w", change.path, err)
		}
	}

	return nil
}

func write(root string, changes []change) error {
	for index, change := range changes {
		if err := os.WriteFile(filepath.Join(root, change.path), change.content, change.mode); err != nil {
			return fmt.Errorf(
				"writing %s: %w. Changed: %s. Not changed: %s",
				change.path, err, namesOf(changes[:index]), namesOf(changes[index:]),
			)
		}
	}

	return nil
}

func namesOf(changes []change) string {
	if len(changes) == 0 {
		return "nothing"
	}

	var names []string
	for _, change := range changes {
		names = append(names, change.path)
	}

	return strings.Join(names, ", ")
}

func LintRepository(ctx context.Context, root string, exclude []string, portions []Portion) (LintResult, error) {
	repo, err := readRepository(ctx, root, "", exclude, portions)
	if err != nil {
		return LintResult{}, err
	}

	result := LintResult{
		Checked:         1,
		LeftOut:         repo.count(leftOut),
		UnknownLanguage: repo.count(unknownLanguage),
		Notes:           repo.notes(),
	}
	if problem := repo.license.problem(repo.otherLicensesAtRoot()); problem != "" {
		result.Problems = append(result.Problems, problem)
	}

	foreignProblems := repo.foreignProblems()
	result.Checked += len(foreignProblems)
	result.Problems = append(result.Problems, foreignProblems...)

	for _, file := range repo.files {
		switch file.state {
		case unlicensed:
			result.Checked++
			result.Problems = append(result.Problems, file.path+" has no license header. Run: "+RepairCommand)
		case notUTF8:
			result.Checked++
			result.Problems = append(result.Problems, notUTF8Problem(file.path))
		case licensed:
			result.Checked++
			for _, notice := range repo.missingNotices(file, file.content) {
				result.Checked++
				result.Problems = append(result.Problems, fmt.Sprintf(
					"%s stands in portions, but its header has no line %q. Run: %s", file.path, notice, RepairCommand,
				))
			}
		case leftOut, unknownLanguage, foreign:
		}
	}

	return result, nil
}

func notUTF8Problem(path string) string {
	return path + " is UTF-16 text and a header is UTF-8 text. Save the file as UTF-8, then run: " + RepairCommand
}

func (r repository) otherLicensesAtRoot() []string {
	var names []string

	for _, file := range slices.Sorted(maps.Keys(r.otherLicenses)) {
		if path.Dir(file) == "." && !noticeName.MatchString(file) {
			names = append(names, file)
		}
	}

	return names
}

func (r repository) foreignProblems() []string {
	var problems []string

	for _, file := range r.emptyLicenses {
		problems = append(problems, file+" is empty. Write the text of the license or delete the file")
	}

	for _, file := range slices.Sorted(maps.Keys(r.otherLicenses)) {
		if path.Dir(file) == "." && (r.license.exists() || noticeName.MatchString(file)) {
			problems = append(problems, fmt.Sprintf(
				"%s stands beside %s and names another license or another holder. Add %s to exclude after you checked both files", file, licenseName, file,
			))
		}
	}

	for _, file := range r.files {
		if file.state == foreign {
			problems = append(problems, fmt.Sprintf(
				"%s holds the foreign mark %q and not the complete Apache header of the holder in %s. A foreign file belongs into exclude. In your own file, write the complete header by hand, or delete the mark and run: %s",
				file.path, file.reason, licenseName, RepairCommand,
			))
		}
	}

	return append(problems, r.portionProblems()...)
}

func (r repository) notes() []string {
	var notes, unknown []string
	seen := make(map[string]bool)

	for _, file := range r.files {
		switch {
		case file.state == unknownLanguage:
			unknown = append(unknown, "no header, unknown language: "+file.path)
		case file.state == licensed && file.reason != "":
			notes = append(notes, fmt.Sprintf("%s has the header, but below the header stands the foreign mark %q", file.path, file.reason))
		case file.reason == asAnsibleVault:
			notes = append(notes, "left out, encrypted by Ansible Vault: "+file.path)
		case file.reason == asOwnLicense && !seen[r.licenseAbove(file.path)]:
			seen[r.licenseAbove(file.path)] = true
			notes = append(notes, "left out, another license stands in "+r.licenseAbove(file.path)+": "+path.Dir(r.licenseAbove(file.path)))
		}
	}

	if len(unknown) < unknownOnlyCountedFrom {
		notes = append(notes, unknown...)
	}

	return notes
}

func (r repository) licenseAbove(file string) string {
	for _, license := range slices.Sorted(maps.Keys(r.otherLicenses)) {
		if dir := path.Dir(license); dir != "." && strings.HasPrefix(file, dir+"/") {
			return license
		}
	}

	return ""
}

func (r *repository) findOtherLicenses(excluded map[string]bool) error {
	r.otherLicenses = make(map[string]string)

	for _, file := range r.paths {
		name := path.Base(file)
		if file == licenseName || excluded[file] || !otherLicenseName.MatchString(name) && !noticeName.MatchString(name) {
			continue
		}

		text, err := os.ReadFile(filepath.Join(r.root, file))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading the license file %s: %w", file, err)
		}

		if len(bytes.TrimSpace(withoutByteOrderMark(text))) == 0 && otherLicenseName.MatchString(name) {
			r.emptyLicenses = append(r.emptyLicenses, file)
			continue
		}

		standsForLicense := file == name && !r.license.exists() && otherLicenseName.MatchString(name)
		if standsForLicense || isAnotherLicense(name, string(text), r.holder) {
			r.otherLicenses[file] = name
		}
	}

	return nil
}

func readRepository(ctx context.Context, root, holder string, exclude []string, portions []Portion) (repository, error) {
	repo := repository{root: root, holder: strings.Join(strings.Fields(holder), " ")}

	var err error

	if repo.paths, err = listFiles(ctx, root); err != nil {
		return repo, err
	}

	if repo.license, err = readLicense(root, repo.paths); err != nil {
		return repo, err
	}

	if repo.holder == "" {
		repo.holder = repo.license.holder
	}

	excluded, err := repo.matchExcludeList(exclude)
	if err != nil {
		return repo, err
	}

	if repo.portions, err = repo.matchPortions(portions, excluded); err != nil {
		return repo, err
	}

	if err := repo.findOtherLicenses(excluded); err != nil {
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

	excludesSource := slices.ContainsFunc(repo.files, func(file sourceFile) bool { return file.excludedSource })
	if excludesSource && !slices.ContainsFunc(repo.files, sourceFile.isCheckedSource) {
		return repo, errors.New("the exclude list leaves no source file to check: name the foreign files only")
	}

	return repo, nil
}

func (f sourceFile) isCheckedSource() bool {
	return f.state != leftOut && f.state != unknownLanguage && !f.isIgnoreList()
}

func (f sourceFile) isIgnoreList() bool {
	return ignoreListName.MatchString(f.path) && !bytes.HasPrefix(f.content, []byte("#!"))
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

	cmd := gitutil.Command(ctx, root, args...)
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
		matched, err := r.pathsMatching(entry)
		if err != nil {
			return nil, fmt.Errorf("reading the exclude entry %q: %w", entry, err)
		}

		if len(matched) == 0 {
			return nil, fmt.Errorf("the exclude entry %q matches no file of the repository: correct or remove the entry", entry)
		}
		if len(matched) == len(r.paths) && slices.Contains(matched, licenseName) {
			return nil, fmt.Errorf("the exclude entry %q matches every file of the repository: name the foreign files only", entry)
		}

		for _, path := range matched {
			excluded[path] = true
		}
	}

	return excluded, nil
}

func (r repository) pathsMatching(entry string) ([]string, error) {
	wildcards := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`, `\?`, `[^/]`)

	pattern, err := regexp.Compile(`^` + wildcards.Replace(regexp.QuoteMeta(path.Clean(entry))) + `(?:/.*)?$`)
	if err != nil {
		return nil, fmt.Errorf("compiling the pattern: %w", err)
	}

	return slices.DeleteFunc(slices.Clone(r.paths), func(path string) bool { return !pattern.MatchString(path) }), nil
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
	if inChart && bytes.Contains(content, []byte("{{")) {
		lang.header = goTemplateHeader
	}

	file.lang = lang
	file.content = content
	file.reason = r.reasonToLeaveOut(path, inChart, excluded)
	switch file.reason {
	case "":
		file.state, file.reason = r.stateOf(path, lang, content)
	case byExcludeList:
		state, _ := r.stateOf(path, lang, content)
		file.excludedSource = isKnown && state != leftOut && !file.isIgnoreList() && r.reasonToLeaveOut(path, inChart, nil) == ""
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

	if r.licenseAbove(path) != "" {
		return asOwnLicense
	}

	return ""
}

func (r repository) stateOf(path string, lang language, content []byte) (fileState, string) {
	switch {
	case bytes.HasPrefix(content, []byte(ansibleVaultMark)):
		return leftOut, asAnsibleVault
	case bytes.HasPrefix(content, []byte("\xff\xfe")), bytes.HasPrefix(content, []byte("\xfe\xff")):
		return notUTF8, ""
	case bytes.IndexByte(content, 0) >= 0, len(bytes.TrimSpace(withoutByteOrderMark(content))) == 0:
		return leftOut, asEmptyOrBinary
	case isGenerated(path, lang, content):
		return leftOut, asGenerated
	case carriesHeader(lang, content, r.holder):
		return licensed, foreignMarkBesideTheHeader(lang, content, r.holder, r.portionLinesIn(lang, content))
	}

	isOwnNotice := func(line string) bool { return slices.Contains(r.portions[path], line) }
	if mark := foreignMarkOf(lang, withoutLines(content, isOwnNotice)); mark != "" {
		return foreign, mark
	}

	return unlicensed, ""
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
