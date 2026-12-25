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

package registrytypes

type Index struct {
	Revision  string  `json:"revision"`
	CreatedAt string  `json:"createdAt,omitempty"`
	Release   Release `json:"release,omitempty"`
	Tools     []Tool  `json:"tools"`
}

type Release struct {
	Repo string `json:"repo,omitempty"`
	Tag  string `json:"tag,omitempty"`
}

type Tool struct {
	Name      string              `json:"name"`
	Address   string              `json:"address,omitempty"`
	Kind      string              `json:"kind,omitempty"`
	Platforms map[string]Platform `json:"platforms,omitempty"`
}

type Platform struct {
	Digest string `json:"digest"`
	Size   int64  `json:"size,omitempty"`
	Asset  string `json:"asset"`
}

type Engine struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Kind      string `json:"kind"`
	Directory string `json:"directory"`
}

type Workspace struct {
	Engines []Alias  `json:"engines,omitempty"`
	Modules []Module `json:"modules,omitempty"`
	Members []Engine `json:"members,omitempty"`
}

type Alias struct {
	Alias  string `json:"alias"`
	Engine string `json:"engine"`
}

type Module struct {
	Module  string `json:"module"`
	Version string `json:"version"`
}
