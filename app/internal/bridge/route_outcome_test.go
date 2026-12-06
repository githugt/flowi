// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// routeFixture opens the login request of a collection with a flow that sends it first, waits, then sends verify.
func routeFixture(t *testing.T, saveErr error) (app *bridge.App, backend *vmtest.Backend, node string) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Pair"}, Path: "pair", File: "/c/flows/pair.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
		{ID: "wait", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
		{ID: "verify", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2", Path: "auth/verify"}}},
	}}}
	backend = &vmtest.Backend{Cols: []model.Collection{c}, SaveErr: saveErr}
	app = bridge.NewApp(backend, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	v, err := app.Requests().Open("r:C1:R1")
	if err != nil {
		t.Fatal(err)
	}
	return app, backend, v.Node
}

func TestRequestService_RouteChoices_should_offer_the_steps_after_the_one_that_sends_the_request(t *testing.T) {
	// Before: an outcome got an arrow only by dragging from its port in the flow's canvas.
	app, _, node := routeFixture(t, nil)

	got := app.Requests().RouteChoices(node, "failure")

	var to []string
	for _, c := range got {
		to = append(to, c.ToName)
		if c.FlowNode != "f:C1:F1" || c.From != "login" || c.FlowLabel != "pair" {
			t.Errorf("choice %+v", c)
		}
	}
	if !slices.Equal(to, []string{"wait", "verify"}) {
		t.Fatalf("targets %v", to)
	}
}

func TestRequestService_RouteOutcome_Given_a_flow_that_is_not_open_When_routed_Then_the_arrow_is_saved_and_offered_no_more(t *testing.T) {
	app, backend, node := routeFixture(t, nil)

	err := app.Requests().RouteOutcome(node, "failure", "f:C1:F1", "login", "verify")

	if err != nil {
		t.Fatal(err)
	}
	if len(backend.SavedFlows) != 1 {
		t.Fatalf("%d saves", len(backend.SavedFlows))
	}
	var verify model.Node
	for _, n := range backend.SavedFlows[0].Nodes {
		if n.ID == "verify" {
			verify = n
		}
	}
	if !slices.Equal(verify.AfterFailureOf, []string{"login"}) {
		t.Fatalf("verify %+v", verify)
	}
	for _, c := range app.Requests().RouteChoices(node, "failure") {
		if c.To == "verify" {
			t.Fatalf("the arrow just added is offered again: %+v", c)
		}
	}
	if _, open := app.Flows().Open("f:C1:F1"); open != nil {
		t.Fatal(open)
	}
}

func TestRequestService_RouteOutcome_Given_a_named_outcome_When_routed_Then_the_step_lists_it_after_outcome(t *testing.T) {
	app, backend, node := routeFixture(t, nil)

	err := app.Requests().RouteOutcome(node, "declined", "f:C1:F1", "login", "wait")

	if err != nil || len(backend.SavedFlows) != 1 {
		t.Fatalf("err %v, %d saves", err, len(backend.SavedFlows))
	}
	for _, n := range backend.SavedFlows[0].Nodes {
		if n.ID == "wait" && !slices.Equal(n.AfterOutcome, []string{"login:declined"}) {
			t.Fatalf("wait %+v", n)
		}
	}
}

func TestRequestService_RouteOutcome_Given_a_save_that_fails_Then_nothing_is_added_and_it_says_why(t *testing.T) {
	app, _, node := routeFixture(t, errors.New("disk full"))

	err := app.Requests().RouteOutcome(node, "failure", "f:C1:F1", "login", "verify")

	if err == nil || !strings.Contains(err.Error(), "no arrow was added") {
		t.Fatalf("err %v", err)
	}
}

func TestRequestService_RouteOutcome_Given_a_step_before_the_sender_or_no_outcome_Then_it_is_refused(t *testing.T) {
	app, backend, node := routeFixture(t, nil)

	back := app.Requests().RouteOutcome(node, "failure", "f:C1:F1", "verify", "login")
	none := app.Requests().RouteOutcome(node, "", "f:C1:F1", "login", "verify")

	if back == nil || none == nil || len(backend.SavedFlows) != 0 {
		t.Fatalf("back %v, none %v, %d saves", back, none, len(backend.SavedFlows))
	}
}

func TestRequestService_RouteOutcome_Given_the_flow_is_open_with_unsaved_changes_Then_it_is_refused(t *testing.T) {
	// The save would write the person's half-made edit along with the arrow.
	app, backend, node := routeFixture(t, nil)
	v, _ := app.Flows().Open("f:C1:F1")
	app.Flows().Select(v.Node, "wait")
	if err := app.Flows().SetText(v.Node, "name", "Pause"); err != nil {
		t.Fatal(err)
	}

	err := app.Requests().RouteOutcome(node, "failure", "f:C1:F1", "login", "verify")

	if err == nil || !strings.Contains(err.Error(), "not saved") || len(backend.SavedFlows) != 0 {
		t.Fatalf("err %v, %d saves", err, len(backend.SavedFlows))
	}
}

func TestRequestService_TryResult_should_say_which_body_values_something_reads(t *testing.T) {
	// Before: the response tree could not show which of its values a check, an extraction or a rule depended on.
	reqs, v, _, _ := openLogin(t)
	reqs.SetAssert(v.Node, []string{"response.body.ok == true"})
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "flag", From: "body", Path: "$.ok"}})
	reqs.Send(v.Node, "")

	got := reqs.TryResult(v.Node)

	if len(got.Reads) != 2 || got.Reads[0].Kind != "extract" || got.Reads[0].By != "flag" || got.Reads[0].Path != "$['ok']" || got.Reads[1].Kind != "check" {
		t.Fatalf("reads %+v", got.Reads)
	}
}
