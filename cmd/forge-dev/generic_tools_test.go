//go:build unit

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
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func genericConfigWith(tools ...ToolConfig) *Config {
	c := &Config{Name: "ci-state-git", Kind: KindMCPServer, Version: "0.1.0"}
	c.Generate.PackageName = "main"
	if len(tools) > 0 {
		c.Layout = &LayoutConfig{Tools: tools}
	}

	return c
}

func validTool() ToolConfig {
	return ToolConfig{Name: "get", Description: "Read one record.", Input: "StateGetInput", Output: "StateGetOutput"}
}

func hasError(errs []ValidationError, field, message string) bool {
	for _, e := range errs {
		if e.Field == field && e.Message == message {
			return true
		}
	}

	return false
}

func TestGenericRequiresAtLeastOneTool(t *testing.T) {
	errs := ValidateConfig(genericConfigWith())

	if !hasError(errs, "layout.tools", "at least one tool is required for kind: mcp-server") {
		t.Errorf("a generic engine with no tools was accepted: %v", errs)
	}
}

func TestOnlyABuilderAndATestRunnerDeclareMoreToolsThanTheirContract(t *testing.T) {
	for _, kind := range ContractKinds {
		c := genericConfigWith(validTool())
		c.Kind = kind

		refused := hasError(ValidateConfig(c), "layout.tools", "only the kinds mcp-server, builder and test-runner declare tools, the tools of another contract kind belong to its contract")
		if refused != (kind != string(EngineTypeBuilder) && kind != string(EngineTypeTestRunner)) {
			t.Errorf("%s with a tools block: refused is %v", kind, refused)
		}
	}
}

func TestAnEngineMayNotDeclareAToolOfItsContract(t *testing.T) {
	for name, kind := range map[string]EngineType{"build": EngineTypeBuilder, "buildBatch": EngineTypeBuilder, "run": EngineTypeTestRunner} {
		for _, other := range []EngineType{EngineTypeBuilder, EngineTypeTestRunner} {
			c := genericConfigWith(ToolConfig{Name: name, Description: "x", Input: "In"})
			c.Kind = string(other)

			refused := hasError(ValidateConfig(c), "layout.tools[0].name", `"`+name+`" is reserved and registered automatically`)
			if refused != (kind == other) {
				t.Errorf("a %s declared %s: refused is %v", other, name, refused)
			}
		}
	}
}

func TestATestRunnerRegistersItsDeclaredTools(t *testing.T) {
	for hasTools, texts := range map[bool][]string{
		true:  {`Name:        "lint",`, "Lint LintFunc", "runFn TestRunnerFunc, handlers Handlers)", "engineframework.RefuseSpec(openAPIDocument, input.Spec)"},
		false: {"runFn TestRunnerFunc) (*mcpserver.Server, error)"},
	} {
		c := genericConfigWith(ToolConfig{Name: "lint", Description: "Lint one file.", Input: "LintInput", Output: "LintOutput", UseSpec: true})
		c.Kind = string(EngineTypeTestRunner)

		if !hasTools {
			c.Layout = nil
		}

		generated, err := GenerateMCPFile(c, "sum", nil, "openapi: 3.0.3\n")
		if err != nil {
			t.Fatal(err)
		}

		for _, text := range texts {
			if !strings.Contains(string(generated), text) {
				t.Errorf("tools %v: the generated server does not contain %q:\n%s", hasTools, text, generated)
			}
		}
	}
}

// The fold: a contract kind stands on its own, with no profile key and no
// tools list, and validates.
func TestAContractKindNeedsNothingElse(t *testing.T) {
	for _, kind := range ContractKinds {
		c := &Config{Name: "sample-engine", Kind: kind, Version: "0.1.0"}
		c.OpenAPI.SpecPath = "./spec.openapi.yaml"
		c.Generate.PackageName = "main"

		if errs := ValidateConfig(c); len(errs) > 0 {
			t.Errorf("kind %s was refused: %v", kind, errs)
		}
	}
}

// Capabilities belong to the builder contract, named by kind now that the
// profile key is gone.
func TestOnlyTheBuilderKindDeclaresCapabilities(t *testing.T) {
	c := &Config{Name: "sample-engine", Kind: string(EngineTypeTestRunner), Version: "0.1.0"}
	c.OpenAPI.SpecPath = "./spec.openapi.yaml"
	c.Generate.PackageName = "main"
	c.Capabilities = &CapabilitiesConfig{Frozen: true}

	if !hasError(ValidateConfig(c), "capabilities", "only a builder declares capabilities; this engine's kind is test-runner") {
		t.Errorf("a test-runner declared capabilities: %v", ValidateConfig(c))
	}

	c.Kind = string(EngineTypeBuilder)

	if errs := ValidateConfig(c); len(errs) > 0 {
		t.Errorf("a builder was refused its capabilities: %v", errs)
	}
}

