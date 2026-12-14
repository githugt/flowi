// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestFlowService_Open_should_show_cards_for_each_unit(t *testing.T) {
	_, v, _ := openSignup(t)

	if v.Name != "Signup" || len(v.Diagram.Units) == 0 {
		t.Fatalf("view %+v", v)
	}
	u := v.Diagram.Units[0]
	if v.Cards[u.ID].Title == "" {
		t.Fatalf("no card for %s: %+v", u.ID, v.Cards)
	}
}

func TestFlowService_Insert_then_Undo_should_publish_each_state(t *testing.T) {
	flows, v, pub := openSignup(t)

	id := flows.Insert(v.Node, "log", "$.nodes", 1)
	inserted := pub.last["flow"].(bridge.FlowView)
	flows.Undo(v.Node)
	undone := pub.last["flow"].(bridge.FlowView)

	if id == "" || !inserted.Dirty || !inserted.CanUndo || order(inserted) != "a,log,b" || order(undone) != "a,b" {
		t.Fatalf("inserted %q: %+v / undone %+v", id, inserted, undone)
	}
}

func TestFlowService_Open_should_refuse_a_node_that_is_not_a_flow(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	_, err := app.Flows().Open(req.ID)

	if err == nil {
		t.Fatal("opened a request as a flow")
	}
}

func TestFlowService_Select_should_show_the_step_in_the_inspector(t *testing.T) {
	flows, v, pub := openSignup(t)

	flows.Select(v.Node, "b")
	got := lastView(pub)

	if got.Selected != "b" || got.Form.Step == nil || got.Form.Step.Type != "log" || !slices.Equal(got.Selection, []string{"b"}) {
		t.Fatalf("selected %q, form %+v, selection %v", got.Selected, got.Form.Step, got.Selection)
	}
}

func TestFlowService_SetText_then_SetParam_should_edit_the_selected_step(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "b")

	err := flows.SetText(v.Node, "name", "Say hi")
	flows.SetParam(v.Node, "value", "hello")
	step := lastView(pub).Form.Step

	if err != nil || step.Name != "Say hi" {
		t.Fatalf("name %q, err %v", step.Name, err)
	}
	var value string
	for _, p := range step.Params {
		if p.Name == "value" {
			value = p.Value
		}
	}
	if value != "hello" {
		t.Fatalf("params %+v", step.Params)
	}
}

func TestFlowService_SetText_should_refuse_a_bad_timeout(t *testing.T) {
	flows, v, _ := openSignup(t)
	flows.Select(v.Node, "b")

	err := flows.SetText(v.Node, "timeout", "soon")

	if err == nil {
		t.Fatal("accepted a timeout that is not a duration")
	}
}

func TestFlowService_AddStep_should_append_and_select_when_not_placed(t *testing.T) {
	flows, v, pub := openSignup(t)

	id := flows.AddStep(v.Node, "log", 0, 0, 0, false)
	got := lastView(pub)

	if id == "" || got.Selected != id || order(got) != "a,b,"+id {
		t.Fatalf("id %q, selected %q, order %q", id, got.Selected, order(got))
	}
}

// Before: the popup could not add a note, so a flow could be annotated only by editing its file.
func TestFlowService_AddStep_Given_a_note_Then_its_text_can_be_written_and_the_card_shows_it(t *testing.T) {
	flows, v, pub := openSignup(t)

	id := flows.AddStep(v.Node, "note", 0, 0, 0, false)
	flows.SetParam(v.Node, "text", "Sign-up needs the staging mail catcher")
	got := lastView(pub)

	var text string
	for _, p := range got.Form.Step.Params {
		if p.Name == "text" {
			text = p.Value
		}
	}
	if got.Selected != id || got.Form.Step.Type != "note" || text != "Sign-up needs the staging mail catcher" {
		t.Fatalf("selected %q, type %q, params %+v", got.Selected, got.Form.Step.Type, got.Form.Step.Params)
	}
	if c := got.Cards[id]; c.Face.Badge != "NOTE" || c.Face.Subline != text {
		t.Fatalf("card %+v", c.Face)
	}
}

// Behaviour change: a step added from the palette used to go to the end of the
// flow even with another step selected; it goes after the selected one.
func TestFlowService_AddStep_should_go_after_the_selected_step(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")

	id := flows.AddStep(v.Node, "log", 0, 0, 0, false)
	got := lastView(pub)

	if want := "a," + id + ",b"; order(got) != want {
		t.Fatalf("order %q, want %q", order(got), want)
	}
}

func TestFlowService_AddStepNear_should_add_on_the_side_of_the_step_it_was_asked_for(t *testing.T) {
	tests := []struct {
		name   string
		step   string
		before bool
		want   string // the order of the steps, with %s for the new step
	}{
		{name: "before the first", step: "a", before: true, want: "%s,a,b"},
		{name: "after the first", step: "a", want: "a,%s,b"},
		{name: "before the last", step: "b", before: true, want: "a,%s,b"},
		{name: "after the last", step: "b", want: "a,b,%s"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flows, v, pub := openSignup(t)

			id := flows.AddStepNear(v.Node, "log", tt.step, tt.before)
			got := lastView(pub)

			if want := fmt.Sprintf(tt.want, id); order(got) != want || got.Selected != id {
				t.Fatalf("order %q selected %q, want %q selected %q", order(got), got.Selected, want, id)
			}
		})
	}
}

func TestFlowService_Drop_should_move_a_lifted_card_to_the_slot_under_the_pointer(t *testing.T) {
	flows, v, pub := openSignup(t)
	a := v.Diagram.Units[0]

	// Lift "b" and drop it on the first half of the first card: before it.
	flows.Drop(v.Node, "b", "b", true, a.X+5, a.Y+a.H/2, 24, 0, 0)
	got := lastView(pub)

	if order(got) != "b,a" {
		t.Fatalf("order %q", order(got))
	}
}

