// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func TestToggleBreak_Given_a_step_Then_the_view_lists_it_and_its_card_shows_the_breakpoint(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)

	// Act
	_ = flows.ToggleBreak(v.Node, "verify")
	got := lastView(pub)

	// Assert
	if !slices.Equal(got.Debug.Breaks, []string{"verify"}) || !got.Cards["verify"].Break || got.Cards["login"].Break {
		t.Fatalf("debug %+v verify %+v login %+v", got.Debug, got.Cards["verify"], got.Cards["login"])
	}
	_ = flows.ToggleBreak(v.Node, "verify")
	if len(lastView(pub).Debug.Breaks) != 0 {
		t.Errorf("a second toggle clears it")
	}
}

func TestToggleBreak_Given_a_step_that_is_not_in_the_flow_Then_nothing_is_added(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)

	// Act
	_ = flows.ToggleBreak(v.Node, "ghost")
	_ = flows.ToggleBreak(v.Node, "login")

	// Assert
	if got := lastView(pub).Debug.Breaks; !slices.Equal(got, []string{"login"}) {
		t.Fatalf("breaks %v", got)
	}
}

func TestToggleBreak_Given_a_step_in_the_flow_Then_there_is_no_error_and_a_missing_one_is_refused(t *testing.T) {
	// Before: ToggleBreak returned nothing, so a refused breakpoint vanished without a word.
	flows, v, _ := openTwoUnits(t)

	okErr := flows.ToggleBreak(v.Node, "login")
	err := flows.ToggleBreak(v.Node, "ghost")

	if okErr != nil || err == nil || !strings.Contains(err.Error(), "no step ghost") {
		t.Fatalf("ok %v, ghost %v", okErr, err)
	}
}

func TestDebug_Given_a_pause_Then_the_paused_card_and_the_outputs_of_finished_steps_are_in_the_view(t *testing.T) {
	// Before: the paused step was not marked on the canvas and a finished step's outputs could not be seen or changed.
	flows, v, pub := openRunnable(t, []engine.Event{
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}},
	})
	_ = flows.ToggleBreak(v.Node, "b")

	flows.Debug(v.Node, nil)
	got := lastView(pub)

	if got.Debug.Paused != "b" || !got.Cards["b"].Paused || got.Cards["a"].Paused {
		t.Fatalf("debug %+v cards a %+v b %+v", got.Debug, got.Cards["a"], got.Cards["b"])
	}
	if len(got.Debug.Outputs) != 1 || got.Debug.Outputs[0].Step != "a" || got.Debug.Outputs[0].Values[0].Name != "x" {
		t.Fatalf("outputs %+v", got.Debug.Outputs)
	}
	flows.StopDebugging(v.Node)
	if got := lastView(pub); got.Debug.Paused != "" || got.Cards["b"].Paused || len(got.Debug.Outputs) != 0 {
		t.Errorf("after the session: %+v", got.Debug)
	}
}

func TestSetBreakCondition_Given_a_condition_Then_the_view_lists_it_and_a_bad_one_is_refused_with_the_reason(t *testing.T) {
	// Before: a breakpoint paused every time, and there was nowhere to say "only when".
	flows, v, pub := openTwoUnits(t)

	okErr := flows.SetBreakCondition(v.Node, "verify", `vars.n > 2`)
	got := lastView(pub)
	badErr := flows.SetBreakCondition(v.Node, "login", `vars.n >`)
	ghostErr := flows.SetBreakCondition(v.Node, "ghost", `1 == 1`)

	if okErr != nil || got.Debug.Conditions["verify"] != `vars.n > 2` || !slices.Equal(got.Debug.Breaks, []string{"verify"}) || !got.Cards["verify"].Break {
		t.Fatalf("ok %v debug %+v", okErr, got.Debug)
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "cannot be read") || ghostErr == nil {
		t.Errorf("bad %v ghost %v", badErr, ghostErr)
	}
	if after := lastView(pub); slices.Contains(after.Debug.Breaks, "login") {
		t.Errorf("a refused condition left a breakpoint: %v", after.Debug.Breaks)
	}
}

func TestDebug_Given_a_step_that_failed_Then_the_view_says_the_pause_is_on_a_failure(t *testing.T) {
	// Before: a failed part ended the session, so there was nothing to fix and retry.
	flows, v, pub := openRunnableEnding(t, []engine.Event{engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusFailed}}, engine.StatusFailed)
	_ = flows.ToggleBreak(v.Node, "b")

	flows.Debug(v.Node, nil)
	got := lastView(pub)

	if got.Debug.Paused != "a" || !got.Debug.Failed || !got.Cards["a"].Paused {
		t.Fatalf("debug %+v card a %+v", got.Debug, got.Cards["a"])
	}
}
