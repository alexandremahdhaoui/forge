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
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

const minimalSpec = `openapi: 3.0.3
info:
  title: fixture Spec Schema
  version: 0.1.0
components:
  schemas:
    Spec:
      type: object
      properties:
        greeting:
          type: string
          description: The greeting.
      required:
        - greeting
`

func writeKindFixture(t *testing.T, dir, forgeDevYaml string) {
	t.Helper()

	createRequiredDocs(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "forge-dev.yaml"), []byte(forgeDevYaml), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "spec.openapi.yaml"), []byte(minimalSpec), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTheBinaryKindEmitsOnlyTheManifestAndDocs(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, `name: plain-tool
kind: binary
version: 0.1.0
runtime:
  env:
    - PLAIN_TOKEN
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
`)

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "plain-tool", Src: dir, Engine: "forge://forge-dev"})
	if err != nil {
		t.Fatalf("generate() for the binary kind: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, GeneratedRunnableFile))
	if err != nil {
		t.Fatalf("the runnable manifest must exist: %v", err)
	}

	for _, want := range []string{"- PLAIN_TOKEN", "- greeting"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("manifest missing %q:\n%s", want, raw)
		}
	}

	for _, doc := range []string{"docs/schema.md", "docs/list.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, doc)); err != nil {
			t.Errorf("the binary kind must emit %s: %v", doc, err)
		}
	}

	for _, code := range []string{GeneratedSpecFile, GeneratedMCPFile, GeneratedMainFile, GeneratedCLIFile} {
		if _, err := os.Stat(filepath.Join(dir, code)); err == nil {
			t.Errorf("the binary kind must not emit %s", code)
		}
	}
}

func cliFixtureYaml() string {
	return `name: fixture-cli
kind: cli
version: 0.1.0
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
layout:
  commands:
    - name: greet
      description: Print the greeting.
    - name: fail
      description: Exit with the given code.
`
}

func TestTheCLIKindGeneratesADispatcherThatRuns(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on this host")
	}

	dir := t.TempDir()
	writeKindFixture(t, dir, cliFixtureYaml())

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fixture-cli\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-cli", Src: dir, Engine: "forge://forge-dev"})
	if err != nil {
		t.Fatalf("generate() for the cli kind: %v", err)
	}

	handlers := `package main

import (
	"fmt"
	"strconv"
)

func NewCLIHandlers() CLIHandlers {
	return CLIHandlers{
		Greet: func(args []string) int {
			fmt.Println("hello", args)

			return 0
		},
		Fail: func(args []string) int {
			code, _ := strconv.Atoi(args[0])

			return code
		},
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "handlers.go"), []byte(handlers), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := filepath.Join(dir, "fixture-cli-bin")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off")

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the fixture cli: %v: %s", err, out)
	}

	run := func(args ...string) (string, int) {
		cmd := exec.Command(binary, args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()

		code := 0
		if exit, ok := err.(*exec.ExitError); ok {
			code = exit.ExitCode()
		}

		return string(out), code
	}

	out, code := run("greet", "world")
	if code != 0 || !strings.Contains(out, "hello [world]") {
		t.Errorf("greet answered %q with code %d", out, code)
	}

	if _, code := run("fail", "4"); code != 4 {
		t.Errorf("fail must propagate the exit code, got %d", code)
	}

	out, code = run("nope")
	if code != 2 || !strings.Contains(out, `unknown command "nope"`) {
		t.Errorf("an unknown command must fail loud, got %q with code %d", out, code)
	}
}

// Regeneration is byte-deterministic: a second generate over the same
// inputs writes the same bytes and reports the same checksum. Whether it
// runs at all is forge's digest rule, not a skip the generator reads out
// of its own output.
func TestTheCLIKindRegeneratesToTheSameBytes(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, cliFixtureYaml())

	input := mcptypes.BuildInput{Name: "fixture-cli", Src: dir, Engine: "forge://forge-dev"}

	first, err := generate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(filepath.Join(dir, GeneratedCLIFile))
	if err != nil {
		t.Fatal(err)
	}

	second, err := generate(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}

	after, err := os.ReadFile(filepath.Join(dir, GeneratedCLIFile))
	if err != nil {
		t.Fatal(err)
	}

	if string(after) != string(before) {
		t.Error("regenerating over unchanged inputs must write the same bytes")
	}

	if first.Version != second.Version {
		t.Errorf("checksums differ: %q vs %q", first.Version, second.Version)
	}
}

type stubGeneratorCaller struct {
	model  GeneratorModel
	answer interface{}
	err    error
}

func (s *stubGeneratorCaller) ResolveEngine(string) (string, []string, error) {
	return "stub", nil, nil
}

func (s *stubGeneratorCaller) CallMCP(_ string, _ []string, _ string, params interface{}) (interface{}, error) {
	if m, ok := params.(GeneratorModel); ok {
		s.model = m
	}

	return s.answer, s.err
}

func withStubGenerator(t *testing.T, stub *stubGeneratorCaller) {
	t.Helper()

	previous := newGeneratorCaller
	newGeneratorCaller = func() generatorCaller { return stub }
	t.Cleanup(func() { newGeneratorCaller = previous })
}

func customKindYaml() string {
	return `name: fixture-gui
