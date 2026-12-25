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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

func TestTheDeleteOfAnEngineReceivesTheTypedSpecOfItsCreate(t *testing.T) {
	for _, test := range []struct {
		name     string
		recorded map[string]any
		want     *Spec
	}{
		{"a recorded spec", map[string]any{"enabled": true}, &Spec{Enabled: true}},
		{"no recorded spec", nil, nil},
		{"a recorded spec that does not fit this version", map[string]any{"enabled": "often"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			called := false
			remove := wrapDeleteFunc(func(_ context.Context, _ engineframework.DeleteInput, spec *Spec) error {
				called = true
				assert.Equal(t, test.want, spec)
				return nil
			})

			require.NoError(t, remove(t.Context(), engineframework.DeleteInput{TestID: "a", Spec: test.recorded}))
			assert.True(t, called)
		})
	}
}