func TestFlowService_Run_should_publish_statuses_and_summary(t *testing.T) {
	flows, v, pub := openRunnable(t, []engine.Event{
		engine.NodeStarted{Path: "a", Node: "a"},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Duration: 5 * time.Millisecond, Outputs: map[string]any{"x": "1"}},
	})

	flows.Run(v.Node, nil)
	ev := pub.last["flowrun"].(bridge.FlowRunEvent)

	if ev.Run.Running || ev.Run.Statuses["a"] != "passed" || ev.Run.Results["a"] != "passed · 5ms" || ev.Run.Summary != "passed · 1 passed · seed 7" {
		t.Fatalf("run %+v", ev.Run)
	}
}

// Before: a step skipped by its when was reported like one that never started because something failed before it, so the
// canvas could not light the arrow into it. The run view now lists the steps it skipped on purpose.
func TestFlowService_Run_should_list_the_steps_skipped_on_purpose_as_the_run_going_through_them(t *testing.T) {
	flows, v, pub := openRunnable(t, []engine.Event{
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusSkipped}, // never started: not through
		engine.NodeFinished{Path: "b", Node: "b", Status: engine.StatusSkipped, Reason: "its when was false"},
	})

	flows.Run(v.Node, nil)
	got := pub.last["flowrun"].(bridge.FlowRunEvent).Run.Through

	if len(got) != 1 || got[0] != "b" {
		t.Fatalf("through %v", got)
	}
}

func TestFlowService_NodeData_should_show_the_outputs_of_a_step_that_ran(t *testing.T) {
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed, Outputs: map[string]any{"x": "1"}},
	})
	flows.Run(v.Node, nil)

	got, err := flows.NodeData(v.Node, "a", "json")
	before, _ := flows.NodeData(v.Node, "b", "json")

	if err != nil || got.Status != "passed" || len(got.Output) != 1 || !strings.Contains(got.Output[0].Code, `"x"`) {
		t.Fatalf("data %+v, err %v", got, err)
	}
	if before.Status != "" || len(before.Output) != 0 {
		t.Fatalf("a step that did not run has data: %+v", before)
	}
}

// Before: unsaved edits refused the run with "save the flow first".
func TestFlowService_Run_should_try_unsaved_edits_without_saving_them(t *testing.T) {
	flows, v, pub := openRunnable(t, nil)
	flows.Insert(v.Node, "log", "$.nodes", 0)

	flows.Run(v.Node, nil)

	if got := pub.last["flowrun"].(bridge.FlowRunEvent).Run.Error; strings.Contains(got, "save the flow first") {
		t.Fatalf("error %q", got)
	}
}

func TestFlowService_Source_should_show_the_flow_and_ApplySource_should_replace_it(t *testing.T) {
	flows, v, _ := openSignup(t)

	src, err := flows.Source(v.Node)
	applied, applyErr := flows.ApplySource(v.Node, src.Flow)
	problems := applied.Problems

	if err != nil || src.Flow == "" || src.File == "" {
		t.Fatalf("source %+v, err %v", src, err)
	}
	if applyErr != nil || len(problems) != 0 {
		t.Fatalf("applying the shown text: problems %v, err %v", problems, applyErr)
	}
}

func TestFlowService_Connect_should_make_a_step_wait_for_another(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	if err := flows.Connect(v.Node, "login", "verify"); err != nil { // verify waits for login as well as for wait
		t.Fatal(err)
	}
	flows.Select(v.Node, "verify")
	got := pub.last["flow"].(bridge.FlowView)

	if got.Form.Step == nil || len(got.Form.Step.Needs) != 2 || got.Form.Step.Needs[1] != "login" {
		t.Fatalf("needs %+v", got.Form.Step)
	}
}

// Before: dragging a link from a later step to an earlier one was saved, and the layout could not draw it.
func TestFlowService_Connect_Given_a_step_after_the_target_Then_refuses_with_the_reason_and_changes_nothing(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	err := flows.Connect(v.Node, "verify", "login")
	flows.Select(v.Node, "login")
	got := pub.last["flow"].(bridge.FlowView)

	if err == nil || !strings.Contains(err.Error(), "verify comes after login") || len(got.Form.Step.Needs) != 0 {
		t.Fatalf("err %v needs %v", err, got.Form.Step.Needs)
	}
}

// A file written by hand may make a step wait for a later one: it is flagged, and Repair takes the need away.
func TestFlowService_RepairNeeds_Given_a_need_on_a_later_step_Then_the_chip_goes(t *testing.T) {
	flows, v, pub := openPair(t, []string{"verify"})

	flows.Select(v.Node, "login")
	got := pub.last["flow"].(bridge.FlowView)
	var kinds []string
	for _, c := range got.Chips {
		kinds = append(kinds, c.Kind)
	}
	if strings.Join(kinds, ",") != "needs" {
		t.Fatalf("chips %v", kinds)
	}

	flows.RepairNeeds(v.Node)
	if after := pub.last["flow"].(bridge.FlowView); len(after.Chips) != 1 || after.Chips[0].Kind != "unsaved" {
		t.Fatalf("after repair %+v", after.Chips)
	}
}

func TestFlowService_WireTargets_Should_say_which_steps_a_wire_may_end_on(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	targets := map[string]bridge.WireTargetView{}
	for _, tg := range flows.WireTargets(v.Node, "wait", "wait") {
		targets[tg.ID] = tg
	}

	if !targets["verify"].OK || targets["login"].OK || !strings.Contains(targets["login"].Reason, "wait comes after login") || targets["wait"].OK {
		t.Fatalf("targets %+v", targets)
	}
}

func TestFlowService_ToggleSelect_and_DeleteSelected_should_work_on_several_steps(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	flows.Select(v.Node, "login")
	flows.ToggleSelect(v.Node, "verify")
	both := pub.last["flow"].(bridge.FlowView)
	flows.DeleteSelected(v.Node)
	after := pub.last["flow"].(bridge.FlowView)

	if strings.Join(both.Selection, ",") != "login,verify" || both.Selected != "verify" {
		t.Fatalf("selection %v, primary %q", both.Selection, both.Selected)
	}
	if len(after.Diagram.Units) != 1 || len(after.Selection) != 0 {
		t.Fatalf("after delete: units %d, selection %v", len(after.Diagram.Units), after.Selection)
	}
}

