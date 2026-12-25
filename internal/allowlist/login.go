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
	"cmp"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const (
	hidden    = "***"
	userOfGit = "git@"
)

var (
	numberedVersion = regexp.MustCompile(`^v[0-9]`)
	schemeForm      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*$`)
	hostForm        = regexp.MustCompile(`^(\[[0-9A-Fa-f:.]+\]|[A-Za-z0-9._-]*)(:[0-9]*)?$`)
	completeHost    = regexp.MustCompile(`^(\[[0-9A-Fa-f:.]+\]|localhost|[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)+)(:[0-9]*)?$`)
	addressesInText = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]*(["'<>]\S*@[^\s"'<>]*)?`)
)

func RefuseLogin(address string) error {
	if shown := WithoutLogin(address); shown != address {
		return fmt.Errorf("the address %s holds a login, a query, a fragment or a wrong host, write only the host, the path and the version", shown)
	}

	return nil
}

func WithoutLogin(address string) string {
	shown, _, _ := splitLogin(address)

	return shown
}

func TextWithoutLogin(text, address string) string {
	shown, before, after := splitLogin(address)
	text = strings.ReplaceAll(text, address, shown)
	text = addressesInText.ReplaceAllStringFunc(text, WithoutLogin)

	for _, secret := range secretsOf(before, after) {
		text = strings.ReplaceAll(text, secret, hidden)
	}

	return text
}

func splitLogin(address string) (shown, before, after string) {
	scheme, rest, found := strings.Cut(address, "://")
	if !found || !schemeForm.MatchString(scheme) {
		if isLocalPath(address) {
			return address, "", ""
		}

		scheme, rest = "", address
	} else {
		scheme += "://"
	}

	if scheme == "file://" && strings.HasPrefix(rest, "/") {
		return address, "", ""
	}

	isEngine := scheme == "" || scheme == "forge://" || scheme == "alias://"
	start := endOfLogin(rest, isEngine)
	before, kept := rest[:start], rest[start:]

	if end := strings.IndexAny(kept, "?#"); end >= 0 && scheme != "alias://" {
		kept, after = kept[:end], kept[end:]
	}

	host, _, _ := strings.Cut(strings.TrimPrefix(kept, userOfGit), "/")
	host, _, _ = strings.Cut(host, "@")

	if scheme != "" && scheme != "alias://" && !hostForm.MatchString(host) && !strings.HasPrefix(kept, userOfGit) {
		return scheme, before + kept, after
	}

	return scheme + kept, before, after
}

func isLocalPath(address string) bool {
	return !strings.Contains(address, "://") && !strings.HasPrefix(address, "//") &&
		(strings.HasPrefix(address, "/") || strings.HasPrefix(address, "./") || strings.HasPrefix(address, "../"))
}

func endOfLogin(rest string, isEngine bool) int {
	if remote, isGit := strings.CutPrefix(rest, userOfGit); isGit {
		if end := endOfLogin(strings.Replace(remote, ":", "/", 1), true); end > 0 {
			return len(userOfGit) + end
		}

		return 0
	}

	first := rest
	if end := strings.IndexAny(rest, "/?#"); end >= 0 {
		first = rest[:end]
	}

	scope := rest
	if end := strings.IndexAny(rest, "?#"); end >= 0 && (completeHost.MatchString(first) || strings.Contains(first, "@")) {
		scope = rest[:end]
	}

	at := strings.LastIndex(scope, "@")
	if at < 0 {
		return 0
	}

	if !mayBeVersion(scope[:at], scope[at+1:], isEngine) {
		return at + 1
	}

	inner := strings.LastIndex(scope[:at], "@") + 1
	host, path, _ := strings.Cut(scope[inner:at], "/")
	isHost := hostForm.MatchString(host) && (inner == 0 || completeHost.MatchString(host))

	if !isHost || strings.Contains(path, ":") {
		return at + 1
	}

	return inner
}

func mayBeVersion(before, version string, isEngine bool) bool {
	host, _, hasPath := strings.Cut(before, "/")
	start, _, hasSlash := strings.Cut(version, "/")
	startsLikeAVersion := numberedVersion.MatchString(start) || !completeHost.MatchString(start)
	isBehindARepository := hasPath && completeHost.MatchString(host[strings.LastIndex(host, "@")+1:])

	switch {
	case strings.Contains(version, ":"):
		return false
	case hasSlash:
		return isBehindARepository && startsLikeAVersion
	case !isEngine:
		return isBehindARepository
	default:
		return hasPath || startsLikeAVersion
	}
}

func secretsOf(before, after string) []string {
	var secrets []string

	add := func(written string) {
		secrets = append(secrets, written, url.QueryEscape(written), url.PathEscape(written))

		if plain, err := url.PathUnescape(written); err == nil {
			secrets = append(secrets, plain)
		}

		if plain, err := url.QueryUnescape(written); err == nil {
			secrets = append(secrets, plain)
		}
	}

	login := strings.TrimSuffix(before, "@")
	user, password, _ := strings.Cut(login, ":")
	add(login)
	add(user)
	add(password)

	for _, part := range strings.FieldsFunc(after, func(letter rune) bool { return strings.ContainsRune("?#&;", letter) }) {
		_, value, hasValue := strings.Cut(part, "=")
		if !hasValue {
			value = part
		}

		add(value)
	}

	secrets = slices.DeleteFunc(secrets, func(secret string) bool { return secret == "" || secret == "git" })
	slices.SortFunc(secrets, func(left, right string) int {
		return cmp.Or(cmp.Compare(len(right), len(left)), cmp.Compare(left, right))
	})

	return slices.Compact(secrets)
}
