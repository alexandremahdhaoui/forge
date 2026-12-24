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

package mcputil

import (
	"errors"
	"fmt"
	"strings"

	"github.com/alexandremahdhaoui/forge/pkg/documentcontroller"
	"github.com/alexandremahdhaoui/forge/pkg/mcptypes"
)

func MistakesOf(err error, fieldWithoutPlace string) []mcptypes.ValidationError {
	var refusal *documentcontroller.Refusal
	if !errors.As(err, &refusal) {
		return []mcptypes.ValidationError{{Field: fieldWithoutPlace, Message: err.Error()}}
	}

	mistakes := make([]mcptypes.ValidationError, len(refusal.Findings))
	for i, finding := range refusal.Findings {
		mistakes[i] = mcptypes.ValidationError{
			Field:   strings.TrimSpace(fmt.Sprintf("%s:%d:%d %s", finding.Path, finding.Line, finding.Column, finding.Field)),
			Message: finding.Message,
		}
	}

	return mistakes
}
