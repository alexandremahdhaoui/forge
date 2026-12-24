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

package allowlist

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strings"
)

type repository struct {
	root   string
	origin string
}

func repositoryAround(dir string) (repository, bool, error) {
	root, message, err := git(dir, "rev-parse", "--show-toplevel")
	if strings.Contains(message, "not a git repository") {
		return repository{}, false, nil
	}

	if err != nil {
		return repository{}, false, fmt.Errorf("reading the git repository of %s: %w: %s", dir, err, message)
	}

	origin, message, err := git(root, "config", "--local", "--default", "", "--get", "remote.origin.url")
	if err != nil {
		return repository{}, false, fmt.Errorf("reading the remote origin of %s: %w: %s", root, err, message)
	}

	return repository{root: root, origin: origin}, true, nil
}

func git(dir string, args ...string) (string, string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "safe.bareRepository=explicit"}, args...)...)
	cmd.Env = append(withoutChosenRepository(os.Environ()), "LC_ALL=C")

	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	if errors.Is(err, exec.ErrNotFound) {
		return "", "", errors.New("forge needs the program git to read the address of a repository")
	}

	return strings.TrimSuffix(stdout.String(), "\n"), strings.TrimSpace(stderr.String()), err
}

func withoutChosenRepository(environment []string) []string {
	kept := make([]string, 0, len(environment))

	for _, entry := range environment {
		switch name, _, _ := strings.Cut(entry, "="); name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM":
		default:
			kept = append(kept, entry)
		}
	}

	return kept
}

func addressOfRemote(remote string) (string, bool) {
	host, repositoryPath, ok := splitRemote(remote)
	if !ok || host == "" {
		return "", false
	}

	repositoryPath = strings.TrimSuffix(strings.Trim(path.Clean("/"+repositoryPath), "/"), ".git")

	return strings.ToLower(host) + "/" + repositoryPath, repositoryPath != ""
}

func splitRemote(remote string) (string, string, bool) {
	if strings.Contains(remote, "://") {
		parsed, err := url.Parse(remote)
		if err != nil {
			return "", "", false
		}

		switch parsed.Scheme {
		case "https":
			return strings.TrimSuffix(parsed.Host, ":443"), parsed.Path, true
		case "ssh":
			return strings.TrimSuffix(parsed.Host, ":22"), parsed.Path, true
		}

		return "", "", false
	}

	login, repositoryPath, ok := strings.Cut(remote, ":")
	if !ok || strings.Contains(login, "/") {
		return "", "", false
	}

	return login[strings.LastIndex(login, "@")+1:], repositoryPath, true
}
