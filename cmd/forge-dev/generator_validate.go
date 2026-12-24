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

// ValidateTemplateData contains the data passed to the validate.go.tmpl template.
type ValidateTemplateData struct {
	// PackageName is the Go package name for the generated file.
	PackageName string
	// ChecksumHeader is the checksum header line.
	ChecksumHeader string
	// EngineName is the name of the engine.
	EngineName string
	// Properties contains all Spec properties.
	Properties []PropertySchema
	// Types contains all type definitions for the new kin-openapi-based generation path.
	// When Types is set, templates iterate over Types to generate validation functions.
	// This is nil for the backwards-compatible path.
	Types []ForgeTypeDefinition
	// MainType is the name of the main entry point type (always "Spec").
	MainType string
	// NeedsFmtImport indicates if the generated code needs the fmt import.
	NeedsFmtImport bool
	// SpecTypesContext holds external spec types info (nil when disabled).
	SpecTypesContext *SpecTypesContext
}
