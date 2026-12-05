// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
)

func TestPanels_IgnoreProblem_Then_the_backend_is_told_and_the_problem_leaves_the_panel(t *testing.T) {
	// Arrange
	app, b := checksApp(t)
	b.Diags = diag.List{diag.New(diag.CodeLintPlainKey, diag.Location{File: "/c/requests/auth/login.req.yaml"}, map[string]string{"field": "url", "scheme": "http", "host": "api.example.test"})}
	app.Panels().RefreshProblems()
	if rows := app.Panels().State().Problems; len(rows) != 1 || rows[0].Ignore == nil || rows[0].Ignore.Host != "api.example.test" || rows[0].Ignore.File != "requests/auth/login.req.yaml" || rows[0].Ignore.Kind != "request" {
		t.Fatalf("before: %+v", rows)
	}

	// Act
	err := app.Panels().IgnoreProblem("C1", "FLW-LINT-005", "requests/auth/login.req.yaml", "")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(b.CallLog(), "IgnoreProblem C1 FLW-LINT-005 requests/auth/login.req.yaml ") {
		t.Fatalf("calls %v", b.CallLog())
	}
	if rows := app.Panels().State().Problems; len(rows) != 0 {
		t.Fatalf("after: %+v", rows)
	}
}

func TestPanels_Given_an_error_Then_the_row_has_nothing_to_ignore_it_by(t *testing.T) {
	// Arrange
	app, b := checksApp(t)
	b.Diags = diag.List{diag.New(diag.CodeYAMLSyntax, diag.Location{File: "/c/requests/auth/login.req.yaml"}, map[string]string{"detail": "bad"})}

	// Act
	app.Panels().RefreshProblems()

	// Assert
	if rows := app.Panels().State().Problems; len(rows) != 1 || rows[0].Ignore != nil {
		t.Fatalf("rows %+v", rows)
	}
}

func TestCollection_IgnoredProblems_and_StopIgnoring_Then_the_list_follows_the_backend(t *testing.T) {
	// Arrange
	app, b := checksApp(t)
	b.Ignored = []flowi.IgnoreRule{{Code: "FLW-SPEC-005"}, {Code: "FLW-LINT-005", Host: "api.example.test"}}

	// Act
	got, err := app.Collection().IgnoredProblems("C1")
	stopErr := app.Collection().StopIgnoring("C1", "FLW-LINT-005", "", "api.example.test")
	left, _ := app.Collection().IgnoredProblems("C1")

	// Assert
	if err != nil || stopErr != nil || len(got) != 2 || got[1].Host != "api.example.test" {
		t.Fatalf("got %+v err %v stop %v", got, err, stopErr)
	}
	if len(left) != 1 || left[0].Code != "FLW-SPEC-005" {
		t.Fatalf("left %+v", left)
	}
}

// Before: nothing recorded where a person said an input comes from.
func TestCollection_DecideLink_and_ForgetLinkDecision_Then_the_backend_holds_the_decision_until_it_is_taken_back(t *testing.T) {
	// Arrange
	app, b := checksApp(t)

	// Act
	err := app.Collection().DecideLink("C1", "orders/get", "orderId", "orders/create", "$.id", true)
	held := len(b.Links)
	rejected := held == 1 && b.Links[0].Rejected
	forgetErr := app.Collection().ForgetLinkDecision("C1", "orders/get", "orderId", "orders/create", "$.id")

	// Assert
	if err != nil || forgetErr != nil || !rejected || len(b.Links) != 0 {
		t.Fatalf("err %v forget %v held %d rejected %v left %+v", err, forgetErr, held, rejected, b.Links)
	}
}
