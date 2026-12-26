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
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/engineregistry"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

type failedDownload struct {
	reason  *engineregistry.DownloadError
	engines []string
}

type failedDownloads map[string]failedDownload

func (f failedDownloads) add(engine string, err error) bool {
	var reason *engineregistry.DownloadError
	if !errors.As(err, &reason) {
		return false
	}

	known, repeated := f[reason.Source]
	if !repeated {
		known.reason = reason
	}

	if !slices.Contains(known.engines, engine) {
		known.engines = append(known.engines, engine)
	}

	f[reason.Source] = known

	return true
}

func (f failedDownloads) inOrder() []failedDownload {
	var all []failedDownload

	for _, source := range slices.Sorted(maps.Keys(f)) {
		all = append(all, f[source])
	}

	return all
}

func (f failedDownload) String() string {
	return fmt.Sprintf("%v. These engines come from there: %s", f.reason, strings.Join(slices.Sorted(slices.Values(f.engines)), ", "))
}

func (d *engineDocuments) withOneFindingForEachFailedDownload(findings []documenttypes.Finding) []documenttypes.Finding {
	for _, failed := range d.missing.inOrder() {
		comesFromThere := func(finding documenttypes.Finding) bool {
			return slices.ContainsFunc(failed.engines, func(engine string) bool { return finding.Message == d.refused[engine].Error() })
		}

		first := slices.IndexFunc(findings, comesFromThere)
		if first < 0 {
			continue
		}

		one := findings[first]
		one.Message = failed.String()
		findings = append(slices.DeleteFunc(findings, comesFromThere), one)
	}

	return findings
}

func withOneResultForEachFailedDownload(results []validationResult, startOf func(address string) startOfEngine) []validationResult {
	failed := failedDownloads{}
	results = slices.DeleteFunc(results, func(result validationResult) bool {
		return failed.add(result.Ref.URI, startOf(result.Ref.URI).err)
	})

	for _, one := range failed.inOrder() {
		results = append(results, validationResult{Output: &mcptypes.ConfigValidateOutput{InfraError: one.String()}})
	}

	return results
}
