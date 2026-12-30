// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

// The methods of this file are offered to the window and were not called by any test.

func TestFlowService_SetOutput_Given_an_output_When_renamed_Then_removed_Then_the_view_follows(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	name, err := flows.AddOutput(v.Node, "token")
	if err != nil {
		t.Fatal(err)
	}

	errSet := flows.SetOutput(v.Node, 0, "session", "string", "{{steps.login.token}}")
	renamed := lastView(pub).Outputs
	errGone := flows.SetOutput(v.Node, 7, "x", "", "")
	errRemove := flows.RemoveOutput(v.Node, 0)

	if name != "token" || errSet != nil || len(renamed) != 1 || renamed[0].Name != "session" {
		t.Errorf("added %q, set %v, outputs %+v", name, errSet, renamed)
	}
	if errGone == nil {
		t.Error("an output that is not there was changed without an error")
	}
	if errRemove != nil || len(lastView(pub).Outputs) != 0 {
		t.Errorf("remove %v, left %+v", errRemove, lastView(pub).Outputs)
	}
	if err := flows.RemoveOutput(v.Node, 0); err == nil {
		t.Error("removing from an empty list gave no error")
	}
}

func TestFlowService_Given_a_group_When_it_is_named_coloured_and_noted_Then_its_box_says_so(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	flows.ToggleSelect(v.Node, "wait")
	id, err := flows.Group(v.Node, "session")
	if err != nil {
		t.Fatal(err)
	}

	errName := flows.RenameGroup(v.Node, id, "sign in")
	errColour := flows.SetGroupColour(v.Node, id, "teal")
	errNote := flows.SetGroupNote(v.Node, id, "slow on staging")

	if errName != nil || errColour != nil || errNote != nil {
		t.Fatalf("errors %v %v %v", errName, errColour, errNote)
	}
	g := lastView(pub).Diagram.Groups
	if len(g) != 1 || g[0].Name != "sign in" || g[0].Colour != "teal" || g[0].Note != "slow on staging" {
		t.Errorf("group %+v", g)
	}
	if err := flows.RenameGroup(v.Node, "no-such-step", "x"); err == nil {
		t.Error("renaming the group of a step that is not there gave no error")
	}
}

func TestFlowService_DeleteImpact_Given_steps_that_are_read_later_Then_it_lists_what_goes(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	got := flows.DeleteImpact(v.Node, []string{"login"})

	if got.Steps != 1 || got.ReadBy == nil {
		t.Errorf("impact %+v", got)
	}
}

func TestFlowService_SetArrowStyle_Given_a_style_that_does_not_exist_Then_it_is_refused(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	if err := flows.SetArrowStyle(v.Node, "wait", "zigzag"); err == nil {
		t.Error("an unknown arrow style was accepted")
	}
	if err := flows.SetArrowStyle(v.Node, "wait", ""); err != nil {
		t.Errorf("the default style: %v", err)
	}
}

func TestFlowService_SetHold_Given_skipped_steps_Then_the_skip_view_says_whether_they_keep_their_values(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	flows.SetHold(v.Node, true)
	on := lastView(pub).Skips.Hold
	flows.SetHold(v.Node, false)

	if !on || lastView(pub).Skips.Hold {
		t.Errorf("hold %v then %v", on, lastView(pub).Skips.Hold)
	}
}

func TestFlowService_Preview_Given_a_step_dragged_over_the_canvas_Then_nothing_is_changed(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	before := order(lastView(pub))

	flows.Preview(v.Node, "wait", "", true, 0, 0, 40)

	if after := order(lastView(pub)); after != before {
		t.Errorf("a preview changed the flow: %q to %q", before, after)
	}
}

func TestFlowService_SetHooks_Given_a_request_step_When_hooks_are_turned_off_Then_the_form_says_so(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	was := lastView(pub).Form

	flows.SetHooks(v.Node, "none")

	if now := lastView(pub).Form; now.Step == nil || was.Step == nil || now.Step.Call == nil {
		t.Fatalf("form %+v", now)
	} else if now.Step.Call.Hooks == was.Step.Call.Hooks {
		t.Errorf("hooks still %q", now.Step.Call.Hooks)
	}
}

func TestFlowService_SaveAsBlueprint_Given_an_open_flow_Then_a_notice_says_it_was_saved(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	flows.SaveAsBlueprint(v.Node, "flows/pair", "Pair")

	notice, ok := pub.last["notice"].(bridge.Notice)
	if !ok || notice.Text == "" {
		t.Errorf("notice %+v", pub.last["notice"])
	}
}

func TestRunnerService_UpdateFlow_Given_nothing_kept_Then_it_says_so_and_once_kept_and_changed_it_saves_again(t *testing.T) {
	app, b, _ := runShop(t)
	if v, err := app.Run().UpdateFlow(); err == nil && v.Notice == "" {
		t.Error("updating with no Run window said nothing")
	}
	_, _ = app.Run().Open("c:C1", "")
	if v, err := app.Run().UpdateFlow(); err != nil || !strings.Contains(v.Notice, "not kept") {
		t.Errorf("updating what was never kept: notice %q err %v", v.Notice, err)
	}
	if _, err := app.Run().SaveAsFlow("Orders smoke"); err != nil {
		t.Fatal(err)
	}
	saved := len(b.SavedFlows)
	_, _ = app.Run().Toggle("orders/get")

	_, err := app.Run().UpdateFlow()

	if err != nil || len(b.SavedFlows) <= saved {
		t.Errorf("update: %v, flows saved %d then %d", err, saved, len(b.SavedFlows))
	}
}

func TestRunnerService_Given_no_Run_window_Then_the_controls_answer_without_one(t *testing.T) {
	app, _, _ := runShop(t)

	app.Run().CancelLoad()
	app.Run().CancelFuzzRun()

	if got := app.Run().ForgetFuzzRun(); got.Phase == "finished" {
		t.Errorf("fuzz run %+v", got)
	}
	if _, err := app.Run().Suggest(""); err == nil {
		t.Error("suggesting with no Run window gave no error")
	}
	if _, err := app.Run().UseSuggestion("orders/get"); err == nil {
		t.Error("using a suggestion with no Run window gave no error")
	}
	if _, err := app.Run().OpenFlow("f:C1:F1"); err == nil {
		t.Error("opening a flow with no Run window gave no error")
	}
}

func TestRunnerService_OpenFlow_Given_the_Run_window_When_a_saved_flow_is_chosen_Then_the_environment_is_kept(t *testing.T) {
	app, _, _ := runShop(t)
	_, _ = app.Run().Open("c:C1", "")
	if _, err := app.Run().SetEnv("staging"); err != nil {
		t.Fatal(err)
	}

	v, err := app.Run().OpenFlow("f:C1:F1")

	if err != nil || v.Scope != "flow" || v.Env != "staging" {
		t.Errorf("scope %q env %q err %v", v.Scope, v.Env, err)
	}
}

func TestRecorderService_Undo_Given_nothing_to_undo_Then_the_calls_stay(t *testing.T) {
	app, _, _ := recordedShop(t, "/orders")
	before := len(app.Recorder().State().Calls)

	app.Recorder().Undo()

	if after := len(app.Recorder().State().Calls); after != before || before != 1 {
		t.Errorf("calls %d then %d", before, after)
	}
}

func TestReplayerService_Given_no_server_running_Then_Stop_Clear_and_Call_answer_empty(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	svc := app.Replayer()

	svc.Stop()
	svc.Clear()
	got := svc.Call(99)

	if got.Seq != 0 || svc.State().State != "stopped" {
		t.Errorf("call %+v, state %q", got, svc.State().State)
	}
}