func TestAReservedToolNameIsRejected(t *testing.T) {
	for _, name := range []string{"config-validate", "openapi", "docs-list", "docs-get"} {
		errs := ValidateConfig(genericConfigWith(ToolConfig{Name: name, Description: "x", Input: "In"}))

		if !hasError(errs, "layout.tools[0].name", `"`+name+`" is reserved and registered automatically`) {
			t.Errorf("a reserved name was accepted: %v", errs)
		}
	}
}

func TestOnlyAGeneratedGoEngineCallsACheckFunction(t *testing.T) {
	c := genericConfigWith(validTool())
	c.OpenAPI.SpecPath = "./spec.openapi.yaml"
	c.Generate.CheckFunc = "checkCell"

	if errs := ValidateConfig(c); len(errs) > 0 {
		t.Errorf("a go engine was refused its check function: %v", errs)
	}

	c.Language = "python"

	if errs := ValidateConfig(c); !hasError(errs, "generate.checkFunc", "only an engine that forge-dev generates in go calls this function, remove the key") {
		t.Errorf("nobody calls the function of a python engine: %v", errs)
	}
}

func TestDuplicateToolNamesAreRejected(t *testing.T) {
	errs := ValidateConfig(genericConfigWith(validTool(), validTool()))

	if !hasError(errs, "layout.tools[1].name", `duplicate tool name "get"`) {
		t.Errorf("two tools named get were accepted: %v", errs)
	}
}

func TestHandlersFuncDefaults(t *testing.T) {
	if got := genericConfigWith(validTool()).GetHandlersFunc(); got != "NewHandlers" {
		t.Errorf("GetHandlersFunc() = %q, want NewHandlers", got)
	}

	c := genericConfigWith(validTool())
	c.Generate.HandlersFunc = "BuildHandlers"

	if got := c.GetHandlersFunc(); got != "BuildHandlers" {
		t.Errorf("GetHandlersFunc() = %q, want BuildHandlers", got)
	}
}

func TestCamelTurnsAToolNameIntoAnIdentifier(t *testing.T) {
	for in, want := range map[string]string{
		"get":           "Get",
		"state-get":     "StateGet",
		"state_get":     "StateGet",
		"detectDeps":    "DetectDeps",
		"a-b-c":         "ABC",
		"already-Camel": "AlreadyCamel",
	} {
		if got := camel(in); got != want {
			t.Errorf("camel(%q) = %q, want %q", in, got, want)
		}
	}
}

func knownTypes(names ...string) []ForgeTypeDefinition {
	out := make([]ForgeTypeDefinition, 0, len(names))
	for _, n := range names {
		out = append(out, ForgeTypeDefinition{Name: n})
	}

	return out
}

func TestCrossReferenceFindsAMissingSchema(t *testing.T) {
	c := genericConfigWith(validTool())

	errs := ValidateGenericTools(c, knownTypes("Spec", "StateGetInput"))

	if !hasError(errs, "layout.tools[0].output", `schema "StateGetOutput" not found in components.schemas`) {
		t.Errorf("a tool naming a missing output schema was accepted: %v", errs)
	}
}

func TestCrossReferenceRejectsAnEnumOrUnion(t *testing.T) {
	c := genericConfigWith(ToolConfig{Name: "get", Description: "x", Input: "Status"})

	types := []ForgeTypeDefinition{{Name: "Status", IsEnum: true}}

	errs := ValidateGenericTools(c, types)
	if len(errs) == 0 {
		t.Fatal("an enum was accepted as a tool input")
	}

	types = []ForgeTypeDefinition{{Name: "Status", IsUnion: true}}

	if len(ValidateGenericTools(c, types)) == 0 {
		t.Fatal("a union was accepted as a tool input")
	}
}

func TestCrossReferenceCatchesAGeneratedNameCollision(t *testing.T) {
	c := genericConfigWith(ToolConfig{Name: "get", Description: "x", Input: "In"})

	errs := ValidateGenericTools(c, knownTypes("In", "GetFunc"))

	if !hasError(errs, "layout.tools[0].name",
		`tool name "get" generates type "GetFunc", which collides with a schema of that name`) {
		t.Errorf("a tool colliding with a schema was accepted: %v", errs)
	}
}

func TestCrossReferenceCatchesTwoToolsGeneratingOneType(t *testing.T) {
	c := genericConfigWith(
		ToolConfig{Name: "state-get", Description: "x", Input: "In"},
		ToolConfig{Name: "state_get", Description: "x", Input: "In"},
	)

	errs := ValidateGenericTools(c, knownTypes("In"))

	if !hasError(errs, "layout.tools[1].name",
		`tool names "state-get" and "state_get" both generate type "StateGetFunc"`) {
		t.Errorf("two tools generating one type were accepted: %v", errs)
	}
}

func TestCrossReferenceRejectsASchemaNamedHandlers(t *testing.T) {
	c := genericConfigWith(ToolConfig{Name: "get", Description: "x", Input: "In"})

	errs := ValidateGenericTools(c, knownTypes("In", "Handlers"))

	if !hasError(errs, "layout.tools",
		`a schema named "Handlers" collides with the generated Handlers struct`) {
		t.Errorf("a schema named Handlers was accepted: %v", errs)
	}
}