kind: gui
generator: forge://example.com/org/gui-gen/engines/gui-gen
version: 0.1.0
language: rust
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
layout:
  windows:
    - name: main-window
`
}

func TestAnExternalGeneratorOwnsACustomKind(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, customKindYaml())

	stub := &stubGeneratorCaller{answer: map[string]interface{}{
		"files": []interface{}{
			map[string]interface{}{"path": "zz_generated_gui.rs", "content": "// gui\n"},
		},
	}}
	withStubGenerator(t, stub)

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-gui", Src: dir, Engine: "forge://forge-dev"})
	if err != nil {
		t.Fatalf("generate() through the external generator: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "zz_generated_gui.rs")); err != nil {
		t.Fatalf("the generator's file must be written: %v", err)
	}

	if stub.model.Kind != "gui" || stub.model.Language != "rust" {
		t.Errorf("the model must carry the cell, got kind %q language %q", stub.model.Kind, stub.model.Language)
	}

	if stub.model.Layout["windows"] == nil {
		t.Errorf("a custom layout must pass through opaquely: %v", stub.model.Layout)
	}

	if !strings.Contains(stub.model.OpenAPISpec, "greeting") {
		t.Error("the model must carry the raw OpenAPI spec")
	}

	if _, err := os.Stat(filepath.Join(dir, GeneratedRunnableFile)); err != nil {
		t.Errorf("core still owns the runnable manifest: %v", err)
	}
}

func TestAGeneratorPathOutsideTheEngineDirFailsLoud(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, customKindYaml())

	stub := &stubGeneratorCaller{answer: map[string]interface{}{
		"files": []interface{}{
			map[string]interface{}{"path": "../escape.rs", "content": "// no\n"},
		},
	}}
	withStubGenerator(t, stub)

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-gui", Src: dir, Engine: "forge://forge-dev"})
	if err == nil || !strings.Contains(err.Error(), "outside the engine directory") {
		t.Fatalf("an escaping path must fail naming the offense, got %v", err)
	}
}

func TestKindValidationRules(t *testing.T) {
	base := func(kind string) *Config {
		c := &Config{Name: "x", Kind: kind, Version: "0.1.0"}
		c.OpenAPI.SpecPath = "./spec.openapi.yaml"
		c.Generate.PackageName = "main"

		return c
	}

	cases := []struct {
		name    string
		config  *Config
		field   string
		message string
	}{
		{
			"a custom kind needs a generator",
			base("gui"),
			"kind", `"gui" is not a builtin kind, so a generator: URI must own it`,
		},
		{
			"the rest-api layout is the paths",
			func() *Config {
				c := base(KindRestAPI)
				c.Layout = &LayoutConfig{Tools: []ToolConfig{{Name: "x"}}}

				return c
			}(),
			"layout", "the rest-api kind's layout is the OpenAPI paths; declare operations in the spec",
		},
		{
			"the folded profile key names its replacement",
			func() *Config { c := base(KindBinary); c.Profile = "builder"; return c }(),
			"profile", "profile was folded into kind; write kind: builder and drop this key",
		},
		{
			"the binary kind has no layout",
			func() *Config {
				c := base(KindBinary)
				c.Layout = &LayoutConfig{Commands: []CommandConfig{{Name: "x", Description: "y"}}}

				return c
			}(),
			"layout", "the binary kind has no layout",
		},
		{
			"the cli kind needs commands",
			base(KindCLI),
			"layout.commands", "at least one command is required for the cli kind",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !hasError(ValidateConfig(tc.config), tc.field, tc.message) {
				t.Errorf("want %s: %s, got %v", tc.field, tc.message, ValidateConfig(tc.config))
			}
		})
	}
}

func TestTheCLIKindIsGoOnlyWithoutAGenerator(t *testing.T) {
	c := &Config{Name: "x", Kind: KindCLI, Version: "0.1.0", Language: "rust"}
	c.OpenAPI.SpecPath = "./spec.openapi.yaml"
	c.Generate.PackageName = "main"
	c.Layout = &LayoutConfig{Commands: []CommandConfig{{Name: "run", Description: "Run."}}}

	if !hasError(ValidateConfig(c), "language", "the builtin cli cell generates go only; name a generator: for another language") {
		t.Errorf("a rust cli without a generator was accepted: %v", ValidateConfig(c))
	}

	c.Generator = "forge://example.com/org/gen/engines/gen"
	if hasError(ValidateConfig(c), "language", "") {
		t.Error("a generator-owned cell must accept any language")
	}
}

func TestAConfigGeneratorFillsTheConfigKeysOfACLICell(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, cliFixtureYaml()+
		"configGenerator: forge://example.com/org/configgen/cmd/configgen-generator\n")

	stub := &stubGeneratorCaller{answer: map[string]interface{}{
		"files": []interface{}{
			map[string]interface{}{"path": "zz_generated.config.go", "content": "package main\n"},
		},
	}}
	withStubGenerator(t, stub)

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-cli", Src: dir, Engine: "forge://forge-dev"})
	if err != nil {
		t.Fatalf("generate() with a config generator: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "zz_generated.config.go")); err != nil {
		t.Fatalf("the config generator's file must be written: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, GeneratedCLIFile)); err != nil {
		t.Fatalf("the builtin cell keeps the dispatcher: %v", err)
	}

	if stub.model.Kind != KindCLI {
		t.Errorf("the model must carry the cell, got kind %q", stub.model.Kind)
	}

	if !strings.Contains(stub.model.OpenAPISpec, "greeting") {
		t.Error("the model must carry the raw OpenAPI spec: the Spec schema decides the keys")
	}
}

func TestConfigGeneratorValidationRules(t *testing.T) {
	base := func(kind string) *Config {
		c := &Config{Name: "x", Kind: kind, Version: "0.1.0"}
		c.OpenAPI.SpecPath = "./spec.openapi.yaml"
		c.Generate.PackageName = "main"
		c.ConfigGenerator = ConfigGeneratorConfig{Engine: "forge://example.com/org/configgen/cmd/configgen-generator"}

		return c
	}

	t.Run("any kind may carry a config generator", func(t *testing.T) {
		for _, kind := range []string{KindMCPServer, KindCLI, KindBinary} {
			c := base(kind)
			for _, e := range ValidateConfig(c) {
				if e.Field == "configGenerator" {
					t.Errorf("kind %s refused a config generator: %v", kind, e)
				}
			}
		}
	})

	t.Run("a generator and a config generator sit together", func(t *testing.T) {
		c := base("gui")
		c.Generator = "forge://example.com/org/gui-gen/engines/gui-gen"

		for _, e := range ValidateConfig(c) {
			if e.Field == "configGenerator" {
				t.Errorf("a generator refused a config generator beside it: %v", e)
			}
		}
	})
}

const restSpec = `openapi: 3.0.3
info:
  title: fixture-rest Spec Schema
  version: 0.1.0