func TestFlowService_Mermaid_and_Relayout_should_work_on_an_open_flow(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.SetPosition(v.Node, "login", 500, 500)

	flows.Relayout(v.Node)
	chart := flows.Mermaid(v.Node)
	got := pub.last["flow"].(bridge.FlowView)

	if !strings.Contains(chart, "flowchart") {
		t.Fatalf("mermaid %q", chart)
	}
	for _, u := range got.Diagram.Units {
		if u.ID == "login" && (u.X != 0 || u.Y > 100) {
			t.Fatalf("login stayed at %d,%d", u.X, u.Y)
		}
	}
}

// Behaviour change: an empty lane of a condition was 16 units wide, so a step
// dropped "into" it missed and landed after the container; and a lane grew
// from a sliver to a box when it got its first step. An empty lane is now a
// target as wide as a step needs.
func TestFlowService_Drop_should_put_a_lifted_card_into_an_empty_lane_and_back_out(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	g := lastView(pub)
	first, lane := g.Diagram.Units[0], g.Diagram.Lanes[0]

	flows.Drop(v.Node, "b", "b", true, lane.X+20, lane.Y+20, 24, 0, 0)
	in := lastView(pub)
	var b canvas.Unit
	for _, u := range in.Diagram.Units {
		if u.ID == "b" {
			b = u
		}
	}
	flows.Drop(v.Node, "b", "b", true, 5, 30, 24, 0, 0)
	out := lastView(pub)

	if lane.W < canvas.CardW {
		t.Fatalf("an empty lane is %d wide", lane.W)
	}
	if b.Parent != "condition" || in.Diagram.Lanes[0].W != lane.W || in.Diagram.Lanes[0].H < lane.H {
		t.Fatalf("b %+v, lane before %+v, lane with the step %+v", b, lane, in.Diagram.Lanes[0])
	}
	if order(out) != "b,a,condition" && order(out) != "b,a,"+first.ID || out.Diagram.Lanes[0].W != lane.W || out.Diagram.Lanes[0].H != lane.H {
		t.Fatalf("after moving out: units %+v, lane %+v (was %+v)", out.Diagram.Units, out.Diagram.Lanes[0], lane)
	}
}

// Dragging a link from the step right before one used to store a needs that
// said nothing and made the step a card of its own with a dashed arrow.
func TestFlowService_Connect_Given_the_step_before_Then_says_so_and_stores_no_needs(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	if err := flows.Connect(v.Node, "wait", "verify"); err != nil { // verify follows wait in the list
		t.Fatal(err)
	}
	flows.Select(v.Node, "verify")
	got := lastView(pub)

	if len(got.Form.Step.Needs) != 0 || got.Form.Step.Previous != "wait" {
		t.Fatalf("needs %v, previous %q", got.Form.Step.Needs, got.Form.Step.Previous)
	}
	n, ok := pub.last["notice"].(bridge.Notice)
	if !ok || !strings.Contains(n.Text, "follows wait") {
		t.Fatalf("notice %+v", pub.last["notice"])
	}
}

func TestFlowService_AddNeed_and_RemoveNeed_should_edit_what_the_selected_step_waits_for(t *testing.T) {
	flows, v, pub := openSignup(t) // a, b
	c := flows.AddStep(v.Node, "log", 0, 0, 0, false)
	flows.Select(v.Node, c)

	flows.AddNeed(v.Node, "a")
	with := lastView(pub).Form.Step
	flows.RemoveNeed(v.Node, "a")
	without := lastView(pub).Form.Step

	// c follows b by default: adding a wait for a keeps that (it used to replace it, and the arrow from b vanished).
	if len(with.Needs) != 2 || with.Needs[0] != "b" || with.Needs[1] != "a" || len(without.Needs) != 0 {
		t.Fatalf("needs with %v, without %v", with.Needs, without.Needs)
	}
	if len(with.NeedChoices) < 2 {
		t.Fatalf("choices %v", with.NeedChoices)
	}
}

// Dragging from a step's Fail port to another step, and deleting that arrow, change the step they leave
// from, whichever step is selected: the arrow is picked by its ends, not by the selection.
func TestFlowService_RouteFailure_Given_a_target_When_set_and_cleared_Then_the_named_step_changes(t *testing.T) {
	flows, v, pub := openSignup(t) // a, b
	flows.Select(v.Node, "b")      // not the step the route leaves from

	flows.RouteFailure(v.Node, "a", "b")
	flows.Select(v.Node, "a")
	routed := lastView(pub).Form.Step
	flows.RouteFailure(v.Node, "a", "")
	cleared := lastView(pub).Form.Step

	if routed.FailMode != "goto" || routed.FailTarget != "b" {
		t.Fatalf("routed: mode %q target %q", routed.FailMode, routed.FailTarget)
	}
	if cleared.FailMode != "fail" || cleared.FailTarget != "" {
		t.Fatalf("cleared: mode %q target %q", cleared.FailMode, cleared.FailTarget)
	}
}

func TestFlowService_SetArrow_and_ConnectOutcome_should_change_when_a_step_runs(t *testing.T) {
	flows, v, pub := openSignup(t) // a, b: b follows a
	flows.Select(v.Node, "a")      // not the step the arrow goes into

	failureOnly := flows.SetArrow(v.Node, "a", "b", []string{"failure"})
	edges := lastView(pub).Diagram.Edges
	refused := flows.SetArrow(v.Node, "a", "b", []string{})
	both := flows.SetArrow(v.Node, "a", "b", []string{"success", "failure"})
	bothEdges := lastView(pub).Diagram.Edges
	_ = flows.SetArrow(v.Node, "a", "b", []string{"success"})
	reconnected := flows.ConnectOutcome(v.Node, "a", "failure", "b")
	flows.Select(v.Node, "b")
	got := lastView(pub).Form.Step

	if failureOnly != nil || both != nil || reconnected != nil {
		t.Fatalf("errors %v %v %v", failureOnly, both, reconnected)
	}
	if refused != nil {
		t.Errorf("taking the arrow away is allowed now: the step is unlinked, got %v", refused)
	}
	if len(edges) != 1 || !edges[0].Fail || edges[0].Goto {
		t.Errorf("failure only: edges %+v", edges)
	}
	if len(bothEdges) != 2 {
		t.Errorf("both: edges %+v", bothEdges)
	}
	if len(got.Needs) != 0 { // ConnectFailure replaced the implied arrow
		t.Errorf("needs %v", got.Needs)
	}
}

