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
	"bytes"
	"fmt"
	"go/format"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documenttypes"
)

// GeneratedRESTFile is the rest-api kind's one generated file: the typed
// handler set, the mux, and the main. The author writes the handlers next
// to it.
const GeneratedRESTFile = "zz_generated.rest.go"

// RESTOperation is one operation of the OpenAPI paths. The rest-api kind's
// layout is exactly this list: the spec declares it, nothing else does.
type RESTOperation struct {
	// Method is the HTTP method, upper case.
	Method string
	// Path is the OpenAPI path. Its {param} segments are Go 1.22 mux
	// patterns verbatim, so the route and the spec cannot drift.
	Path string
	// GoName is the operationId in Go form: the handler field name.
	GoName string
}

// RESTTemplateData feeds the rest template.
type RESTTemplateData struct {
	Name         string
	Version      string
	PackageName  string
	HandlersFunc string
	EnvPrefix    string
	Checksum     string
	Operations   []RESTOperation
}

func restOperations(document *documenttypes.Document) ([]RESTOperation, error) {
	if len(document.Operations) == 0 {
		return nil, fmt.Errorf("reading the OpenAPI paths: a rest-api engine's layout is its paths, and there are none")
	}

	ops := []RESTOperation{}

	for _, operation := range document.Operations {
		if operation.ID == "" {
			return nil, fmt.Errorf("reading %s %s: operationId is required, it names the handler", operation.Method, operation.Path)
		}

		ops = append(ops, RESTOperation{
			Method: operation.Method,
			Path:   operation.Path,
			GoName: toTitle(toCamelCase(operation.ID)),
		})
	}

	return ops, nil
}

func GenerateRESTFile(config *Config, spec *documenttypes.Document, checksum string) ([]byte, error) {
	operations, err := restOperations(spec)
	if err != nil {
		return nil, err
	}

	tmpl, err := parseTemplate("rest.go.tmpl")
	if err != nil {
		return nil, fmt.Errorf("parsing rest template: %w", err)
	}

	handlersFunc := config.Generate.HandlersFunc
	if handlersFunc == "" {
		handlersFunc = "NewRESTHandlers"
	}

	data := RESTTemplateData{
		Name:         config.Name,
		Version:      config.Version,
		PackageName:  config.Generate.PackageName,
		HandlersFunc: handlersFunc,
		EnvPrefix:    envPrefix(config.Name),
		Checksum:     checksum,
		Operations:   operations,
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("executing rest template: %w", err)
	}

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return buf.Bytes(), fmt.Errorf("formatting generated rest code: %w", err)
	}

	return formatted, nil
}

// envPrefix turns rest-demo into REST_DEMO.
func envPrefix(name string) string {
	return strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(name))
}