paths:
  /greet/{name}:
    get:
      operationId: greet
      responses:
        "200":
          description: The greeting.
  /healthz:
    get:
      operationId: healthz
      responses:
        "200":
          description: Alive.
components:
  schemas:
    Spec:
      type: object
      properties:
        greeting:
          type: string
          description: The greeting.
`

func restFixtureYaml() string {
	return `name: fixture-rest
kind: rest-api
version: 0.1.0
openapi:
  specPath: ./spec.openapi.yaml
generate:
  packageName: main
  docsBaseURL: https://example.com/raw
`
}

func TestTheRestAPIKindServesTheOpenAPIPaths(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on this host")
	}

	dir := t.TempDir()
	createRequiredDocs(t, dir)

	if err := os.WriteFile(filepath.Join(dir, "forge-dev.yaml"), []byte(restFixtureYaml()), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "spec.openapi.yaml"), []byte(restSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/fixture-rest\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-rest", Src: dir, Engine: "forge://forge-dev"})
	if err != nil {
		t.Fatalf("generate() for the rest-api kind: %v", err)
	}

	handlers := `package main

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

func NewRESTHandlers() RESTHandlers {
	return RESTHandlers{
		Greet: func(w http.ResponseWriter, r *http.Request) {
			switch name := r.PathValue("name"); name {
			case "nobody":
				http.Error(w, "\"nobody\" has no greeting", http.StatusNotFound)
			case "without-a-ticket":
				w.WriteHeader(http.StatusUnauthorized)
			case "too-long":
				http.Error(w, "the name is too long", http.StatusRequestEntityTooLarge)
			case "unknown-status":
				http.Error(w, "a text", 499)
			case "crash":
				panic("the hidden cause")
			case "reads-everything":
				count, err := io.Copy(io.Discard, r.Body)
				fmt.Fprintf(w, "%d bytes and the error %v", count, err)
			case "reads-after-the-status":
				w.WriteHeader(http.StatusCreated)
				count, err := io.Copy(io.Discard, r.Body)
				fmt.Fprintf(w, "%d bytes and the error %v", count, err)
			case "reads-after-a-line":
				fmt.Fprintln(w, "a line")
				count, err := io.Copy(io.Discard, r.Body)
				fmt.Fprintf(w, "%d bytes and the error %v", count, err)
			case "answers-with-many-letters":
				fmt.Fprint(w, strings.Repeat("many letters ", 1000))
			case "reads-and-answers-with-a-large-text":
				_, err := io.Copy(io.Discard, r.Body)
				fmt.Fprint(w, strings.Repeat("a", 32<<20))
				fmt.Fprintf(w, "the text ends with %v and the request with %v", err, r.Context().Err())
			case "answers-with-a-short-and-a-large-text":
				fmt.Fprint(w, strings.Repeat("a", 3000))
				fmt.Fprint(w, strings.Repeat("a", 32<<20))
				fmt.Fprintf(w, "the request ends with %v", r.Context().Err())
			case "answers-slowly":
				w.WriteHeader(http.StatusOK)
				_ = http.NewResponseController(w).Flush()

				select {
				case <-time.After(35 * time.Second):
				case <-r.Context().Done():
				}

				fmt.Fprintf(w, "the request ends with %v", r.Context().Err())
			case "reads-one-letter":
				_, err := r.Body.Read(make([]byte, 1))
				http.Error(w, fmt.Sprintf("the first letter is wrong, %v", err), http.StatusConflict)
			case "takes-over":
				connection, _, err := http.NewResponseController(w).Hijack()
				if err != nil {
					panic(err)
				}

				fmt.Fprint(connection, "HTTP/1.1 299 Own\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
				connection.Close()
			default:
				fmt.Fprintf(w, "hello, %s", name)
			}
		},
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "handlers.go"), []byte(handlers), 0o644); err != nil {
		t.Fatal(err)
	}

	binary := filepath.Join(dir, "fixture-rest-bin")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off")

	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the fixture rest server: %v: %s", err, out)
	}

	var printed strings.Builder

	cmd := exec.Command(binary)
	cmd.Stderr = &printed

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()

		for _, want := range []string{
			"operation Healthz is not implemented",
			"answering GET /greet/{name}: HTTP has no error with the status 499",
			"answering GET /greet/{name}: the hidden cause",
			"ending a connection: the rest of a request did not arrive within 30s",
			"ending a connection: the unread text of a request is longer than the limit of 2097152 bytes",
			"ending a connection: reading the text of a request: invalid byte in chunk length",
			"ending a connection: reading the text of a request: unexpected EOF",
		} {
			if !strings.Contains(printed.String(), want) {
				t.Errorf("the log lacks %q\n%s", want, printed.String())
			}
		}
	})

	var port string
	if _, err := fmt.Fscanf(stdout, "LISTENING %s\n", &port); err != nil {
		t.Fatalf("reading the LISTENING line: %v", err)
	}

	ask := func(method, path string) (*http.Response, string) {
		request, err := http.NewRequestWithContext(t.Context(), method, "http://127.0.0.1:"+port+path, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}

		resp, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer func() { _ = resp.Body.Close() }()

		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}

		return resp, string(body)
	}

	if resp, body := ask(http.MethodGet, "/greet/world"); resp.StatusCode != http.StatusOK || body != "hello, world" {
		t.Errorf("greet answered %d %q", resp.StatusCode, body)
	}

	for _, test := range []struct {
		method, path string
		status       int
		want         string
		header, held string
	}{
		{http.MethodGet, "/greet/nobody", 404, `{"type":"about:blank","title":"Not Found","status":404,"detail":"\"nobody\" has no greeting"}`, "", ""},
		{http.MethodGet, "/greet/without-a-ticket", 401, `{"type":"about:blank","title":"Unauthorized","status":401}`, "WWW-Authenticate", "Bearer"},
		{http.MethodGet, "/greet/too-long", 413, `{"type":"about:blank","title":"Content Too Large","status":413,"detail":"the name is too long"}`, "", ""},
		{http.MethodGet, "/greet/unknown-status", 500, `{"type":"about:blank","title":"Internal Server Error","status":500}`, "", ""},
		{http.MethodGet, "/greet/crash", 500, `{"type":"about:blank","title":"Internal Server Error","status":500}`, "", ""},
		{http.MethodGet, "/healthz", 501, `{"type":"about:blank","title":"Not Implemented","status":501}`, "", ""},
		{http.MethodGet, "/nope", 404, `{"type":"about:blank","title":"Not Found","status":404}`, "", ""},
		{http.MethodPost, "/greet/world", 405, `{"type":"about:blank","title":"Method Not Allowed","status":405}`, "Allow", "GET, HEAD"},
	} {
		resp, body := ask(test.method, test.path)
		if resp.StatusCode != test.status || strings.TrimSpace(body) != test.want || resp.Header.Get("Content-Type") != "application/problem+json" {
			t.Errorf("%s %s answers %d with %q and %q, want %d with %q", test.method, test.path, resp.StatusCode, resp.Header.Get("Content-Type"), body, test.status, test.want)
		}

		if test.header != "" && resp.Header.Get(test.header) != test.held {
			t.Errorf("%s %s answers the header %s with %q, want %q", test.method, test.path, test.header, resp.Header.Get(test.header), test.held)
		}
	}

	checkTheLimitsOfARequest(t, "127.0.0.1:"+port)
}