func TestFlowService_view_should_list_the_values_that_pass_between_steps(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")
	flows.SetParam(v.Node, "value", "{{nodes.b.value}}")
	flows.Select(v.Node, "b")
	got := lastView(pub)

	if len(got.Data) == 0 && len(got.Form.Step.UsedBy) == 0 {
		t.Fatalf("no data links: %+v", got.Form.Step)
	}
}

func TestFlowService_view_should_label_a_data_arc_with_the_whole_path_of_the_value(t *testing.T) {
	// Before: the arc said "b.body" for {{nodes.b.body.id}}, so it did not say which value moved.
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")
	flows.SetParam(v.Node, "value", "{{nodes.b.body.id}}")
	got := lastView(pub)

	var labels []string
	for _, e := range got.Data {
		labels = append(labels, e.Label)
	}
	if len(labels) != 1 || labels[0] != "b.body.id" {
		t.Fatalf("data labels %v, want [b.body.id]", labels)
	}
}

func TestFlowService_view_should_join_the_values_of_one_arc_and_count_the_rest(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")
	flows.SetParam(v.Node, "value", "{{nodes.b.body.id}} {{nodes.b.body.name}} {{nodes.b.headers.etag}}")
	got := lastView(pub)

	if len(got.Data) != 1 || got.Data[0].Label != "b.body.id, b.body.name +1 more" {
		t.Fatalf("data %+v, want one arc named by two paths and a count", got.Data)
	}
}

func TestFlowService_AddStep_should_start_a_condition_with_a_test_about_the_request_before_it(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login") // a request

	id := flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	got := lastView(pub).Form.Step

	if got == nil || got.ID != id || len(got.Params) == 0 || got.Params[0].Name != "check" || got.Params[0].Value != "nodes.login.status == 200" {
		t.Fatalf("the new condition %+v", got)
	}
	flows.Select(v.Node, "wait") // not a request
	flows.AddStep(v.Node, "condition", 0, 0, 0, false)
	if second := lastView(pub).Form.Step; second.Params[0].Value != "" {
		t.Fatalf("a condition after a delay started with %q", second.Params[0].Value)
	}
}

func TestFlowService_cards_should_show_the_hooks_that_run_around_a_request_step(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Manifest.Hooks = model.Hooks{
		Pre:  []model.HookStep{{Inline: []model.Node{{ID: "sign", Type: "log"}}}},
		Post: []model.HookStep{{Inline: []model.Node{{ID: "audit", Type: "log"}}}},
	}
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "One"}, Path: "one", File: "/c/flows/one.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
		{ID: "pause", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}

	app.Flows().Select(v.Node, "login") // any change publishes the view
	cards := lastView(pub).Cards

	ticks := cards["login"].Hooks
	if len(ticks) != 2 || ticks[0].Phase != "pre" || ticks[0].Label != "inline" || ticks[1].Phase != "post" || ticks[0].Level != "collection" || ticks[0].State != "" {
		t.Fatalf("hooks of the request step %+v", ticks)
	}
	if len(cards["pause"].Hooks) != 0 {
		t.Fatalf("a delay step has hooks: %+v", cards["pause"].Hooks)
	}
}

// Before: the hook ticks on the cards are part of the flow view, but a run only published the
// run view, so a tick kept its colour from the run before until something else changed the view.
func TestFlowService_Run_should_publish_the_flow_view_again_when_the_run_changes(t *testing.T) {
	flows, v, pub := openSignup(t)

	flows.Run(v.Node, nil)

	if n := len(pub.names); n == 0 || pub.names[n-1] != "flow" {
		t.Fatalf("the run's last change did not publish the flow view: %v", pub.names)
	}
}

func TestFlowService_StandaloneArazzo_should_give_the_document_with_its_notes(t *testing.T) {
	flows, v, _ := openSignup(t)

	got, err := flows.StandaloneArazzo(v.Node)

	if err != nil || got.Text == "" || got.Notes == nil {
		t.Fatalf("view %+v err %v", got, err)
	}
}

func TestFlowView_Given_a_request_step_Then_the_unit_carries_its_card(t *testing.T) {
	_, v, _ := openTwoUnits(t)

	login := v.Cards["login"].Face
	wait := v.Cards["wait"].Face

	if login.Badge != "POST" || login.Subline != "/login" || len(login.Ports) != 2 {
		t.Fatalf("login card %+v", login)
	}
	if wait.Subline != "1s" || len(wait.Rows) != 0 {
		t.Fatalf("wait card %+v", wait)
	}
}

func TestFlowService_SetValues_Given_rows_Then_the_card_lists_the_names_and_undo_brings_back_the_old_ones(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "a")

	err := flows.SetValues(v.Node, []bridge.ValueRow{
		{Name: "x", Value: "{{1}}"},
		{Name: "id", From: "generate", Value: "{{$uuid-v4}}", Seed: "7"},
		{Name: "token", From: "response", In: "body", Path: "$.token"},
	})
	set := lastView(pub)
	flows.Undo(v.Node)
	undone := lastView(pub)

	if err != nil {
		t.Fatal(err)
	}
	face := set.Cards["a"].Face
	if face.Subline != "3 values" || len(face.Rows) != 1 || face.Rows[0].Summary != "x, id, token" {
		t.Fatalf("card after SetValues %+v", face)
	}
	if got := set.Form.Step.Values; len(got) != 3 || got[1].From != "generate" || got[1].Seed != "7" || got[2].Path != "$.token" {
		t.Fatalf("form rows %+v", got)
	}
	if face := undone.Cards["a"].Face; face.Subline != "1 value" || face.Rows[0].Summary != "x" {
		t.Fatalf("card after undo %+v", face)
	}
}

