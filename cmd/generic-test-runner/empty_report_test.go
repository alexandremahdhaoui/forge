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
	"context"
	"testing"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/stretchr/testify/require"
)

func TestACommandThatReportsNoTestFails(t *testing.T) {
	const cargoEmpty = "running 0 tests\n\ntest result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 4 filtered out; finished in 0.00s\n"

	for name, tc := range map[string]struct {
		output string
		status string
	}{
		"cargo without a test":              {cargoEmpty + cargoEmpty, "failed"},
		"cargo with a test in one program":  {cargoEmpty + "test result: ok. 3 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.10s\n", "passed"},
		"cargo with ignored tests":          {"test result: ok. 0 passed; 0 failed; 2 ignored; 0 measured; 0 filtered out; finished in 0.10s\n", "passed"},
		"go without a test file":            {"?   \texample.com/a\t[no test files]\n?   \texample.com/b\t[no test files]\n", "failed"},
		"go with coverage without a test":   {"\texample.com/a\t\tcoverage: 0.0% of statements\n", "failed"},
		"go where the filter finds nothing": {"ok  \texample.com/a\t0.005s [no tests to run]\n", "failed"},
		"go with tests in one package":      {"?   \texample.com/a\t[no test files]\nok  \texample.com/b\t0.005s\n", "passed"},
		"go with cached tests":              {"?   \texample.com/a\t[no test files]\nok  \texample.com/b\t(cached)\n", "passed"},
		"gotestsum without a test":          {"\nDONE 0 tests in 0.010s\n", "failed"},
		"gotestsum with tests":              {"\nDONE 12 tests, 1 skipped in 0.010s\n", "passed"},
		"cargo without a test beside go":    {cargoEmpty + "ok  \texample.com/b\t0.005s\n", "passed"},
		"a command without a test report":   {"all files are fine\n", "passed"},
	} {
		t.Run(name, func(t *testing.T) {
			report, err := Run(context.Background(), mcptypes.RunInput{Stage: "unit"}, &Spec{
				Command: "printf",
				Args:    []string{"%s", tc.output},
			})
			require.NoError(t, err)
			require.Equal(t, tc.status, report.Status, report.ErrorMessage)

			if tc.status == "failed" {
				require.Contains(t, report.ErrorMessage, "no test found: printf %s")
				require.Zero(t, report.TestStats.Total)
			}
		})
	}
}

func TestTheReportOfTestsOnTheErrorOutputCountsToo(t *testing.T) {
	report, err := Run(context.Background(), mcptypes.RunInput{Stage: "unit"}, &Spec{
		Command: "sh",
		Args:    []string{"-c", "echo 'DONE 0 tests in 0.010s' >&2"},
	})
	require.NoError(t, err)
	require.Equal(t, "failed", report.Status)
}
