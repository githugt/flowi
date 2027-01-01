// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

func cleanupNode(params ...any) model.Node {
	n := node("cleanup", params...)
	n.ID = "undo"
	return n
}

func TestCleanup_Given_a_request_and_values_When_it_runs_Then_the_values_are_rendered_now_and_registered(t *testing.T) {
	// Before: n/a. The values are read when the step runs, so a loop registers one removal for each item.
	s, _, rt := flowState()
	s.Vars.Set("made", "o-7")

	out := runOutcome(t, cleanupNode("request", "orders/delete", "with", []model.Field{{Key: "id", Value: "{{vars.made}}"}}, "label", "order {{vars.made}}"), s)

	if len(out.Diags) != 0 || len(rt.cleanups) != 1 {
		t.Fatalf("outcome %+v registered %+v", out, rt.cleanups)
	}
	c := rt.cleanups[0]
	if c.Request != "orders/delete" || c.With["id"] != "o-7" || c.Label != "order o-7" || c.When != "always" || c.Secret {
		t.Errorf("registered %+v", c)
	}
}

func TestCleanup_Given_a_request_the_collection_lacks_Then_the_step_fails_with_FLW_RUN_036(t *testing.T) {
	s, _, rt := flowState()
	rt.noRequest = true

	out := runOutcome(t, cleanupNode("request", "orders/nope"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeRunStepRequestUnknown || out.Diags[0].Args["request"] != "orders/nope" {
		t.Fatalf("outcome %+v", out)
	}
}

func TestCleanup_Given_a_secret_value_Then_the_registration_says_so(t *testing.T) {
	// Before: n/a. A saved report masks the value, so the ledger must not try to send it later.
	s, _, rt := flowState()

	runOutcome(t, cleanupNode("request", "orders/delete", "with", []model.Field{{Key: "token", Value: "{{secret.pw}}"}}), s)

	if len(rt.cleanups) != 1 || !rt.cleanups[0].Secret {
		t.Fatalf("registered %+v", rt.cleanups)
	}
}

func TestCleanupWith_Given_values_Then_text_masked_in_a_stable_shape(t *testing.T) {
	got := CleanupWith(map[string]any{"n": 7, "token": "hunter2"}, vault.NewMasker("hunter2"))

	if got["n"] != "7" || got["token"] == "hunter2" {
		t.Fatalf("with %v", got)
	}
	if CleanupWith(nil, nil) != nil {
		t.Errorf("nothing registered should stay nil")
	}
}

func TestCleanup_Given_a_with_that_is_only_text_Then_the_step_fails_and_nothing_is_registered(t *testing.T) {
	// Before: it was dropped without a word, and the removal was sent without its id.
	for _, typed := range []string{"id: {{vars.made}}", "o-7"} {
		s, _, rt := flowState()
		s.Vars.Set("made", "o-7")

		out := runOutcome(t, cleanupNode("request", "orders/delete", "with", typed), s)

		if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeNodeParam || len(rt.cleanups) != 0 {
			t.Errorf("%q: diags %+v registered %+v", typed, out.Diags, rt.cleanups)
		}
	}
}

func TestCleanup_Given_an_id_that_comes_out_empty_Then_the_step_fails_and_nothing_is_registered(t *testing.T) {
	// Before: the removal was sent without it, to the address of the whole list.
	for _, with := range []any{
		[]model.Field{{Key: "id", Value: "{{vars.made}}"}},
		"{{vars.both}}",
	} {
		s, _, rt := flowState()
		s.Vars.Set("made", nil)
		s.Vars.Set("both", map[string]any{"id": ""})

		out := runOutcome(t, cleanupNode("request", "orders/delete", "with", with), s)

		if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeNodeParam || len(rt.cleanups) != 0 {
			t.Errorf("%v: diags %+v registered %+v", with, out.Diags, rt.cleanups)
		}
	}
}

func TestCleanup_Given_a_value_written_as_empty_Then_it_is_sent_empty(t *testing.T) {
	// Before: n/a. An empty value in the file is what the person means.
	s, _, rt := flowState()

	out := runOutcome(t, cleanupNode("request", "orders/delete", "with", []model.Field{{Key: "reason", Value: ""}}), s)

	if len(out.Diags) != 0 || len(rt.cleanups) != 1 {
		t.Errorf("diags %+v registered %+v", out.Diags, rt.cleanups)
	}
}
