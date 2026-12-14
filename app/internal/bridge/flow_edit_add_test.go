// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
)

func TestAddRequestStep_Given_a_request_id_Then_the_new_step_calls_it_and_an_unknown_id_is_refused(t *testing.T) {
	flows, v, _ := openTwoUnits(t)
	existing := flows.TargetOf(v.Node, "login")
	id := existing[strings.LastIndex(existing, ":")+1:]

	// "Add to flow" in the tree menu does this.
	step, err := flows.AddRequestStep(v.Node, id)
	_, bad := flows.AddRequestStep(v.Node, "nope")

	if err != nil || step == "" || flows.TargetOf(v.Node, step) != existing {
		t.Fatalf("new step %q (%v) calls %q, want %q", step, err, flows.TargetOf(v.Node, step), existing)
	}
	if bad == nil {
		t.Fatal("an unknown request was accepted")
	}
}

// Before: a request put into a flow with "Add to flow" was a bare id and path, so nothing said what the step was for.

func TestAddRequestStep_Given_a_request_Then_the_step_is_named_and_described_by_it(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	existing := flows.TargetOf(v.Node, "login")
	id := existing[strings.LastIndex(existing, ":")+1:]

	step, err := flows.AddRequestStep(v.Node, id)
	flows.Select(v.Node, step)
	got := lastView(pub).Form.Step

	if err != nil || got.Name != "Login" || got.Description != "POST /login" {
		t.Fatalf("step %+v (%v)", got, err)
	}
}

// Before: a step's retries could not be set from the window.
