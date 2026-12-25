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

package forge

import (
	"encoding/json"
	"fmt"
)

type SubengineRecord struct {
	Engine string `json:"engine"`

	RootDir string `json:"rootDir,omitempty"`

	Metadata map[string]string `json:"metadata,omitempty"`

	Env map[string]string `json:"env,omitempty"`

	Spec map[string]any `json:"spec,omitempty"`
}

func (r *SubengineRecord) UnmarshalJSON(data []byte) error {
	var addressOfAnOlderRecord string
	if err := json.Unmarshal(data, &addressOfAnOlderRecord); err == nil {
		*r = SubengineRecord{Engine: addressOfAnOlderRecord}
		return nil
	}

	type fields SubengineRecord
	if err := json.Unmarshal(data, (*fields)(r)); err != nil {
		return fmt.Errorf("reading the record of a subengine: %w", err)
	}

	return nil
}
