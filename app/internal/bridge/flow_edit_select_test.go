// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
)

func TestFlowView_Given_a_named_step_Then_its_card_is_titled_with_the_name_and_keeps_the_id_in_the_tip(t *testing.T) {
	// Before: the Name the Inspector offers was drawn nowhere; every card was titled with its id.
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	_ = flows.SetText(v.Node, "name", "Log in as admin")
	_ = flows.SetText(v.Node, "description", "uses the admin account")

	got := lastView(pub)
	var title, tip string
	for _, c := range got.Cards {
		if c.Title == "Log in as admin" {
			title, tip = c.Title, c.Tip
		}
	}

	if title == "" || !strings.Contains(tip, "(login)") || !strings.Contains(tip, "uses the admin account") {
		t.Fatalf("title %q tip %q in %+v", title, tip, got.Cards)
	}
}

func TestTargetOf_Given_a_request_step_Then_it_names_the_request_row_and_a_wait_step_names_none(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	// Before: nothing could take the user from a step to its request.
	got := flows.TargetOf(v.Node, "login")
	none := flows.TargetOf(v.Node, "wait")

	if !strings.HasPrefix(got, "r:") || strings.Count(got, ":") != 2 {
		t.Errorf("target of login %q, want r:<collection>:<id>", got)
	}
	if none != "" {
		t.Errorf("target of wait %q, want none", none)
	}
}
