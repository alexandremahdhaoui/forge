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

package engineframework

import (
	"errors"
	"fmt"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func ValidateSpec(openAPIDocument string, spec map[string]any) *mcptypes.ConfigValidateOutput {
	document := documentcontroller.ReadDocument("spec.openapi.yaml", openAPIDocument)
	output := &mcptypes.ConfigValidateOutput{Valid: true}

	for _, finding := range documentcontroller.CheckValue(document, "Spec", spec) {
		field := strings.TrimSuffix("spec."+finding.Field, ".")
		if finding.Path != "" {
			field = fmt.Sprintf("%s:%d:%d %s", finding.Path, finding.Line, finding.Column, finding.Field)
		}

		output.Valid = false
		output.Errors = append(output.Errors, mcptypes.ValidationError{Field: field, Message: finding.Message})
	}

	return output
}

func RefuseSpec(openAPIDocument string, spec map[string]any) error {
	var refusals []error

	for _, mistake := range ValidateSpec(openAPIDocument, spec).Errors {
		refusals = append(refusals, fmt.Errorf("%s: %s", mistake.Field, mistake.Message))
	}

	return errors.Join(refusals...)
}