func TestFlowService_SetValues_Given_a_step_that_is_not_a_set_Then_it_is_refused(t *testing.T) {
	flows, v, _ := openSignup(t)
	flows.Select(v.Node, "b")

	err := flows.SetValues(v.Node, []bridge.ValueRow{{Name: "x"}})

	if err == nil {
		t.Fatal("wrote values into a log step")
	}
}

func TestConnectData_Given_an_earlier_step_Then_the_template_is_written_into_the_field(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	err := flows.ConnectData(v.Node, "login", "body.token", "verify", "with.token")
	flows.Select(v.Node, "verify")
	got := lastView(pub).Form.Step.Call.With

	if err != nil || len(got) != 1 || got[0].Key != "token" || got[0].Value != "{{nodes.login.body.token}}" {
		t.Fatalf("err %v, with %+v", err, got)
	}
}

func TestConnectData_Given_a_text_field_with_text_Then_the_template_is_added_after_it(t *testing.T) {
	flows, v, pub := openSignup(t)
	flows.Select(v.Node, "b")
	flows.SetParam(v.Node, "value", "hi")

	first := flows.ConnectData(v.Node, "a", "x", "b", "param.value")
	flows.Select(v.Node, "b")

	if first != nil || paramOf(lastView(pub), "value") != "hi {{nodes.a.x}}" {
		t.Fatalf("err %v, value %q", first, paramOf(lastView(pub), "value"))
	}
}

func TestConnectData_Given_the_start_Then_the_value_is_an_input(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	err := flows.ConnectData(v.Node, "", "email", "verify", "with.email")
	flows.Select(v.Node, "verify")

	if got := lastView(pub).Form.Step.Call.With; err != nil || len(got) != 1 || got[0].Value != "{{inputs.email}}" {
		t.Fatalf("err %v, with %+v", err, got)
	}
}

func TestConnectData_Given_a_later_step_Then_it_is_refused_with_a_reason_and_nothing_changes(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	before := lastViewOr(pub, v)

	err := flows.ConnectData(v.Node, "verify", "status", "login", "with.code")
	after := lastViewOr(pub, v)

	if err == nil || !strings.Contains(err.Error(), "after") {
		t.Fatalf("err %v, want a reason that says it runs after", err)
	}
	if after.Rev != before.Rev || after.Dirty {
		t.Fatalf("the flow changed: rev %d → %d, dirty %v", before.Rev, after.Rev, after.Dirty)
	}
}

func TestConnectData_Given_an_undo_Then_the_field_returns_to_its_old_value(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	_ = flows.ConnectData(v.Node, "login", "status", "verify", "with.code")

	flows.Undo(v.Node)
	flows.Select(v.Node, "verify")

	if got := lastView(pub).Form.Step.Call.With; len(got) != 0 {
		t.Fatalf("with after undo %+v", got)
	}
}

func TestConnectData_Given_a_field_the_step_does_not_have_Then_it_is_refused(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	tests := []struct{ to, field string }{
		{"wait", "with.x"},         // a delay passes nothing to a request
		{"verify", "nonsense"},     // no kind of field
		{"verify", "param.nobody"}, // not a parameter of a request step
	}
	for _, tt := range tests {
		if err := flows.ConnectData(v.Node, "login", "status", tt.to, tt.field); err == nil {
			t.Fatalf("%s %s was accepted", tt.to, tt.field)
		}
	}
}

func TestWireChoices_Given_a_request_that_may_feed_another_Then_it_offers_what_to_take_and_where_to_put_it(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	got := flows.WireChoices(v.Node, "login", "verify")

	if got.Reason != "" || !slices.Contains(got.Outputs, "status") || !slices.Contains(got.Outputs, "body") {
		t.Fatalf("choices %+v", got)
	}
	var ids []string
	for _, f := range got.Fields {
		ids = append(ids, f.ID)
	}
	if !slices.Contains(ids, "with.") || !slices.Contains(ids, "headers.") {
		t.Fatalf("fields %v", ids)
	}
}

func TestWireChoices_Given_a_step_that_runs_after_Then_the_reason_is_given_and_nothing_is_offered(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	got := flows.WireChoices(v.Node, "verify", "login")

	if got.Reason == "" || len(got.Fields) != 0 {
		t.Fatalf("choices %+v", got)
	}
}

func TestWireChoices_Given_a_set_target_Then_each_of_its_values_is_a_place_to_put_it(t *testing.T) {
	flows, v, _ := openSignup(t)
	flows.Select(v.Node, "a")
	_ = flows.SetValues(v.Node, []bridge.ValueRow{{Name: "one"}, {Name: "two"}})
	id := flows.AddStep(v.Node, "set", 0, 0, 0, false) // a set after a and b
	flows.Select(v.Node, id)
	_ = flows.SetValues(v.Node, []bridge.ValueRow{{Name: "copy"}})

	got := flows.WireChoices(v.Node, "a", id)

	if len(got.Fields) == 0 || got.Fields[0].ID != "values.0" || !strings.Contains(got.Fields[0].Label, "copy") {
		t.Fatalf("fields %+v", got.Fields)
	}
	if !slices.Contains(got.Outputs, "one") || !slices.Contains(got.Outputs, "two") {
		t.Fatalf("outputs %v, want the names a set writes", got.Outputs)
	}
}

// A set step with no value rows offered its `target` (a variable name) as a place to put a value. The
// template went there, made no link, and the canvas drew no arrow, with nothing said.
func TestWireChoices_Given_a_set_without_values_Then_its_variable_name_is_not_offered_as_a_place(t *testing.T) {
	flows, v, _ := openSignup(t)
	id := flows.AddStep(v.Node, "set", 0, 0, 0, false)

	got := flows.WireChoices(v.Node, "a", id)

	for _, f := range got.Fields {
		if f.ID == "param.target" {
			t.Fatalf("offered %+v", f)
		}
	}
}

