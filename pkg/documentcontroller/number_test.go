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

package documentcontroller

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNumbersCompareWithoutRounding(t *testing.T) {
	inOrder := []string{
		"-.inf", "-1e99999999999999999999", "-1e999999", "-9223372036854775809", "-9223372036854775808", "-1", "-0.5", "-0.05",
		"0", "1e-99999999999999999999", "1e-999999", "0.1", "0.10000000000000000000000000001", "99", "1e2", "0xfe", "0o400",
		"9223372036854775807", "9223372036854775808", "1e999999", ".inf",
	}

	for i, left := range inOrder {
		for j, right := range inOrder {
			order, ok := compareNumbers(left, right)
			require.True(t, ok)

			want := min(max(i-j, -1), 1)
			assert.Equal(t, want, order, "%s %s", left, right)
		}
	}

	for left, right := range map[string]string{"1.0": "1", "-0": "+0.0", "10e-1": "0x1", "0x10": "16", "+.INF": ".inf", "-.0e9": "0"} {
		order, ok := compareNumbers(left, right)
		assert.True(t, ok)
		assert.Zero(t, order, "%s %s", left, right)
	}
}

func TestANumberIsShownWithoutAnExponent(t *testing.T) {
	for written, shown := range map[string]string{
		"1.0": "1", "1.10e-1": "0.11", "-1e-3": "-0.001", "12.5e3": "12500", "-0": "0", "0xFF": "255", "007": "7",
		"9223372036854775807": "9223372036854775807", "1e39": "1000000000000000000000000000000000000000",
		"1e40": "1e40", "1e-39": "0.000000000000000000000000000000000000001", "1e-50": "1e-50", "-.inf": "-.inf",
	} {
		number, ok := numberOf(written)
		require.True(t, ok)
		assert.Equal(t, shown, number.shown(), written)
	}
}

func TestATextIsNoNumber(t *testing.T) {
	for _, text := range []string{"", "-", ".", "e5", "1e", "1e+", "0x", "-0x1", "1_0", "1.2.3", ".nan", "é1"} {
		_, ok := numberOf(text)
		assert.False(t, ok, text)
	}
}
