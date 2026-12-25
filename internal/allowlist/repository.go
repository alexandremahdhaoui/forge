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
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"

	"github.com/alexandremahdhaoui/forge/internal/gitutil"
)

const gitExitCodeForAMissingKey = 1

var addressForm = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+(:[0-9]+)?(/[A-Za-z0-9._~+-]+)*$`)

func repositoryRootAbove(dir string) (string, bool, error) {
	for {
		_, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil {
			return dir, true, nil
		}

		if !errors.Is(err, fs.ErrNotExist) {
			return "", false, fmt.Errorf("looking for a git repository in %q: %w", dir, err)
		}

		if isBareRepository(dir) {
			return "", false, fmt.Errorf("%q is a bare git repository, and forge starts nothing there", dir)
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false, nil
		}

		dir = parent
	}
}

func isBareRepository(dir string) bool {
	for _, name := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}

	return true
}

func originsOf(root string) ([]string, error) {
	var stdout, stderr bytes.Buffer

	cmd := gitutil.Command(context.Background(), root, "config", "--local", "--includes", "--null", "--get-all", "remote.origin.url")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()
	if err == nil {
		return strings.Split(strings.TrimSuffix(stdout.String(), "\x00"), "\x00"), nil
	}

	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == gitExitCodeForAMissingKey {
		return nil, nil
	}

	if belongsToAnotherUser(root) {
		return nil, fmt.Errorf("the repository %q belongs to another user of this machine, so git does not read its remote origin and forge denies it. "+
			"Make your user the owner, or trust the repository with: git config --global --add safe.directory %q", root, root)
	}

	return nil, fmt.Errorf("forge denies the repository %q, because git cannot read its remote origin: %w: %q", root, err, strings.TrimSpace(stderr.String()))
}

func AddressOf(root string) string {
	origins, err := originsOf(root)
	if err != nil || len(origins) == 0 {
		return ""
	}

	address, ok := addressOfRemote(origins[0])
	if !ok {
		return ""
	}

	return address
}

func belongsToAnotherUser(root string) bool {
	for _, name := range []string{root, filepath.Join(root, ".git")} {
		info, err := os.Lstat(name)
		if err != nil {
			continue
		}

		if owner, ok := info.Sys().(*syscall.Stat_t); ok && int(owner.Uid) != os.Geteuid() {
			return true
		}
	}

	return false
}

func addressOfRemote(remote string) (string, bool) {
	host, repositoryPath, ok := splitRemote(remote)
	if !ok {
		return "", false
	}

	repositoryPath = strings.TrimSuffix(strings.Trim(path.Clean("/"+repositoryPath), "/"), ".git")
	address := withLowerCaseHost(host + "/" + repositoryPath)

	return address, isAddress(address)
}

func withLowerCaseHost(address string) string {
	host, rest, found := strings.Cut(address, "/")
	if !found {
		return strings.ToLower(host)
	}

	return strings.ToLower(host) + "/" + rest
}

func isAddress(address string) bool {
	return addressForm.MatchString(address) && path.Clean(address) == address
}

func WithoutLogin(address string) string {
	scheme, rest, hasScheme := strings.Cut(address, "://")
	if !hasScheme {
		scheme, rest = "", address
	}

	isOfTheWeb := hasScheme && scheme != "forge" && scheme != "alias"
	authority, _, _ := strings.Cut(rest, "/")

	if at := strings.LastIndex(rest, "@"); at >= 0 && strings.Contains(rest[:at], ":") {
		rest = rest[at+1:]
	} else if isOfTheWeb {
		rest = rest[strings.LastIndex(authority, "@")+1:]
	}

	if !hasScheme {
		return rest
	}

	shown := scheme + "://" + rest
	if !isOfTheWeb {
		return shown
	}

	if _, err := url.Parse(shown); err != nil {
		return scheme + "://"
	}

	shown, _, _ = strings.Cut(shown, "?")

	return shown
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
