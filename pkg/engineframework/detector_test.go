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

package engineframework

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNoRefusalOfADetectorShowsTheLoginOfItsAddress(t *testing.T) {
	for _, address := range []string{"docker://SECRET@evil.com/a", "go://SECRET@evil.com/a", "forge://evil.com/a?token=SECRET"} {
		_, _, err := ResolveDetector(address, "v1.2.3")
		require.ErrorContains(t, err, "holds a login", address)
		require.NotContains(t, err.Error(), "SECRET", address)
	}
}
