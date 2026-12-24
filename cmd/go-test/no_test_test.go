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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func runWithReport(t *testing.T, junit string, spec *Spec) *TestReport {
	t.Helper()

	bin := t.TempDir()
	report := filepath.Join(bin, "report.xml")
	require.NoError(t, os.WriteFile(report, []byte(junit), 0o600))

	script := `#!/bin/sh
while [ $# -gt 0 ]; do
  if [ "$1" = --junitfile ]; then cp '` + report + `' "$2"; fi
  shift
done
`
	require.NoError(t, os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0o700))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	result, _, _, err := runTests("unit", "unit-1", t.TempDir(), spec, nil)
	require.NoError(t, err)

	return result
}

func TestAStageThatFindsNoTestFailsAndNamesTheTagAndThePackages(t *testing.T) {
	const empty = `<testsuites tests="0"></testsuites>`

	report := runWithReport(t, empty, nil)
	require.Equal(t, "failed", report.Status)
	require.Equal(t, "no test found: the build tag unit matches no test in ./...", report.ErrorMessage)

	report = runWithReport(t, empty, &Spec{
		Tags:     []string{"e2e", "slow"},
		Packages: []string{"./test/...", "./cmd/..."},
		Args:     []string{"-run", "TestNothing"},
	})
	require.Equal(t, "failed", report.Status)
	require.Equal(t, "no test found: the build tag e2e,slow matches no test in ./test/... ./cmd/... with the arguments -run TestNothing", report.ErrorMessage)
}

func TestAStageWhoseNumberOfTestsIsUnreadableFails(t *testing.T) {
	report := runWithReport(t, "no xml", nil)
	require.Equal(t, "failed", report.Status)
	require.Contains(t, report.ErrorMessage, "counting the tests: failed to parse JUnit XML")
}

func TestAStageWithATestPasses(t *testing.T) {
	report := runWithReport(t, `<testsuites><testsuite tests="1"></testsuite></testsuites>`, nil)
	require.Equal(t, "passed", report.Status, report.ErrorMessage)
}