func TestFlowService_NodeData_Given_a_message_request_Then_messages_are_listed_with_direction_and_the_size_is_known(t *testing.T) {
	rec := engine.Record{Kind: engine.KindAsync, Outcome: "received", Messages: []engine.RecordMessage{
		{Direction: "sent", Body: engine.Body{Text: "ping", ContentType: "text/plain", Size: 4}},
		{Direction: "received", Body: engine.Body{Text: "pong", ContentType: "text/plain", Size: 4}},
	}}
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.RecordCaptured{Path: "a", Node: "a", Record: rec},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	flows.Run(v.Node, nil)

	got, err := flows.NodeData(v.Node, "a", "json")

	if err != nil || len(got.Messages) != 2 || got.Messages[0].Direction != "sent" || got.Messages[1].Text != "pong" {
		t.Fatalf("data %+v, err %v", got, err)
	}
	if got.Size != "8 B" || got.Kind != "messages" {
		t.Fatalf("size %q kind %q", got.Size, got.Kind)
	}
}

func TestFlowService_NodeData_Given_messages_Then_each_has_the_feed_fields_of_the_response_pane(t *testing.T) {
	// Before: the output dock listed bare text with a direction, so a step's messages had no time, type or key and
	// no search, while the same messages in the request's response pane did.
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.Local)
	rec := engine.Record{Kind: engine.KindAsync, Outcome: "received", Messages: []engine.RecordMessage{
		{Direction: "received", At: at, Key: "k1", Type: "update", Body: engine.Body{Text: `{"a":1}`, JSON: map[string]any{"a": float64(1)}, ContentType: "application/json"}},
		{Direction: "received", At: at, Body: engine.Body{Base64: "AAEC", Size: 3, ContentType: "application/octet-stream"}},
	}}
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.RecordCaptured{Path: "a", Node: "a", Record: rec},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	flows.Run(v.Node, nil)

	got, err := flows.NodeData(v.Node, "a", "json")

	if err != nil || len(got.Messages) != 2 {
		t.Fatalf("data %+v, err %v", got, err)
	}
	m := got.Messages[0]
	if m.At != "03:04:05" || m.Key != "k1" || m.Type != "update" || m.Kind != "json" || !strings.Contains(m.Body, `"a"`) {
		t.Fatalf("first %+v", m)
	}
	if b := got.Messages[1]; b.Kind != "binary" || !strings.Contains(b.Body, "3 bytes") {
		t.Fatalf("second %+v", b)
	}
}

func TestFlowService_NodeData_Given_a_dataset_step_Then_the_rows_come_as_a_table(t *testing.T) {
	// Before: a dataset step's rows showed in the output dock as a block of JSON, with no table.
	rec := engine.Record{Kind: engine.KindDataset, Outcome: engine.OutcomeOK, Body: engine.Body{JSON: map[string]any{
		"columns": []any{"id", "name"}, "rows": []any{map[string]any{"id": 1, "name": "Ada"}}, "row_count": 1,
	}}}
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.RecordCaptured{Path: "a", Node: "a", Record: rec},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	flows.Run(v.Node, nil)

	got, err := flows.NodeData(v.Node, "a", "json")

	if err != nil || got.Table == nil || len(got.Table.Columns) != 2 || got.Table.Rows[0][1] != "Ada" || got.Table.RowCount != 1 {
		t.Fatalf("table %+v, err %v", got.Table, err)
	}
}

func TestFlowService_NodeData_Given_an_http_request_Then_the_kind_is_request_and_the_size_is_the_response_body(t *testing.T) {
	rec := engine.Record{Status: 200, Body: engine.Body{Text: "{}", Size: 2048}}
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.RecordCaptured{Path: "a", Node: "a", Record: rec},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	flows.Run(v.Node, nil)

	got, _ := flows.NodeData(v.Node, "a", "json")

	if got.Kind != "request" || got.Size != "2.0 KB" || len(got.Messages) != 0 {
		t.Fatalf("data %+v", got)
	}
}

func TestFlowService_AddStepOnOutcome_should_add_a_step_that_runs_on_that_outcome_and_leave_the_main_line_alone(t *testing.T) {
	flows, v, pub := openSignup(t) // a, b: b follows a

	id, err := flows.AddStepOnOutcome(v.Node, "log", "a", "failure")
	flows.Select(v.Node, id)
	added := lastView(pub).Form.Step
	flows.Select(v.Node, "b")
	next := lastView(pub).Form.Step

	if err != nil || id == "" {
		t.Fatalf("id %q err %v", id, err)
	}
	if len(added.Needs) != 0 || added.Previous != "a" {
		t.Errorf("the new step: needs %v, previous %q", added.Needs, added.Previous)
	}
	var failing bool
	for _, e := range lastView(pub).Diagram.Edges {
		failing = failing || (e.Fail && e.To == id && e.FromStep == "a")
	}
	if !failing {
		t.Errorf("no failure edge a → %s in %+v", id, lastView(pub).Diagram.Edges)
	}
	if len(next.Needs) != 1 || next.Needs[0] != "a" { // b still waits for a, not for the new step
		t.Errorf("b needs %v, want [a]", next.Needs)
	}
}

func TestFlowService_AddStepOnOutcome_Given_success_Then_it_is_a_step_after_this_one(t *testing.T) {
	flows, v, pub := openSignup(t)

	id, err := flows.AddStepOnOutcome(v.Node, "log", "a", "success")
	flows.Select(v.Node, id)
	got := lastView(pub).Form.Step

	if err != nil || got.Previous != "a" || len(got.Needs) != 0 {
		t.Fatalf("id %q err %v step %+v", id, err, got)
	}
}

func TestFlowService_Call_Given_a_request_step_Then_it_shows_the_outcomes_it_would_have_and_whether_they_are_its_own(t *testing.T) {
	flows, v, pub := openTwoUnits(t)

	flows.Select(v.Node, "login")
	call := lastView(pub).Form.Step.Call

	if call.OutcomesOwn || call.RuleKind != "http" || len(call.Outcomes) != 2 || call.Outcomes[0].Name != "success" || call.Outcomes[1].Name != "failure" {
		t.Fatalf("call %+v", call)
	}
}

