//go:build unit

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

package engineregistry_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/mod/semver"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/registrytest"
	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

const (
	probe    = "github.com/alexandremahdhaoui/forge-engine-probe/cmd/probe"
	platform = "linux/amd64"
)

var programOfProbe = []byte("the program of probe")

type published struct {
	directory string
	reader    engineregistry.Reader
	key       registrytest.Key
	asked     *atomic.Int32
}

func publish(t *testing.T) published {
	t.Helper()
	allowlisttest.Allow(t)

	directory, key, asked := t.TempDir(), registrytest.NewKey(t), &atomic.Int32{}
	tool := registrytest.Tool(t, directory, probe, programOfProbe)
	for _, release := range tool.Platforms {
		release.Size = 18_400_000
		tool.Platforms = map[string]registrytypes.Platform{platform: release}
	}

	registrytest.Write(t, directory, key, engineregistry.Toolchain, "v0.60.0", tool, registrytypes.Tool{Name: "git-lfs"})

	files := http.FileServer(http.Dir(directory))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		files.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	return published{directory: directory, key: key, asked: asked, reader: engineregistry.Reader{
		Address: engineregistry.Toolchain, Cache: t.TempDir(), Store: t.TempDir(), Mirror: server.URL, Keys: key.PublicKeys,
	}}
}

func (p published) change(t *testing.T, file string, change func([]byte) []byte) {
	t.Helper()

	content, err := os.ReadFile(filepath.Join(p.directory, file))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(p.directory, file), change(content), 0o600))
}

func (p published) start(t *testing.T) (string, error) {
	t.Helper()

	index, err := p.reader.Read(t.Context(), "v0.60.0")
	if err != nil {
		return "", err
	}

	tool, err := engineregistry.Find(index, "probe")
	if err != nil {
		return "", err
	}

	program, _, err := p.reader.Program(t.Context(), index, tool, platform)

	return program, err
}

func changeOneByte(content []byte) []byte {
	changed := append([]byte{}, content...)
	changed[len(changed)/2] ^= 1

	return changed
}

func TestASignedRegistryGivesTheAddressAndTheProgramAndNeedsTheNetworkOnlyOnce(t *testing.T) {
	release := publish(t)

	program, err := release.start(t)
	require.NoError(t, err)

	content, err := os.ReadFile(program)
	require.NoError(t, err)
	require.Equal(t, programOfProbe, content)
	require.EqualValues(t, 3, release.asked.Load())

	release.reader.Mirror = "http://127.0.0.1:1"
	again, err := release.start(t)
	require.NoError(t, err)
	require.Equal(t, program, again)
}

func TestEachDownloadOfAProgramIsNamedOnceWithItsSizeAndACopyInTheCacheNever(t *testing.T) {
	release := publish(t)

	screen, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	require.NoError(t, err)

	stderr := os.Stderr
	os.Stderr = screen
	t.Cleanup(func() { os.Stderr = stderr })

	var starts sync.WaitGroup
	for range 4 {
		starts.Go(func() {
			_, err := release.start(t)
			assert.NoError(t, err)
		})
	}

	starts.Wait()

	_, err = release.start(t)
	require.NoError(t, err)

	said, err := os.ReadFile(screen.Name())
	require.NoError(t, err)
	require.Equal(t, "downloading probe v0.60.0, 18 MB\n", string(said))
}

func TestAProgramStartsRightAfterItsDownloadWhileOtherProgramsStart(t *testing.T) {
	directory := t.TempDir()
	reader := engineregistry.Reader{Store: t.TempDir(), Mirror: directory}
	tool := registrytest.Tool(t, directory, "probe", []byte("#!/bin/sh\nexit 0\n"+strings.Repeat("#", 4<<20)))

	var (
		others sync.WaitGroup
		done   atomic.Bool
	)

	for range 8 {
		others.Go(func() {
			for !done.Load() {
				_ = exec.Command("true").Run()
			}
		})
	}

	for range 30 {
		program, _, err := reader.Program(t.Context(), registrytypes.Index{}, tool, runtime.GOOS+"/"+runtime.GOARCH)
		if !assert.NoError(t, err) || !assert.NoError(t, exec.Command(program).Run()) || !assert.NoError(t, os.Remove(program)) {
			break
		}
	}

	done.Store(true)
	others.Wait()
}

func TestOneChangedByteInAProgramIsRefusedAlthoughOnlyTheRegistryIsSigned(t *testing.T) {
	release := publish(t)
	release.change(t, "probe_linux_amd64", changeOneByte)

	_, err := release.start(t)
	require.ErrorContains(t, err, "the program probe_linux_amd64 has the digest sha256:")
	require.ErrorContains(t, err, "so forge does not start it")

	files, err := filepath.Glob(filepath.Join(release.reader.Store, "blobs", "sha256", "*"))
	require.NoError(t, err)
	require.Empty(t, files, "a refused program stays out of the store")
}

func TestOneChangedByteInAKeptProgramIsRepairedFromTheRelease(t *testing.T) {
	release := publish(t)

	program, err := release.start(t)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(program, 0o755))
	require.NoError(t, os.WriteFile(program, changeOneByte(programOfProbe), 0o755))

	again, err := release.start(t)
	require.NoError(t, err)

	content, err := os.ReadFile(again)
	require.NoError(t, err)
	require.Equal(t, programOfProbe, content)
}

