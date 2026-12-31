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

//go:build unit

package main

import "testing"

func TestTheFrontDoorKnowsWhichVerbsAreNotItsOwn(t *testing.T) {
	for _, verb := range []string{"factory", "ci", "register", "cache"} {
		t.Run(verb, func(t *testing.T) {
			if _, _, claimed := delegation(verb, nil); !claimed {
				t.Fatalf("%q fell through to forge's own commands", verb)
			}
		})
	}
}

func TestForgesOwnVerbsAreNotDelegated(t *testing.T) {
	for _, verb := range []string{"build", "test", "run", "list", "clone", ""} {
		t.Run(verb, func(t *testing.T) {
			if tool, _, claimed := delegation(verb, nil); claimed {
				t.Fatalf("%q was delegated to %q; it is forge's own", verb, tool.name)
			}
		})
	}
}

func TestTheCacheVerbTravelsWithItsArguments(t *testing.T) {
	tool, args, ok := delegation("cache", []string{"clean", "--cache", "x"})
	if !ok {
		t.Fatal("cache was not claimed")
	}

	if tool.name != "forge-factory" {
		t.Fatalf("cache went to %q", tool.name)
	}

	want := []string{"cache", "clean", "--cache", "x"}
	if len(args) != len(want) {
		t.Fatalf("got %v, want %v", args, want)
	}

	for i, w := range want {
		if args[i] != w {
			t.Fatalf("got %v, want %v", args, want)
		}
	}
}

func TestEachVerbGoesToItsOwnBinary(t *testing.T) {
	for verb, want := range map[string]string{
		"factory":  "forge-factory",
		"cache":    "forge-factory",
		"ci":       "forge-ci",
		"register": "forge-register",
	} {
		t.Run(verb, func(t *testing.T) {
			tool, _, ok := delegation(verb, nil)
			if !ok {
				t.Fatalf("%q was not claimed", verb)
			}

			if tool.name != want {
				t.Fatalf("%q went to %q, want %q", verb, tool.name, want)
			}

			if tool.module == "" {
				t.Fatalf("%q names no module", verb)
			}
		})
	}
}

func TestOnlyTheFlagsBeforeTheVerbAreForges(t *testing.T) {
	defer func(cwd string) { cwdOverride = cwd }(cwdOverride)

	for name, tc := range map[string]struct {
		argv     []string
		wantVerb string
		wantRest []string
		wantCwd  string
	}{
		"no flags":      {[]string{"build"}, "build", []string{}, ""},
		"cwd then verb": {[]string{"--cwd", "/w", "ci", "apply"}, "ci", []string{"apply"}, "/w"},
		"joined form":   {[]string{"--cwd=/w", "register", "status"}, "register", []string{"status"}, "/w"},
		"the child's own flags": {
			[]string{"ci", "apply", "--config", "theirs.yaml", "--cwd", "/theirs"},
			"ci",
			[]string{"apply", "--config", "theirs.yaml", "--cwd", "/theirs"},
			"",
		},
	} {
		t.Run(name, func(t *testing.T) {
			cwdOverride = ""

			verb, rest := splitLeadingFlags(tc.argv)
			if verb != tc.wantVerb {
				t.Fatalf("verb %q, want %q", verb, tc.wantVerb)
			}

			if len(rest) != len(tc.wantRest) {
				t.Fatalf("rest %v, want %v", rest, tc.wantRest)
			}

			for i, w := range tc.wantRest {
				if rest[i] != w {
					t.Fatalf("rest %v, want %v", rest, tc.wantRest)
				}
			}

			if cwdOverride != tc.wantCwd {
				t.Fatalf("--cwd %q, want %q", cwdOverride, tc.wantCwd)
			}
		})
	}
}

func TestAnUnknownLeadingFlagIsNotEaten(t *testing.T) {
	verb, _ := splitLeadingFlags([]string{"--nope", "build"})
	if verb != "--nope" {
		t.Fatalf("verb %q; an unknown flag must reach the usual error", verb)
	}
}