func TestFlowService_SetStepOutcomes_should_give_one_step_its_own_list_and_an_empty_one_goes_back_to_the_requests(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	rows := []model.Outcome{{Name: "success"}, {Name: "gone", When: "response.status == 410", Color: "amber"}, {Name: "failure"}}

	if err := flows.SetStepOutcomes(v.Node, "login", rows); err != nil {
		t.Fatal(err)
	}
	flows.Select(v.Node, "login")
	own := lastView(pub).Form.Step.Call
	card := lastView(pub).Cards["login"].Face.Ports
	if err := flows.SetStepOutcomes(v.Node, "login", []model.Outcome{}); err != nil {
		t.Fatal(err)
	}
	back := lastView(pub).Form.Step.Call

	if !own.OutcomesOwn || len(own.Outcomes) != 3 || own.Outcomes[1].Color != "amber" {
		t.Errorf("own %+v", own)
	}
	var ports []string
	for _, p := range card {
		ports = append(ports, p.ID)
	}
	if strings.Join(ports, ",") != "done,outcome-gone,fail" {
		t.Errorf("the card has ports %v", ports)
	}
	if back.OutcomesOwn || len(back.Outcomes) != 2 {
		t.Errorf("back %+v", back)
	}
}

func TestFlowService_SaveStepOutcomesToRequest_should_write_the_steps_list_into_the_request_and_drop_the_steps_own(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Pair"}, Path: "pair", File: "/c/flows/pair.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	flows := app.Flows()
	_ = flows.SetStepOutcomes(v.Node, "login", []model.Outcome{{Name: "success"}, {Name: "gone", When: "response.status == 410"}})

	err = flows.SaveStepOutcomesToRequest(v.Node, "login")

	flows.Select(v.Node, "login")
	call := lastView(pub).Form.Step.Call
	var saved []model.Outcome
	for _, r := range b.Cols[0].Requests {
		if r.ID == "R1" {
			saved = r.Versions[0].Outcomes
		}
	}
	if err != nil || len(saved) != 2 || saved[1].Name != "gone" {
		t.Fatalf("err %v, request outcomes %+v", err, saved)
	}
	if call.OutcomesOwn || len(call.Outcomes) != 2 || call.Outcomes[1].Name != "gone" {
		t.Errorf("the step now uses the request's: %+v", call)
	}
}

func TestFlowService_AddStepOnOutcome_Given_a_second_one_for_the_same_step_Then_it_goes_after_the_first_and_hangs_under_it(t *testing.T) {
	flows, v, pub := openSignup(t) // a, b

	first, err1 := flows.AddStepOnOutcome(v.Node, "log", "a", "failure")
	second, err2 := flows.AddStepOnOutcome(v.Node, "log", "a", "failure")
	g := lastView(pub).Diagram
	order := []string{}
	for _, u := range g.Units {
		order = append(order, u.ID)
	}
	uf, _ := g.Unit(first)
	us, _ := g.Unit(second)

	if err1 != nil || err2 != nil {
		t.Fatalf("errors %v %v", err1, err2)
	}
	if strings.Index(strings.Join(order, ","), first) > strings.Index(strings.Join(order, ","), second) && len(order) > 3 {
		t.Errorf("the first is before the second in the list: %v", order)
	}
	if us.X != uf.X || us.Y < uf.Y+uf.H {
		t.Errorf("the second hangs under the first: first %+v, second %+v", uf, us)
	}
}

func TestFlowService_AddStepOnOutcome_should_make_room_by_moving_the_steps_placed_by_hand_to_its_right(t *testing.T) {
	flows, v, pub := openTwoUnits(t) // login, wait, verify
	verify, _ := v.Diagram.Unit("verify")
	flows.Drop(v.Node, "verify", "verify", false, 0, 0, 0, verify.X+100, verify.Y) // verify placed by hand, 100 to the right
	placed, _ := lastView(pub).Diagram.Unit("verify")

	id, err := flows.AddStepOnOutcome(v.Node, "log", "login", "failure")
	after := lastView(pub).Diagram
	added, _ := after.Unit(id)
	moved, _ := after.Unit("verify")

	if err != nil {
		t.Fatal(err)
	}
	if moved.X <= placed.X || moved.X < added.X+added.W {
		t.Errorf("verify was at %d and is at %d; the new step is at %d..%d", placed.X, moved.X, added.X, added.X+added.W)
	}
}

func TestFlowService_Connect_Given_a_step_whose_arrow_was_removed_Then_the_arrow_is_back_and_nothing_is_refused(t *testing.T) {
	flows, v, pub := openTwoUnits(t) // login, wait, verify
	_ = flows.SetArrow(v.Node, "wait", "verify", []string{})

	if err := flows.Connect(v.Node, "wait", "verify"); err != nil {
		t.Fatal(err)
	}

	var edge bool
	for _, e := range lastView(pub).Diagram.Edges {
		edge = edge || (e.To == "verify" && !e.Fail && e.Outcome == "")
	}
	if n, refused := pub.last["notice"].(bridge.Notice); refused && strings.Contains(n.Text, "needs no link") {
		t.Errorf("refused: %q", n.Text)
	}
	if !edge {
		t.Errorf("no arrow into verify in %+v", lastView(pub).Diagram.Edges)
	}
}

// A step that only runs on an outcome sits where the layout puts it, below its source, not where its place in the
// list would put it. Dropping one far to the right counted as "move to the end of the list", and the layout then put
// it back under its source: the card jumped into the gap between two arrows instead of staying where it was dropped.
func TestFlowService_Drop_Given_a_step_that_only_runs_on_an_outcome_Then_it_stays_where_it_is_dropped_and_the_order_is_kept(t *testing.T) {
	flows, v, pub := openTwoUnits(t) // login, wait, verify
	if err := flows.ConnectOutcome(v.Node, "login", "failure", "wait"); err != nil {
		t.Fatal(err)
	}
	before, _ := lastView(pub).Diagram.Unit("verify")

	flows.Drop(v.Node, "wait", "wait", false, before.X+before.W+400, before.Y+20, 24, before.X+before.W+300, before.Y+10)

	g := lastView(pub).Diagram
	var order []string
	for _, u := range g.Units {
		order = append(order, u.ID)
	}
	wait, _ := g.Unit("wait")
	if strings.Join(order, ",") != "login,wait,verify" {
		t.Errorf("the list order changed: %v", order)
	}
	if wait.X != before.X+before.W+300 || wait.Y != before.Y+10 {
		t.Errorf("wait is at (%d, %d), dropped at (%d, %d)", wait.X, wait.Y, before.X+before.W+300, before.Y+10)
	}
}

