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
	"regexp"
	"strings"
)

var (
	reportOfTests       = regexp.MustCompile(`\b[1-9][0-9]* (?:passed|ignored|tests?)\b`)
	reportWithoutTest   = regexp.MustCompile(`(?m)^(?:running 0 tests|test result: ok\. 0 passed|DONE 0 tests)\b`)
	goPackageWithTests  = regexp.MustCompile(`(?m)^ok  \t\S+\t(?:\(cached\)|[0-9.]+s)(.*)$`)
	goPackageWithNoTest = regexp.MustCompile(`(?m)^(?:\?   \t\S+\t\[no test files\]|\t\S+\t\tcoverage: 0\.0% of statements)$`)
)

const goFilterWithoutTest = "[no tests to run]"

func reportsNoTest(output string) bool {
	if reportOfTests.MatchString(output) {
		return false
	}

	emptyPackages := goPackageWithNoTest.MatchString(output)

	for _, line := range goPackageWithTests.FindAllStringSubmatch(output, -1) {
		if !strings.Contains(line[1], goFilterWithoutTest) {
			return false
		}

		emptyPackages = true
	}

	return emptyPackages || reportWithoutTest.MatchString(output)
}
