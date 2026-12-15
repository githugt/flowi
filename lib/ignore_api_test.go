// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/diag"
)

func TestIgnoreProblem_Given_a_code_only_Then_it_is_left_out_everywhere_in_the_collection(t *testing.T) {
	w, c := petsCollection(t)
	writeKept(t, collectionRoot(t, w, c), "pets.openapi.yaml", bareSpec)

	err := w.Analysis().IgnoreProblem(c, IgnoreRule{Code: diag.CodeSpecInfo})

	if err != nil {
		t.Fatal(err)
	}
	if got := specCodes(w.Maintenance().Validate()); len(got) != 0 {
		t.Fatalf("Validate still reports %v", got)
	}
	if got, _ := w.Specs().Lint(c); len(got) != 0 {
		t.Fatalf("LintSpecs still reports %v", got)
	}
}

func TestIgnoreProblem_Given_a_file_Then_only_that_file_is_left_out(t *testing.T) {
	w, c := petsCollection(t)
	root := collectionRoot(t, w, c)
	writeKept(t, root, "pets.openapi.yaml", bareSpec)
	writeKept(t, root, "cats.openapi.yaml", bareSpec)

	err := w.Analysis().IgnoreProblem(c, IgnoreRule{Code: diag.CodeSpecInfo, File: "descriptions/pets.openapi.yaml"})

	got := w.Maintenance().Validate()
	if err != nil || len(specCodes(got)) != 1 || filepath.Base(got[0].File) != "cats.openapi.yaml" {
		t.Fatalf("err %v, Validate reports %v", err, got)
	}
}

func TestIgnoreProblem_Given_an_error_Then_ErrNotIgnorable_and_nothing_is_written(t *testing.T) {
	w, c := petsCollection(t)
	var errorCode diag.Code
	for _, code := range diag.Codes() {
		if diag.DefaultSeverity(code) == diag.SeverityError {
			errorCode = code
			break
		}
	}

	err := w.Analysis().IgnoreProblem(c, IgnoreRule{Code: errorCode})

	if !errors.Is(err, ErrNotIgnorable) {
		t.Fatalf("err %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(collectionRoot(t, w, c), IgnoredProblemsFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("a file was written: %v", statErr)
	}
}

func TestIgnoreProblem_Given_a_code_that_does_not_exist_Then_ErrNotIgnorable(t *testing.T) {
	w, c := petsCollection(t)

	err := w.Analysis().IgnoreProblem(c, IgnoreRule{Code: "FLW-NOPE-999"})

	if !errors.Is(err, ErrNotIgnorable) {
		t.Fatalf("err %v", err)
	}
}

func TestStopIgnoringProblem_Then_the_problem_is_back_and_the_last_rule_removes_the_file(t *testing.T) {
	w, c := petsCollection(t)
	root := collectionRoot(t, w, c)
	writeKept(t, root, "pets.openapi.yaml", bareSpec)
	rule := IgnoreRule{Code: diag.CodeSpecInfo, File: "descriptions/pets.openapi.yaml"}
	if err := w.Analysis().IgnoreProblem(c, rule); err != nil {
		t.Fatal(err)
	}
	if err := w.Analysis().IgnoreProblem(c, rule); err != nil { // again: still one line
		t.Fatal(err)
	}
	if got, _ := w.Analysis().IgnoredProblems(c); len(got) != 1 || got[0] != rule {
		t.Fatalf("ignored = %v", got)
	}

	err := w.Analysis().StopIgnoringProblem(c, rule)

	if err != nil || len(specCodes(w.Maintenance().Validate())) != 1 {
		t.Fatalf("err %v, Validate reports %v", err, w.Maintenance().Validate())
	}
	if _, statErr := os.Stat(filepath.Join(root, IgnoredProblemsFile)); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the file is still there: %v", statErr)
	}
}

func TestIgnoreRule_Given_a_host_Then_only_problems_about_that_host_match(t *testing.T) {
	root := "/c"
	plain := diag.Diagnostic{Code: diag.CodeLintPlainKey, Location: diag.Location{File: "/c/requests/a.req.yaml"}, Args: map[string]string{"host": "Api.Example.test"}}
	server := diag.Diagnostic{Code: diag.CodeSpecPlaintext, Location: diag.Location{File: "/c/descriptions/a.openapi.yaml"}, Args: map[string]string{"server": "http://api.example.test:8080/v1"}}
	other := diag.Diagnostic{Code: diag.CodeLintPlainKey, Location: diag.Location{File: "/c/requests/b.req.yaml"}, Args: map[string]string{"host": "other.example.test"}}

	rule := IgnoreRule{Code: diag.CodeLintPlainKey, Host: "api.example.test"}

	if !rule.Matches(root, plain) || rule.Matches(root, other) || rule.Matches(root, server) {
		t.Fatal("a host rule should match its host, in any case, and nothing else")
	}
	if h := ProblemHost(server); h != "api.example.test" {
		t.Fatalf("the host of a server problem is %q", h)
	}
}

func TestReadIgnoreFile_Given_hand_written_entries_Then_they_are_read_and_a_typo_loses_only_itself(t *testing.T) {
	file := filepath.Join(t.TempDir(), IgnoredProblemsFile)
	text := "ignore:\n  - code: FLW-SPEC-005\n  - file: requests/x.req.yaml\n  - code: FLW-LINT-005\n    host: a.example.test\n"
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	got, _, _ := readIgnoreFile(file)

	if len(got) != 2 || got[0].Code != diag.CodeSpecSecurity || got[1].Host != "a.example.test" {
		t.Fatalf("rules = %v", got)
	}
}

// Before: a malformed ignore file read as "no rules" without a word, and the next Analysis.IgnoreProblem overwrote it.
func TestIgnoredProblems_Given_a_malformed_file_Then_it_is_an_error_and_a_change_keeps_the_file(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, IgnoredProblemsFile)
	bad := "ignore:\n  - code: [unclosed\n"
	if err := os.WriteFile(file, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}

	rules, data, err := readIgnoreFile(file)
	changeErr := (&Workspace{}).applyIgnoreChange(root, func(r []IgnoreRule) []IgnoreRule { return append(r, IgnoreRule{Code: diag.CodeSpecSecurity}) })

	if err == nil || len(rules) != 0 || string(data) != bad {
		t.Fatalf("rules %v err %v", rules, err)
	}
	if changeErr == nil {
		t.Fatal("a change over a file that was not understood must be refused")
	}
	if got, _ := os.ReadFile(file); string(got) != bad {
		t.Fatalf("the file was rewritten: %q", got)
	}
}

func TestReadIgnoreFile_Given_no_file_Then_no_rules_and_no_error(t *testing.T) {
	rules, data, err := readIgnoreFile(filepath.Join(t.TempDir(), IgnoredProblemsFile))

	if err != nil || rules != nil || data != nil {
		t.Fatalf("rules %v data %q err %v", rules, data, err)
	}
}
