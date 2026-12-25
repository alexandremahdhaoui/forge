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

package enginetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestARawReadOfASpecIsFoundAndATypedOneIsNot(t *testing.T) {
	const head = "package main\n\nfunc Build(input mcptypes.BuildInput, spec *Spec) {\n"

	for body, want := range map[string]int{
		"\t_ = input.Spec[\"dependsOn\"]\n":                             1,
		"\tread(input.Spec)\n":                                          1,
		"\t_ = forge.BuildSpec{Spec: input.Spec}\n":                     1,
		"\traw := input.Spec\n\t_ = raw\n":                              1,
		"\tcopied := input\n\t_ = copied.Spec\n":                        1,
		"\tread(&input)\n":                                              1,
		"\t_ = spec.DependsOn\n":                                        0,
		"\t_ = input.Name\n\tread(input)\n":                             0,
		"\t_ = forge.BuildSpec{Name: input.Name, Spec: spec.ToMap()}\n": 0,
	} {
		assert.Len(t, rawSpecReads(t, "build.go", head+body+"}\n"), want, body)
	}

	for _, function := range []string{
		"func Build(input *mcptypes.BuildInput) { _ = input.Spec }\n",
		"var build = func(input mcptypes.BuildInput) { _ = input.Spec }\n",
		"func Build() { call(func(input mcptypes.BuildInput) { _ = input.Spec }) }\n",
	} {
		assert.Len(t, rawSpecReads(t, "build.go", "package main\n\n"+function), 1, function)
	}

	const unused = "package main\n\nfunc Provides(_ mcptypes.ConfigValidateInput, spec *Spec) { for _, service := range spec.Services { read(service) } }\n"
	assert.Empty(t, rawSpecReads(t, "provides.go", unused), "a parameter with the name _ cannot be read")
}
