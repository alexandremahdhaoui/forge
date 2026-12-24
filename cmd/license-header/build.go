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
	"time"

	"github.com/alexandremahdhaoui/forge/internal/licenseheader"
	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func Build(ctx context.Context, input mcptypes.BuildInput, spec *Spec) ([]forge.Artifact, error) {
	root := cmp.Or(input.Src, input.RootDir, ".")

	var portions []licenseheader.Portion
	for _, portion := range spec.Portions {
		portions = append(portions, licenseheader.Portion(portion))
	}

	result, err := licenseheader.AddToRepository(ctx, root, spec.Holder, spec.Exclude, portions, time.Now().Year())
	if err != nil {
		return nil, fmt.Errorf("adding license headers: %w", err)
	}

	for _, path := range result.Added {
		fmt.Fprintf(os.Stderr, "header added: %s\n", path)
	}
	for _, note := range result.Notes {
		fmt.Fprintln(os.Stderr, note)
	}
	fmt.Fprintf(
		os.Stderr,
		"license-header: %d file(s) had a header, %d header(s) added, LICENSE %s, left out: %s, unknown language: %s\n",
		result.Licensed, len(result.Added), result.License, result.LeftOut, result.UnknownLanguage,
	)

	return engineframework.One(engineframework.CreateArtifact(
		cmp.Or(input.Name, Name),
		forge.TypeGenerated,
		root,
	)), nil
}
