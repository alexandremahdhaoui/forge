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
	"cmp"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/alexandremahdhaoui/forge/internal/licenseheader"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
	"github.com/google/uuid"
)

func Run(ctx context.Context, input mcptypes.RunInput, spec *Spec) (*forge.TestReport, error) {
	startTime := time.Now()

	var portions []licenseheader.Portion
	for _, portion := range spec.Portions {
		portions = append(portions, licenseheader.Portion(portion))
	}

	result, err := licenseheader.LintRepository(ctx, cmp.Or(input.RootDir, "."), spec.Exclude, portions)
	if err != nil {
		return nil, fmt.Errorf("checking licenses: %w", err)
	}

	for _, note := range result.Notes {
		fmt.Fprintln(os.Stderr, note)
	}
	fmt.Fprintf(
		os.Stderr,
		"license-lint: %d check(s), %d failed, left out: %s, unknown language: %s\n",
		result.Checked, len(result.Problems), result.LeftOut, result.UnknownLanguage,
	)

	report := &forge.TestReport{
		ID:        cmp.Or(input.ID, uuid.New().String()),
		Stage:     input.Stage,
		Status:    "passed",
		StartTime: startTime,
		Duration:  time.Since(startTime).Seconds(),
		TestStats: forge.TestStats{
			Total:  result.Checked,
			Passed: result.Checked - len(result.Problems),
			Failed: len(result.Problems),
		},
	}

	if len(result.Problems) > 0 {
		report.Status = "failed"
		report.ErrorMessage = fmt.Sprintf(
			"%d of %d license checks failed:\n%s",
			len(result.Problems), result.Checked, strings.Join(result.Problems, "\n"),
		)
	}

	return report, nil
}
