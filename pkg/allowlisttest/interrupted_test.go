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

package allowlisttest_test

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/alexandremahdhaoui/forge/pkg/allowlisttest"
)

const programEndsItself = "ALLOWLISTTEST_PROGRAM_ENDS_ITSELF"

func TestMain(m *testing.M) {
	os.Exit(allowlisttest.RunWithAllowedFixtures(m))
}

func TestGoWritesNoTelemetryIntoADirectoryThatATestDeletes(t *testing.T) {
	for name, enter := range map[string]func(){"of the test program": func() {}, "of one test": func() { allowlisttest.Allow(t) }} {
		enter()

		mode, err := exec.Command("go", "env", "GOTELEMETRY").Output()
		require.NoError(t, err)
		assert.Equal(t, "off\n", string(mode), name)
	}
}

func TestAProgramThatEndsInTheMiddleOfATestLeavesNoDirectory(t *testing.T) {
	if os.Getenv(programEndsItself) == "true" {
		go panic("the test program ends here")
		time.Sleep(time.Minute)
	}

	temporary := t.TempDir()
	goTest := exec.Command("go", "test", "-tags", "unit", "-count", "1", "-run", t.Name(), ".")
	goTest.Env = append(os.Environ(), programEndsItself+"=true", "TMPDIR="+temporary, "GOTMPDIR=")

	answer, err := goTest.CombinedOutput()
	require.Error(t, err)
	require.Contains(t, string(answer), "the test program ends here")

	left, err := os.ReadDir(temporary)
	require.NoError(t, err)
	assert.Empty(t, left)
}
