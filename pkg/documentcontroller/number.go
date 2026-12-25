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
	"cmp"
	"math/big"
	"strconv"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

const (
	mostShownDigits = 40
	largestExponent = 1 << 60
)

type exactNumber struct {
	written           string
	negative          bool
	infinite          bool
	digits            string
	digitsBeforePoint int
}

func numberOf(written string) (exactNumber, bool) {
	number := exactNumber{written: written}

	switch plainKind(written) {
	case documenttypes.Integer:
		written = decimal(written)
	case documenttypes.Number:
	default:
		return number, false
	}

	unsigned := strings.ToLower(strings.TrimLeft(written, "+-"))
	if unsigned == ".nan" {
		return number, false
	}

	number.negative = strings.HasPrefix(written, "-")
	number.infinite = unsigned == ".inf"

	if number.infinite {
		return number, true
	}

	mantissa, exponent, _ := strings.Cut(unsigned, "e")
	whole, rest, _ := strings.Cut(mantissa, ".")
	withoutStart := strings.TrimLeft(whole+rest, "0")
	number.digits = strings.TrimRight(withoutStart, "0")

	if number.digits == "" {
		number.negative = false
		return number, true
	}

	number.digitsBeforePoint = exponentOf(exponent) + len(whole) - (len(whole+rest) - len(withoutStart))

	return number, true
}

func exponentOf(written string) int {
	exponent, _ := strconv.Atoi(written)
	return min(max(exponent, -largestExponent), largestExponent)
}

func (n exactNumber) compare(other exactNumber) int {
	switch {
	case n.negative && other.negative:
		return other.compareSize(n)
	case n.negative:
		return -1
	case other.negative:
		return 1
	default:
		return n.compareSize(other)
	}
}

func (n exactNumber) compareSize(other exactNumber) int {
	if n.infinite || other.infinite {
		return compareFlags(n.infinite, other.infinite)
	}

	return cmp.Or(
		compareFlags(n.digits != "", other.digits != ""),
		cmp.Compare(n.digitsBeforePoint, other.digitsBeforePoint),
		cmp.Compare(n.digits, other.digits),
	)
}

func compareFlags(left, right bool) int {
	switch {
	case left == right:
		return 0
	case left:
		return 1
	default:
		return -1
	}
}

func (n exactNumber) shown() string {
	zerosBefore := max(1-n.digitsBeforePoint, 0)
	if n.infinite || max(len(n.digits), n.digitsBeforePoint)+zerosBefore > mostShownDigits {
		return n.written
	}

	digits := strings.Repeat("0", zerosBefore) + n.digits + strings.Repeat("0", max(n.digitsBeforePoint-len(n.digits), 0))
	shown := digits[:n.digitsBeforePoint+zerosBefore]

	if rest := digits[n.digitsBeforePoint+zerosBefore:]; rest != "" {
		shown += "." + rest
	}

	if n.negative {
		shown = "-" + shown
	}

	return shown
}

func decimal(integer string) string {
	digits, base := integer, 10

	switch {
	case strings.HasPrefix(integer, "0x"):
		digits, base = integer[2:], 16
	case strings.HasPrefix(integer, "0o"):
		digits, base = integer[2:], 8
	}

	whole, ok := new(big.Int).SetString(digits, base)
	if !ok {
		return integer
	}

	return whole.String()
}

func nearestFloat(number string) float64 {
	if plainKind(number) == documenttypes.Integer {
		number = decimal(number)
	}

	withoutPoint := strings.NewReplacer(".inf", "inf", ".nan", "nan").Replace(strings.ToLower(number))
	float, _ := strconv.ParseFloat(withoutPoint, 64)

	return float
}
