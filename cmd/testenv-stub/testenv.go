// Copyright 2024 Alexandre Mahdhaoui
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
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alexandremahdhaoui/forge/pkg/engineframework"
)

const marker = "stub-marker.txt"

func Create(_ context.Context, input engineframework.CreateInput, _ *Spec) (*engineframework.TestEnvArtifact, error) {
	createdAt := time.Now().Format(time.RFC3339)
	path := filepath.Join(input.TmpDir, marker)

	if err := os.WriteFile(path, []byte("stub test environment created at "+createdAt), 0o644); err != nil {
		return nil, fmt.Errorf("writing the marker of the stub test environment %s: %w", input.TestID, err)
	}

	return &engineframework.TestEnvArtifact{
		TestID: input.TestID,
		Files:  map[string]string{"testenv-stub.marker": marker},
		Metadata: map[string]string{
			"testenv-stub.createdAt": createdAt,
			"testenv-stub.testID":    input.TestID,
			"testenv-stub.stage":     input.Stage,
		},
		ManagedResources: []string{path},
		Env:              map[string]string{"TESTENV_STUB_ACTIVE": "true"},
	}, nil
}

func Delete(context.Context, engineframework.DeleteInput, *Spec) error {
	return nil
}
