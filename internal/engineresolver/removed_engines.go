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

package engineresolver

import (
	"errors"
	"fmt"
)

var ErrRemovedEngine = errors.New("forge no longer has the engine")

var repairOfRemovedEngine = map[string]string{
	"parallel-builder":            "write each item of spec.builders as its own entry below build",
	"parallel-test-runner":        "write each item of spec.runners as its own entry below test",
	"go-gen-mocks-dep-detector":   "delete the line that names it, go-gen-mocks runs at each build and needs no list of files",
	"go-gen-openapi-dep-detector": "delete the line that names it, go-gen-openapi runs at each build and needs no list of files",
	"go-license-header":           "name license-header, which covers every language and reads spec.holder and spec.exclude",
	"test-report":                 "delete the line testenv, a test stage without it stores its reports",
	"generic-runner":              "delete the line engine of the run target, forge starts spec.command itself",
	"forge-e2e":                   "name go-test and list the test packages in spec.packages, forge-e2e ran only the tests of forge itself",
	"container-build":             "write forge://github.com/alexandremahdhaoui/forge-engine-container/cmd/container-build",
	"container-build-simple":      "write forge://github.com/alexandremahdhaoui/forge-engine-container/cmd/container-build-simple",
	"testenv-kind":                "write forge://github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-kind",
	"testenv-lcr":                 "write forge://github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-lcr",
	"testenv-helm-install":        "write forge://github.com/alexandremahdhaoui/forge-engine-kubernetes/cmd/testenv-helm-install",
}

func refuseRemovedEngine(engineURI, name string) error {
	repair, removed := repairOfRemovedEngine[name]
	if !removed {
		return nil
	}

	return fmt.Errorf("%s: %w %s, %s", engineURI, ErrRemovedEngine, name, repair)
}
