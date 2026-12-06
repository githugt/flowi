// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/schemainfer"

	"github.com/githugt/flowi/app/internal/bridge"
)

// Before: drift could only be checked through a flow, so a request no flow calls could not be checked at all.
func TestCollection_CheckRequestDrift_Given_a_request_When_checked_Then_the_page_shows_what_moved_and_says_it_was_sent_on_its_own(t *testing.T) {
	app, b := checksApp(t)
	b.Check.Drift = flowi.DriftReport{Flow: "auth/login", RunStatus: engine.StatusPassed, Requests: []flowi.RequestDrift{
		{Request: "auth/login", Version: "1", Status: 200, Differences: []schemainfer.Difference{{Path: "$.extra", Kind: schemainfer.DriftNew}}},
	}}

	sent, err := app.Collection().CheckRequestDrift("C1", "r:C1:R1")
	page, _ := app.Collection().Page("C1")

	if err != nil || sent.Compared != 1 || sent.Status != "passed" {
		t.Fatalf("sent %+v err %v", sent, err)
	}
	i := slices.IndexFunc(page.Endpoints, func(e bridge.PageEndpoint) bool { return e.Path == "auth/login" })
	d := page.Endpoints[i].Drift
	if !d.Checked || d.New != 1 || !slices.Equal(d.Via, []string{"sent on its own"}) {
		t.Fatalf("drift %+v", d)
	}
	if !slices.ContainsFunc(page.State.Problems, func(p bridge.PageItem) bool { return p.Kind == "drift" && p.Subject == "auth/login" }) {
		t.Errorf("a moved response is a problem: %+v", page.State.Problems)
	}
}

func TestCollection_CheckRequestDrift_Given_a_response_with_nothing_to_compare_Then_it_says_so(t *testing.T) {
	app, b := checksApp(t)
	b.Check.Drift = flowi.DriftReport{Flow: "auth/login", RunStatus: engine.StatusPassed}

	sent, err := app.Collection().CheckRequestDrift("C1", "r:C1:R1")

	if err != nil || sent.Compared != 0 {
		t.Fatalf("sent %+v err %v", sent, err)
	}
}

func TestCollection_CheckRequestDrift_Given_an_unknown_request_or_a_failed_send_Then_an_error(t *testing.T) {
	app, b := checksApp(t)

	if _, err := app.Collection().CheckRequestDrift("C1", "r:C1:nope"); err == nil {
		t.Error("an unknown request was checked")
	}
	if _, err := app.Collection().CheckRequestDrift("nope", "r:nope:R1"); err == nil {
		t.Error("an unknown collection was checked")
	}
	b.Check.Err = errors.New("the request would not send")
	if _, err := app.Collection().CheckRequestDrift("C1", "r:C1:R1"); err == nil {
		t.Error("a send that failed was reported as checked")
	}
}

// Before: the check ran every flow after one general warning, and never said which steps change data.
func TestCollection_DriftWrites_Given_flows_that_write_Then_the_lines_name_the_steps_and_for_all_flows_the_flow(t *testing.T) {
	app, b := checksApp(t)
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "login", Request: "auth/login", What: "POST"}}

	one, err := app.Collection().DriftWrites("C1", "f:C1:F1")
	all, errAll := app.Collection().DriftWrites("C1", "")

	if err != nil || errAll != nil || !slices.Equal(one, []string{"login: POST (auth/login)"}) {
		t.Fatalf("one %v %v", one, err)
	}
	if !slices.Equal(all, []string{"pair · login: POST (auth/login)"}) {
		t.Fatalf("all %v", all)
	}
	b.FlowWritesOf = nil
	if none, _ := app.Collection().DriftWrites("C1", ""); len(none) != 0 {
		t.Errorf("a flow that only reads was listed: %v", none)
	}
	if _, err := app.Collection().DriftWrites("nope", ""); err == nil {
		t.Error("an unknown collection was accepted")
	}
}