func TestFlowService_Drop_Given_a_step_that_only_runs_on_an_outcome_dropped_over_a_gap_Then_it_is_not_inserted_there(t *testing.T) {
	flows, v, pub := openTwoUnits(t) // login, wait, verify
	if err := flows.ConnectOutcome(v.Node, "login", "failure", "verify"); err != nil {
		t.Fatal(err)
	}
	g := lastView(pub).Diagram
	login, _ := g.Unit("login")
	wait, _ := g.Unit("wait")
	gapX := (login.X + login.W + wait.X) / 2

	flows.Drop(v.Node, "verify", "verify", false, gapX, login.Y+20, 24, gapX-100, login.Y-60)

	after := lastView(pub).Diagram
	var order []string
	for _, u := range after.Units {
		order = append(order, u.ID)
	}
	moved, _ := after.Unit("verify")
	if strings.Join(order, ",") != "login,wait,verify" {
		t.Errorf("a step that hangs from an outcome was put into the list at the gap: %v", order)
	}
	if moved.X != gapX-100 || moved.Y != login.Y-60 {
		t.Errorf("verify is at (%d, %d), dropped at (%d, %d)", moved.X, moved.Y, gapX-100, login.Y-60)
	}
}

func TestFlowService_Connect_should_add_an_arrow_and_keep_the_one_the_step_already_had(t *testing.T) {
	flows, v, pub := openTwoUnits(t) // login, wait, verify: verify follows wait

	if err := flows.Connect(v.Node, "login", "verify"); err != nil {
		t.Fatal(err)
	}

	var from []string
	for _, e := range lastView(pub).Diagram.Edges {
		if e.To == "verify" && !e.Fail && e.Outcome == "" {
			from = append(from, e.From)
		}
	}
	slices.Sort(from)
	if !slices.Equal(from, []string{"login", "wait"}) {
		t.Fatalf("arrows into verify come from %v, want login and wait", from)
	}
}

func TestFlowService_Wrap_Given_two_selected_steps_Then_they_go_in_a_container_that_becomes_the_selection(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	flows.ToggleSelect(v.Node, "wait")

	// Act
	id, err := flows.Wrap(v.Node, "loop")

	// Assert
	after := pub.last["flow"].(bridge.FlowView)
	if err != nil || id == "" || after.Selected != id || len(after.Selection) != 1 {
		t.Fatalf("id %q err %v selected %q selection %v", id, err, after.Selected, after.Selection)
	}
	if !slices.ContainsFunc(after.Diagram.Units, func(u canvas.Unit) bool { return slices.Contains(u.Nodes, id) }) {
		t.Errorf("units %+v", after.Diagram.Units)
	}
}

func TestFlowService_Wrap_Given_steps_with_another_between_Then_it_is_refused_and_the_selection_stays(t *testing.T) {
	// Arrange
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")
	flows.ToggleSelect(v.Node, "verify")

	// Act
	_, err := flows.Wrap(v.Node, "loop")

	// Assert
	after := pub.last["flow"].(bridge.FlowView)
	if err == nil || len(after.Selection) != 2 {
		t.Fatalf("err %v selection %v", err, after.Selection)
	}
}

func TestFlowService_Wrap_Given_nothing_selected_Then_it_says_to_select_steps_first(t *testing.T) {
	flows, v, _ := openTwoUnits(t)
	flows.Select(v.Node, "")

	_, err := flows.Wrap(v.Node, "parallel")

	if err == nil || !strings.Contains(err.Error(), "select") {
		t.Fatalf("err %v", err)
	}
}

func TestFlowService_WirePreview_Given_a_step_that_ran_Then_the_value_at_the_path_and_the_children_come_back(t *testing.T) {
	// Arrange
	rec := engine.Record{Status: 200, Body: engine.Body{JSON: map[string]any{"token": "abc", "id": float64(4)}}}
	flows, v, _ := openRunnable(t, []engine.Event{
		engine.RecordCaptured{Path: "a", Node: "a", Record: rec},
		engine.NodeFinished{Path: "a", Node: "a", Status: engine.StatusPassed},
	})
	flows.Run(v.Node, nil)

	// Act
	token := flows.WirePreview(v.Node, "a", "body.token")
	body := flows.WirePreview(v.Node, "a", "body")

	// Assert
	if !token.Ran || !token.Found || token.Text != "abc" {
		t.Fatalf("token %+v", token)
	}
	if len(body.Children) != 2 || body.Children[0].Path != "body.id" || body.Children[1].Sample != "abc" {
		t.Fatalf("children %+v", body.Children)
	}
}

func TestFlowService_WirePreview_Given_no_run_or_the_flow_input_Then_nothing_shows(t *testing.T) {
	flows, v, _ := openRunnable(t, nil)

	notRun := flows.WirePreview(v.Node, "a", "body")
	input := flows.WirePreview(v.Node, "", "email")

	if notRun.Ran || input.Ran || notRun.Children == nil {
		t.Fatalf("notRun %+v input %+v", notRun, input)
	}
}

// Before: the window did not know a flow's path or the collection it is in, nor the seed of its last run, so it
// could not offer the `flowi run` command that does what the Run button just did.
func TestFlowService_View_should_name_the_flow_and_the_seed_as_flowi_run_takes_them(t *testing.T) {
	flows, v, pub := openRunnable(t, nil)

	before := v
	flows.Run(v.Node, nil)
	ev := pub.last["flowrun"].(bridge.FlowRunEvent)

	if before.Path != "signup" || before.Collection != vmtest.SampleCollection().Manifest.Name {
		t.Fatalf("path %q collection %q", before.Path, before.Collection)
	}
	if before.Run.Seed != "" || ev.Run.Seed != "7" {
		t.Fatalf("seed before the run %q, after %q", before.Run.Seed, ev.Run.Seed)
	}
}
