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

package documenttypes

type Document struct {
	Address    string
	Schemas    map[string]*Schema
	Operations []Operation
	Findings   []Finding
}

type Operation struct {
	Method string
	Path   string
	ID     string
}

type Schema struct {
	Ref                  string
	Target               *Schema
	Type                 string
	Description          string
	Format               string
	Nullable             bool
	Properties           []Property
	Required             []string
	AdditionalProperties *Schema
	Items                *Schema
	Enum                 []Scalar
	AllOf                []*Schema
	OneOf                []*Schema
	Discriminator        *Discriminator
	Pattern              string
	Minimum              *Bound
	Maximum              *Bound
	MinLength            *int
	MaxLength            *int
	MinItems             *int
	MaxItems             *int
	Defines              string
	Refers               string
	SpecOf               string
}

type Property struct {
	Name   string
	Schema *Schema
}

type Discriminator struct {
	PropertyName string
	Kinds        []Kind
}

type Kind struct {
	Name   string
	Schema *Schema
}

type Bound struct {
	Text      string
	Exclusive bool
}

type ScalarKind string

const (
	Null    ScalarKind = "null"
	Boolean ScalarKind = "boolean"
	Integer ScalarKind = "integer"
	Number  ScalarKind = "number"
	String  ScalarKind = "string"
)

type Scalar struct {
	Kind ScalarKind
	Text string
}

type Source struct {
	Path     string
	Text     string
	Document *Document
	Schema   string
}

type Rule string

const (
	RuleSyntax        Rule = "syntax"
	RuleUnknownKey    Rule = "unknown-key"
	RuleMissingKey    Rule = "missing-key"
	RuleDuplicateKey  Rule = "duplicate-key"
	RuleWrongType     Rule = "wrong-type"
	RuleUnknownValue  Rule = "unknown-value"
	RuleBounds        Rule = "bounds"
	RulePattern       Rule = "pattern"
	RuleUnknownName   Rule = "unknown-name"
	RuleUnknownEngine Rule = "unknown-engine"
	RuleDocument      Rule = "document"
	RuleRefused       Rule = "refused"
)

type Finding struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndColumn int    `json:"endColumn"`
	Rule      Rule   `json:"rule"`
	Message   string `json:"message"`
	Field     string `json:"-"`
}