func checkTheLimitsOfARequest(t *testing.T, address string) {
	t.Helper()

	const (
		limit    = 2_097_152
		noAnswer = ""
		wrong    = "POST /greet/world HTTP/1.1\r\nHost: a\r\n"
		chunked  = "Transfer-Encoding: chunked\r\n\r\n"

		notAllowed = "405 Method Not Allowed"
		tooLong    = "413 Request Entity Too Large"
		tooSlow    = "408 Request Timeout"
		broken     = "400 Bad Request"
	)

	get := func(name string) string { return "GET /greet/" + name + " HTTP/1.1\r\nHost: a\r\n" }
	declared := func(length int) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n", length) }
	unfinished := declared(100) + "a"

	var clients sync.WaitGroup
	defer clients.Wait()

	for name, test := range map[string]struct {
		sent, later string
		isOver      bool
		pause       time.Duration
		want, text  string
	}{
		"a client that sends nothing":                    {want: noAnswer},
		"a client that stops inside the headers":         {sent: wrong, want: noAnswer},
		"a client that stops inside the text":            {sent: wrong + unfinished, want: tooSlow},
		"a client that sends one letter each second":     {sent: wrong + unfinished, later: "a", want: tooSlow},
		"a handler that ignores a text without an end":   {sent: get("world") + unfinished, want: "200 OK", text: "hello, world"},
		"a text with the longest length":                 {sent: wrong + declared(limit) + strings.Repeat("a", limit), want: notAllowed},
		"a declared text above the limit":                {sent: wrong + declared(limit+1), want: tooLong},
		"a text above the limit that waits for 100":      {sent: wrong + "Expect: 100-continue\r\n" + declared(limit+1), want: tooLong},
		"a short text that waits for 100":                {sent: wrong + "Expect: 100-continue\r\n" + declared(3), want: notAllowed},
		"a chunk above the limit":                        {sent: wrong + chunked + fmt.Sprintf("%x\r\n", limit+1) + strings.Repeat("a", limit+1), want: tooLong},
		"a broken chunk":                                 {sent: wrong + chunked + "ZZ\r\na\r\n", want: broken},
		"a text that breaks off":                         {sent: wrong + unfinished, isOver: true, want: broken},
		"a long text for a handler that reads it":        {sent: get("reads-everything") + declared(3*limit) + strings.Repeat("a", 3*limit), want: "200 OK", text: "6291456 bytes and the error <nil>"},
		"a handler that reads one letter of a long text": {sent: get("reads-one-letter") + declared(limit+1) + strings.Repeat("a", limit+1), want: "409 Conflict", text: "the first letter is wrong"},
		"a handler that reads after its status":          {sent: get("reads-after-the-status") + declared(3*limit) + strings.Repeat("a", 3*limit), want: "201 Created", text: "6291456 bytes and the error <nil>"},
		"a handler that reads after its first line":      {sent: get("reads-after-a-line") + declared(3*limit) + strings.Repeat("a", 3*limit), want: "200 OK", text: "a line\n6291456 bytes and the error <nil>"},
		"a long answer to a text without an end":         {sent: get("answers-with-many-letters") + unfinished, want: "200 OK", text: "many letters"},
		"a slow answer to a text that nobody reads":      {sent: get("answers-slowly") + declared(3) + "abc", want: "200 OK", text: "the request ends with <nil>"},
		"a slow reader of an answer to a read text":      {sent: get("reads-and-answers-with-a-large-text") + declared(3) + "abc", pause: 35 * time.Second, want: "200 OK", text: "the text ends with <nil> and the request with <nil>"},
		"a slow reader of an answer to an unread text":   {sent: get("answers-with-a-short-and-a-large-text") + declared(3) + "abc", pause: 35 * time.Second, want: "200 OK", text: "the request ends with <nil>"},
		"a handler that takes over the connection":       {sent: get("takes-over") + "\r\n", want: "299 Own"},
	} {
		clients.Go(func() {
			status, text, err := answerToARawRequest(address, test.sent, test.later, test.isOver, test.pause)
			if status != test.want || !strings.Contains(text, test.text) || (err != nil && test.want != noAnswer) {
				t.Errorf("%s gets %q with %q at its end and the error %v, want %q with %q", name, status, text[max(0, len(text)-200):], err, test.want, test.text)
			}
		})
	}
}