func TestCrossReferenceAlsoRunsForTheToolsOfABuilder(t *testing.T) {
	c := genericConfigWith(validTool())
	c.Kind = string(EngineTypeBuilder)

	if errs := ValidateGenericTools(c, nil); !hasError(errs, "layout.tools[0].input", `schema "StateGetInput" not found in components.schemas`) {
		t.Errorf("a builder declared a tool without its schema: %v", errs)
	}

	if errs := ValidateGenericTools(&Config{Kind: string(EngineTypeBuilder)}, knownTypes("Handlers")); errs != nil {
		t.Errorf("a builder without tools was refused: %v", errs)
	}
}

func TestBuildGenericToolsResolvesEveryField(t *testing.T) {
	c := genericConfigWith(
		ToolConfig{Name: "state-get", Description: "Read.", Input: "In", Output: "Out", UseSpec: true},
		ToolConfig{Name: "ping", Description: "Nothing.", Input: "In"},
	)

	tools := BuildGenericTools(c, nil)

	if len(tools) != 2 {
		t.Fatalf("got %d tools, want 2", len(tools))
	}

	if tools[0].GoName != "StateGet" || tools[0].FuncType != "StateGetFunc" {
		t.Errorf("first tool resolved to %+v", tools[0])
	}

	if tools[0].InputType != "In" || tools[0].OutputType != "Out" || !tools[0].UseSpec {
		t.Errorf("first tool types resolved to %+v", tools[0])
	}

	if tools[1].OutputType != "" {
		t.Errorf("a tool with no output resolved an output type: %q", tools[1].OutputType)
	}
}

func TestBuildGenericToolsQualifiesExternalSpecTypes(t *testing.T) {
	c := genericConfigWith(validTool())

	tools := BuildGenericTools(c, &SpecTypesContext{Prefix: "citypes."})

	if tools[0].InputType != "citypes.StateGetInput" {
		t.Errorf("input type = %q, want the package prefix", tools[0].InputType)
	}

	if tools[0].OutputType != "citypes.StateGetOutput" {
		t.Errorf("output type = %q, want the package prefix", tools[0].OutputType)
	}
}

func TestAFreeFormSchemaBecomesAMapNotAnEmptyStruct(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "spec.openapi.yaml")

	if err := os.WriteFile(specPath, []byte(`openapi: 3.0.3
info:
  title: t
  version: "1"
paths: {}
components:
  schemas:
    Spec:
      type: object
      additionalProperties: true
      description: Engine specific configuration.
    Labels:
      type: object
      additionalProperties:
        type: string
    Held:
      type: object
      properties:
        name:
          type: string
`), 0o600); err != nil {
		t.Fatal(err)
	}

	spec, err := LoadOpenAPISpec(newCellFiles(nil), specPath)
	if err != nil {
		t.Fatal(err)
	}

	types, err := GenerateForgeTypes(spec, "main")
	if err != nil {
		t.Fatal(err)
	}

	byName := map[string]ForgeTypeDefinition{}
	for _, td := range types {
		byName[td.Name] = td
	}

	if !byName["Spec"].IsMap {
		t.Error("a free form object must be a map, or it drops everything the caller sent")
	}

	if got := byName["Spec"].MapValueType; got != "interface{}" {
		t.Errorf("Spec value type = %q, want interface{}", got)
	}

	if got := byName["Labels"].MapValueType; got != "string" {
		t.Errorf("Labels value type = %q, want string", got)
	}

	if byName["Held"].IsMap {
		t.Error("an object with properties is a struct")
	}
}

func TestAPropertyReferencingAnEnumParsesAsAString(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "spec.openapi.yaml")

	if err := os.WriteFile(specPath, []byte(`openapi: 3.0.3
info:
  title: t
  version: "1"
paths: {}
components:
  schemas:
    Spec:
      type: object
      additionalProperties: true
    Status:
      type: string
      enum:
        - passed
        - failed
    Run:
      type: object
      required:
        - status
      properties:
        status:
          $ref: '#/components/schemas/Status'
`), 0o600); err != nil {
		t.Fatal(err)
	}

	spec, err := LoadOpenAPISpec(newCellFiles(nil), specPath)
	if err != nil {
		t.Fatal(err)
	}

	types, err := GenerateForgeTypes(spec, "main")
	if err != nil {
		t.Fatal(err)
	}

	for _, td := range types {
		if td.Name != "Run" {
			continue
		}

		for _, p := range td.Properties {
			if p.JsonName != "status" {
				continue
			}

			if !p.IsEnumRef {
				t.Fatal("a property referencing an enum must parse as a string, " +
					"because an enum has no FromMap to call")
			}

			return
		}
	}

	t.Fatal("Run.status not found")
}