func TestOneChangedByteInTheRegistryOrInItsSignatureIsRefused(t *testing.T) {
	for _, file := range []string{"index.json", "index.json.sig"} {
		release := publish(t)
		release.change(t, file, changeOneByte)

		_, err := release.start(t)
		require.ErrorIs(t, err, engineregistry.ErrUnproven, file)
	}
}

func TestARegistryThatChangedInTheCacheIsNeverUsed(t *testing.T) {
	release := publish(t)

	_, err := release.start(t)
	require.NoError(t, err)

	kept := filepath.Join(release.reader.Cache, engineregistry.Toolchain, "v0.60.0", "index.json")
	content, err := os.ReadFile(kept)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(kept, []byte(strings.Replace(string(content), "forge-engine-probe", "forge-engine-other", 1)), 0o600))

	index, err := release.reader.Read(t.Context(), "v0.60.0")
	require.NoError(t, err)
	require.Equal(t, probe, index.Tools[0].Address)
}

func TestARegistryWithTheKeyOfAStrangerIsRefused(t *testing.T) {
	release := publish(t)
	release.reader.Keys = registrytest.NewKey(t).PublicKeys

	_, err := release.start(t)
	require.ErrorIs(t, err, engineregistry.ErrUnproven)
}

func TestAnOldRegistryUnderANewVersionIsRefused(t *testing.T) {
	release := publish(t)

	_, err := release.reader.Read(t.Context(), "v0.61.0")
	require.ErrorIs(t, err, engineregistry.ErrUnproven)
	require.ErrorContains(t, err, "its source answers with the registry "+engineregistry.Toolchain+" v0.60.0")
}

func TestAReleaseWithoutItsSignatureIsRefusedByName(t *testing.T) {
	release := publish(t)
	require.NoError(t, os.Remove(filepath.Join(release.directory, "index.json.sig")))

	_, err := release.start(t)
	require.ErrorIs(t, err, engineregistry.ErrUnproven)
	require.ErrorContains(t, err, "reading the registry "+engineregistry.Toolchain+" v0.60.0")
	require.ErrorContains(t, err, "its signature index.json.sig is missing")
	require.NotErrorIs(t, err, engineregistry.ErrNoRegistry)
}

func TestAVersionBeforeTheFirstRegistryNeverAsksTheNetwork(t *testing.T) {
	release := publish(t)

	for _, version := range []string{"v0.58.1", "v0.16.0", "v0.60.1-0.20261225111646-736271613b35", "v0.61", "main", ""} {
		_, err := release.reader.Read(t.Context(), version)
		require.ErrorIs(t, err, engineregistry.ErrNoRegistry, version)
	}

	require.Zero(t, release.asked.Load())
}

func TestAFailedDownloadIsNoProofThatTheReleaseHasNoRegistry(t *testing.T) {
	release := publish(t)
	release.reader.Mirror = "http://127.0.0.1:1"

	_, err := release.start(t)
	require.Error(t, err)
	require.NotErrorIs(t, err, engineregistry.ErrNoRegistry)
}

func TestARegistryOutsideOfTheAllowListIsNeverRead(t *testing.T) {
	release := publish(t)
	release.reader.Address = "example.org/stranger/factory"

	_, err := release.start(t)
	require.ErrorContains(t, err, "is not on your allow list")
	require.Zero(t, release.asked.Load())
}

func TestAProgramNamedInTheRegistryButAbsentFromTheReleaseIsRefused(t *testing.T) {
	release := publish(t)
	require.NoError(t, os.Remove(filepath.Join(release.directory, "probe_linux_amd64")))

	_, err := release.start(t)
	require.ErrorContains(t, err, "downloading the program of the engine probe")
	require.NotErrorIs(t, err, engineregistry.ErrNoRegistry)
}

func TestAnUnknownNameIsRefusedWithSimilarNamesAndAProgramThatIsNoEngineToo(t *testing.T) {
	release := publish(t)

	index, err := release.reader.Read(t.Context(), "v0.60.0")
	require.NoError(t, err)

	_, err = engineregistry.Find(index, "prob")
	require.ErrorIs(t, err, engineregistry.ErrUnknownEngine)
	require.ErrorContains(t, err, "the registry "+engineregistry.Toolchain+" v0.60.0 has no engine prob. Similar names: probe")

	_, err = engineregistry.Find(index, "git-lfs")
	require.ErrorContains(t, err, "git-lfs is a program and no engine")
}

func TestEveryReleaseAfterTheLastOneWithoutARegistryHasARegistry(t *testing.T) {
	last := engineregistry.LastReleaseWithoutRegistry
	next := semver.MajorMinor(last) + ".999"

	require.Equal(t, semver.Canonical(last), last)
	require.False(t, engineregistry.HasRegistry(last))
	require.True(t, engineregistry.HasRegistry(next))
	require.False(t, engineregistry.HasRegistry(next+"-0.20261225111646-736271613b35"))
}

func TestSeveralPublicKeysAreReadAndNoKeyIsRefused(t *testing.T) {
	old, current := registrytest.NewKey(t), registrytest.NewKey(t)

	keys, err := engineregistry.ParsePublicKeys([]byte(old.PublicPEM + current.PublicPEM))
	require.NoError(t, err)
	require.Equal(t, append(old.PublicKeys, current.PublicKeys...), keys)

	_, err = engineregistry.ParsePublicKeys(nil)
	require.ErrorIs(t, err, engineregistry.ErrNoKey)
}