func answerToARawRequest(address, sent, later string, isOver bool, pause time.Duration) (string, string, error) {
	client, err := net.Dial("tcp", address)
	if err != nil {
		return "", "", err
	}

	defer func() { _ = client.Close() }()

	if _, err := io.WriteString(client, sent); err != nil {
		return "", "", err
	}

	if isOver {
		if err := client.(*net.TCPConn).CloseWrite(); err != nil {
			return "", "", err
		}
	}

	answer := bufio.NewReader(client)

	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); {
		if err := client.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			return "", "", err
		}

		if _, err := answer.Peek(1); !errors.Is(err, os.ErrDeadlineExceeded) {
			break
		}

		_, _ = io.WriteString(client, later)
	}

	time.Sleep(pause)

	if err := client.SetReadDeadline(time.Now().Add(time.Minute)); err != nil {
		return "", "", err
	}

	response, err := http.ReadResponse(answer, nil)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return "no end of the connection", "", err
	}

	if err != nil {
		return "", "", err
	}

	defer func() { _ = response.Body.Close() }()

	text, err := io.ReadAll(response.Body)

	return response.Status, string(text), err
}

func TestARestAPISpecWithoutPathsFailsLoud(t *testing.T) {
	dir := t.TempDir()
	writeKindFixture(t, dir, restFixtureYaml())

	_, err := generate(context.Background(), mcptypes.BuildInput{Name: "fixture-rest", Src: dir, Engine: "forge://forge-dev"})
	if err == nil || !strings.Contains(err.Error(), "layout is its paths") {
		t.Fatalf("a pathless rest-api spec must fail naming the gap, got %v", err)
	}
}
