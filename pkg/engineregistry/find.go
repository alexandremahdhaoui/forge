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

package engineregistry

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/registrytypes"
)

var ErrUnknownEngine = errors.New("no such engine")

const similarNames = 3

func Find(index registrytypes.Index, name string) (registrytypes.Tool, error) {
	var names []string

	for _, tool := range index.Tools {
		switch {
		case tool.Name == name && tool.Address == "":
			return registrytypes.Tool{}, fmt.Errorf("%w: %s is a program and no engine", ErrUnknownEngine, name)
		case tool.Name == name:
			return tool, nil
		case tool.Address != "":
			names = append(names, tool.Name)
		}
	}

	return registrytypes.Tool{}, fmt.Errorf("%w: the registry %s %s has no engine %s. Similar names: %s",
		ErrUnknownEngine, index.Release.Repo, index.Release.Tag, name, Similar(name, names))
}

func FindAddress(index registrytypes.Index, address string) (registrytypes.Tool, bool) {
	for _, tool := range index.Tools {
		if tool.Address == address {
			return tool, true
		}
	}

	return registrytypes.Tool{}, false
}

func Similar(name string, names []string) string {
	nearest := slices.SortedFunc(slices.Values(names), func(left, right string) int {
		return cmp.Or(cmp.Compare(distance(name, left), distance(name, right)), cmp.Compare(left, right))
	})

	return strings.Join(nearest[:min(similarNames, len(nearest))], ", ")
}

func distance(left, right string) int {
	row := make([]int, len(right)+1)
	for column := range row {
		row[column] = column
	}

	for line := range len(left) {
		diagonal := row[0]
		row[0] = line + 1

		for column := range len(right) {
			cost := diagonal
			if left[line] != right[column] {
				cost = 1 + min(diagonal, row[column], row[column+1])
			}

			diagonal, row[column+1] = row[column+1], cost
		}
	}

	return row[len(right)]
}
