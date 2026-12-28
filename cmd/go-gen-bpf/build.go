// Copyright 2024 Alexandre Mahdhaoui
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
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
	"github.com/alexandremahdhaoui/forge/pkg/forge"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const defaultVersion = "v0.22.0"

func buildBpf2goArgs(src, dest string, spec *Spec) []string {
	tags := spec.Tags
	if len(tags) == 0 {
		tags = []string{"linux"}
	}

	args := []string{
		"--go-package", cmp.Or(spec.GoPackage, filepath.Base(dest)),
		"--output-dir", dest,
		"--output-stem", cmp.Or(spec.OutputStem, "zz_generated"),
		"--tags", strings.Join(tags, ","),
	}

	for _, t := range spec.Types {
		args = append(args, "--type", t)
	}

	args = append(args, spec.Ident, src)

	if len(spec.Cflags) > 0 {
		args = append(args, "--")
		args = append(args, spec.Cflags...)
	}

	return args
}

func Build(ctx context.Context, input mcptypes.BuildInput, spec *Spec) ([]forge.Artifact, error) {
	log.Printf("Generating BPF code for: %s", input.Name)

	if input.Src == "" {
		return nil, fmt.Errorf("src is required")
	}
	if input.Dest == "" {
		return nil, fmt.Errorf("dest is required")
	}

	srcInfo, err := os.Stat(input.Src)
	if err != nil {
		return nil, fmt.Errorf("source file not found: %s", input.Src)
	}
	if srcInfo.IsDir() {
		return nil, fmt.Errorf("src must be a file, not directory")
	}
	log.Printf("Source file: %s", input.Src)

	if err := os.MkdirAll(input.Dest, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create dest directory: %w", err)
	}

	args := []string{"run", "github.com/cilium/ebpf/cmd/bpf2go@" + cmp.Or(spec.Bpf2goVersion, defaultVersion)}
	args = append(args, buildBpf2goArgs(input.Src, input.Dest, spec)...)

	log.Printf("Executing: go %s", strings.Join(args, " "))

	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr

	if spec.Cc != "" {
		cmd.Env = append(os.Environ(), "BPF2GO_CC="+spec.Cc)
	}

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("bpf2go failed: %w", err)
	}

	deps, err := buildDependencies(input.Src, srcInfo)
	if err != nil {
		return nil, fmt.Errorf("failed to build dependencies: %w", err)
	}

	artifact := &forge.Artifact{
		Name:                     input.Name,
		Type:                     forge.TypeBPF,
		Location:                 input.Dest,
		Timestamp:                time.Now().UTC().Format(time.RFC3339),
		Dependencies:             deps,
		DependencyDetectorEngine: "forge://go-gen-bpf",
	}

	log.Printf("Successfully generated BPF code for %s", input.Name)

	return engineframework.One(artifact), nil
}

func buildDependencies(srcPath string, srcInfo os.FileInfo) ([]forge.ArtifactDependency, error) {
	absPath, err := filepath.Abs(srcPath)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve absolute path for %s: %w", srcPath, err)
	}

	dep, err := forge.DependencyOf(absPath)
	if err != nil {
		return nil, err
	}

	return []forge.ArtifactDependency{dep}, nil
}
