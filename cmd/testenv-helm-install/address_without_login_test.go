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

package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const programThatRepeatsTheAddress = `#!/bin/sh
for argument in "$@"; do
	case "$argument" in
	*://*)
		echo "cannot reach $argument"
		echo "cannot reach $(echo "$argument" | sed 's|?|/index.yaml?|')"
		echo "the login SECRET is wrong"
		;;
	esac
done
exit 1
`

func recordedLog(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	return &logged
}

func TestNoMessageAboutAChartShowsTheLoginOfItsAddress(t *testing.T) {
	directory := t.TempDir()
	for _, program := range []string{"helm", "git"} {
		require.NoError(t, os.WriteFile(filepath.Join(directory, program), []byte(programThatRepeatsTheAddress), 0o755))
	}

	t.Setenv("PATH", directory+":"+os.Getenv("PATH"))

	for _, address := range []string{
		"https://user:SECRET@127.0.0.1:1/charts/app",
		"https://SECRET@127.0.0.1:1/charts/app",
		"https://127.0.0.1:1/charts/app?token=SECRET",
		"https://127.0.0.1:1/charts/app#SECRET",
	} {
		oci := strings.Replace(address, "https://", "oci://", 1)

		for name, chart := range map[string]ChartSpec{
			"helm-repo": {Name: "a", SourceType: "helm-repo", Url: address, ChartName: "a"},
			"git":       {Name: "a", SourceType: "git", Url: address, GitBranch: "main", ChartPath: "a"},
			"oci":       {Name: "a", SourceType: "oci", Url: oci},
		} {
			t.Run(name+" "+address, func(t *testing.T) {
				logged := recordedLog(t)

				err := installChart(chart, "kubeconfig")
				if name == "oci" && strings.Contains(address, "@") {
					require.ErrorContains(t, err, "invalid OCI URL")
				} else {
					require.ErrorContains(t, err, "cannot reach ")
					assert.Contains(t, err.Error(), "://127.0.0.1:1/charts/app")
				}

				assert.NotContains(t, err.Error(), "SECRET")
				assert.NotContains(t, logged.String(), "SECRET")
			})
		}
	}
}

func TestTheAnswerOfABucketIsShownWithoutTheLogin(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "a")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "b")
	t.Setenv("AWS_MAX_ATTEMPTS", "1")

	bucket := httptest.NewServer(http.HandlerFunc(func(answer http.ResponseWriter, _ *http.Request) {
		answer.WriteHeader(http.StatusForbidden)
		_, _ = answer.Write([]byte("<Error><Code>AccessDenied</Code><Message>the login SECRET is wrong</Message></Error>"))
	}))
	t.Cleanup(bucket.Close)

	logged := recordedLog(t)

	err := installChart(ChartSpec{
		Name: "a", SourceType: "s3", Url: strings.Replace(bucket.URL, "://", "://SECRET@", 1), S3BucketName: "b", ChartPath: "a.tgz",
	}, "kubeconfig")
	require.ErrorContains(t, err, "failed to download chart from S3")
	require.ErrorContains(t, err, "the login *** is wrong")
	assert.NotContains(t, err.Error(), "SECRET")
	assert.NotContains(t, logged.String(), "SECRET")
}
