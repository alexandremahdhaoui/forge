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

package mcputil

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func TestMistakesOfNamesEveryFindingWithItsPlace(t *testing.T) {
	refusal := &documentcontroller.Refusal{Findings: []documenttypes.Finding{
		{Path: "forge.yaml", Line: 3, Column: 5, Field: "build[0].src", Message: "wrong"},
		{Path: "forge.yaml", Line: 4, Column: 1, Message: "broken"},
	}}

	require.Equal(t, []mcptypes.ValidationError{
		{Field: "forge.yaml:3:5 build[0].src", Message: "wrong"},
		{Field: "forge.yaml:4:1", Message: "broken"},
	}, MistakesOf(fmt.Errorf("reading: %w", refusal), "file"))

	require.Equal(t, []mcptypes.ValidationError{{Field: "file", Message: "no such file"}},
		MistakesOf(errors.New("no such file"), "file"))
}
