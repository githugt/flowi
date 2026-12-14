// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type published struct {
	mu    sync.Mutex // the session writer emits notices from its own goroutine
	names []string
	last  map[string]any
}

func (p *published) emit(name string, data any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.names = append(p.names, name)
	if p.last == nil {
		p.last = map[string]any{}
	}
	p.last[name] = data
}

func fixture(t *testing.T) (*bridge.App, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	return app, pub
}

func findNode(nodes []bridge.TreeNode, kind string) (bridge.TreeNode, bool) {
	for _, n := range nodes {
		if n.Kind == kind {
			return n, true
		}
		if c, ok := findNode(n.Children, kind); ok {
			return c, true
		}
	}
	return bridge.TreeNode{}, false
}

func TestWorkspaceService_Tree_should_list_collections_with_their_flows(t *testing.T) {
	app, pub := fixture(t)

	app.Start(t.Context())
	tree := app.Workspace().Tree()

	flow, ok := findNode(tree.Roots, "flow")
	if !ok || flow.Label != "signup" {
		t.Fatalf("no flow node in %+v", tree.Roots)
	}
	if !slices.Contains(pub.names, "workspace") {
		t.Fatalf("no workspace event, got %v", pub.names)
	}
}

func openSignup(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	app, pub := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return flows, v, pub
}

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

func lastView(pub *published) bridge.FlowView { return pub.last["flow"].(bridge.FlowView) }

// order is the step ids of a view, in the order the cards are laid out.
func order(v bridge.FlowView) string {
	var ids []string
	for _, u := range v.Diagram.Units {
		ids = append(ids, u.Nodes...)
	}
	return strings.Join(ids, ",")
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

func openRunnable(t *testing.T, events []engine.Event) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log"},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, NextRun: &vmtest.Running{EventList: events, Result: engine.RunResult{Status: engine.StatusPassed, RunID: "r1", Seed: 7}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return flows, v, pub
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

func openLogin(t *testing.T) (*bridge.RequestService, bridge.RequestView, *published, *vmtest.Backend) {
	t.Helper()
	reqs, v, pub, _, b := openLoginWith(t)
	return reqs, v, pub, b
}

// openLoginWith is openLogin that also returns the app (to pick an environment).
func openLoginWith(t *testing.T) (*bridge.RequestService, bridge.RequestView, *published, *bridge.App, *vmtest.Backend) {
	t.Helper()
	return openLoginOptions(t)
}

// openLoginOptions is openLoginWith for an app built with opts.
func openLoginOptions(t *testing.T, opts ...bridge.Option) (*bridge.RequestService, bridge.RequestView, *published, *bridge.App, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Seed: 7,
		Record: &engine.Record{Status: 200, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": true}}}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit, opts...)
	app.Start(t.Context())
	var node bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children { // requests > auth
		for _, c := range n.Children {
			if c.Label == "Login" {
				node = c
			}
		}
	}
	reqs := app.Requests()
	v, err := reqs.Open(node.ID)
	if err != nil {
		t.Fatalf("%v (node %+v)", err, node)
	}
	return reqs, v, pub, app, b
}

func TestRequestService_Open_should_show_the_selected_version(t *testing.T) {
	_, v, _, _ := openLogin(t)

	if v.Name != "Login" || v.Kind != "http" || v.Current.Method != "POST" || v.Selected != "1" || v.Dirty {
		t.Fatalf("view %+v", v)
	}
}

func TestRequestService_Edit_should_change_the_version_and_mark_it_dirty(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	next := v.Current
	next.URL = "{{env.base_url}}/signin"

	reqs.Edit(v.Node, next)
	got := pub.last["request"].(bridge.RequestView)

	if got.Current.URL != "{{env.base_url}}/signin" || !got.Dirty {
		t.Fatalf("view %+v", got)
	}
}

func TestRequestService_Send_should_publish_the_response(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.Response == nil || !got.Response.Passed || len(got.Response.Received) == 0 || got.Sending {
		t.Fatalf("response %+v, sending %v", got.Response, got.Sending)
	}
	if !b.Called("Send") {
		t.Fatal("the backend was not asked to send")
	}
}

func TestRequestService_Send_Given_an_XML_response_Then_the_body_goes_to_the_window_for_its_tree(t *testing.T) {
	tests := []struct {
		name, contentType, text string
		want                    bool
	}{
		{name: "application/xml", contentType: "application/xml; charset=utf-8", text: `<D:multistatus xmlns:D="DAV:"/>`, want: true},
		{name: "text/xml", contentType: "text/xml", text: `<a/>`, want: true},
		{name: "a +xml media type", contentType: "application/atom+xml", text: `<feed/>`, want: true},
		{name: "html is not shown as a tree", contentType: "text/html", text: `<html/>`},
		{name: "plain text", contentType: "text/plain", text: `<a/>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, v, pub, b := openLogin(t)
			b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed,
				Record: &engine.Record{Status: 207, Body: engine.Body{Text: tt.text, ContentType: tt.contentType, Size: int64(len(tt.text))}}}}

			reqs.Send(v.Node, "")
			got := pub.last["request"].(bridge.RequestView)

			if has := got.Response.BodyXML != ""; has != tt.want {
				t.Fatalf("bodyXml %q, want present %v", got.Response.BodyXML, tt.want)
			}
		})
	}
}

func TestRequestService_setters_should_edit_the_selected_version(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	reqs.SetURL(v.Node, "{{env.base_url}}/signin?next=home")
	reqs.SetAuth(v.Node, "bearer", "{{secret.token}}")
	reqs.SetBodyKind(v.Node, "text")
	reqs.SetBodyText(v.Node, `{"a":1}`)
	got := pub.last["request"].(bridge.RequestView)

	if got.Current.URL != "{{env.base_url}}/signin" || len(got.Current.Query) != 1 || got.Current.Query[0].Key != "next" {
		t.Fatalf("url %q query %+v", got.Current.URL, got.Current.Query)
	}
	if !slices.Equal(got.Auth.Preview.Lines, []string{"Authorization: Bearer {{secret.token}}"}) {
		t.Fatalf("preview %+v", got.Auth.Preview) // Before: the Auth section showed a sentence made in the front end
	}
	if got.Auth.Kind != "bearer" || got.Auth.Value != "{{secret.token}}" || got.BodyKind != "text" || got.Current.Body.JSON != `{"a":1}` {
		t.Fatalf("auth %+v, body kind %q, body %+v", got.Auth, got.BodyKind, got.Current.Body)
	}
}

// The Params rows hold what the URL carries, so writing the rows takes the query out of the URL: it is not sent twice.
func TestRequestService_SetRows_Given_rows_for_the_query_When_set_Then_the_URL_holds_no_query_of_its_own(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetURL(v.Node, "{{env.base_url}}/signin")

	// Act
	err := reqs.SetRows(v.Node, "query", []model.KeyValue{{Key: "next", Value: "home"}})

	// Assert
	got := pub.last["request"].(bridge.RequestView)
	if err != nil || got.Current.URL != "{{env.base_url}}/signin" || got.FullURL != "{{env.base_url}}/signin?next=home" {
		t.Fatalf("err %v, url %q, full %q", err, got.Current.URL, got.FullURL)
	}
}

func TestWorkspaceService_Menu_should_offer_what_applies_to_the_row(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	menu := app.Workspace().Menu([]string{req.ID})

	var actions []string
	for _, e := range menu {
		actions = append(actions, e.Action)
	}
	// Rename used to ask for the whole path ("auth/login") under the title
	// "Rename / move", yet could not move to another collection. It now asks
	// for the name, and Move to… does the moving.
	// Delete asks nothing: the request goes to the trash and a toast offers Undo.
	if strings.Join(actions, ",") != "open,duplicate,rename,move,labels,delete" {
		t.Fatalf("menu %v", actions)
	}
	if menu[2].Prompt == nil || menu[2].Prompt.Initial != "login" || menu[3].Dialog != "move" || menu[4].Dialog != "labels" || menu[5].Confirm != "" {
		t.Fatalf("prompt %+v, move %+v, labels %+v, confirm %q", menu[2].Prompt, menu[3], menu[4], menu[5].Confirm)
	}
}

func TestWorkspaceService_Do_newRequest_should_create_it_and_ask_to_open_it(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().Do("newRequest", []string{coll.ID}, "health-check", "")

	if opened, _ := pub.last["open"].(string); opened == "" {
		t.Fatalf("no open event; events %v", pub.names)
	}
}

func TestEnvironmentService_Open_then_SetRows_should_show_variables_and_mark_dirty(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	var env bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots {
		for _, c := range n.Children {
			if c.Kind == "environment" && c.Label == "staging" {
				env = c
			}
		}
	}
	svc := app.Environments()

	v, err := svc.Open(env.ID)
	svc.SetRows(env.ID, append(v.Rows, bridge.EnvRow{Name: "region", Value: "eu"}))
	got := pub.last["environment"].(bridge.EnvView)

	if err != nil || v.Name != "staging" || len(v.Rows) != 2 || !v.Rows[1].Secret {
		t.Fatalf("view %+v, err %v", v, err)
	}
	if !got.Dirty || len(got.Rows) != 3 {
		t.Fatalf("after edit %+v", got)
	}
}

func TestPanelsService_should_publish_the_run_log_and_history_after_a_send(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, Values: map[string]any{"defaults.environment": "staging"}}
	b.NextSend = &vmtest.Sending{
		EventList: []engine.Event{
			engine.RequestSent{Method: "POST", URL: "https://s/login", RequestPath: "auth/login", Version: "1"},
			engine.ResponseReceived{Status: 200, Duration: 12 * time.Millisecond},
		},
		Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Version: "1", RequestPath: "auth/login"}},
	}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	panels := app.Panels()
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	reqs := app.Requests()
	if _, err := reqs.Open(req.ID); err != nil {
		t.Fatal(err)
	}

	reqs.Send(req.ID, "")
	got := panels.State()

	if len(got.History) != 1 || got.History[0].Node != req.ID {
		t.Fatalf("history %+v, request node %q", got.History, req.ID)
	}
	var lines []string
	for _, sec := range got.Log {
		for _, l := range sec.Lines {
			lines = append(lines, l.Message)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "→ POST https://s/login") {
		t.Fatalf("log %v", lines)
	}
	if _, ok := pub.last["panels"]; !ok {
		t.Fatal("no panels event")
	}

	panels.ClearLog()
	panels.ClearHistory()
	panels.ClearProblems()
	cleared := panels.State()

	if len(cleared.History) != 0 || len(cleared.Log) != 0 {
		t.Fatalf("after clearing: history %+v, log %+v", cleared.History, cleared.Log)
	}
}

func TestSettingsService_State_should_list_groups_and_the_appearance(t *testing.T) {
	app, pub := fixture(t)
	svc := app.Settings()

	v := svc.State()
	svc.Set("appearance.theme", "dark")

	if len(v.Groups) == 0 || v.Appearance.FontSize == 0 {
		t.Fatalf("settings %+v", v.Appearance)
	}
	if _, ok := pub.last["settings"]; !ok {
		t.Fatal("no settings event")
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_send_button_is_orange_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.SendButton
	svc.Set("appearance.send_button", "emerald")
	after := svc.State().Appearance.SendButton

	// Before: the Send button had one fixed colour; the window could not be told another.
	if before != "orange" || after != "emerald" {
		t.Fatalf("send button before %q, after %q; want orange then emerald", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_density_is_comfortable_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.Density
	svc.Set("appearance.density", "compact")
	after := svc.State().Appearance.Density

	// Before: rows, controls and gaps had one size; a crowded workspace could not be shown tighter.
	if before != "comfortable" || after != "compact" {
		t.Fatalf("density before %q, after %q; want comfortable then compact", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_the_view_is_simple_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.View
	svc.Set("appearance.view", "advanced")
	after := svc.State().Appearance.View

	// Before: the window had one view, with every control; there was no way to ask for fewer.
	if before != "simple" || after != "advanced" {
		t.Fatalf("view before %q, after %q; want simple then advanced", before, after)
	}
}

func TestSecretsService_State_should_list_secrets_without_values(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, SecretList: []flowi.SecretInfo{{Environment: "staging", Name: "password"}}}
	svc := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Secrets()

	v := svc.State()

	if len(v.Secrets) == 0 || v.Secrets[0].Name != "password" || v.Secrets[0].State != "missing" {
		t.Fatalf("secrets %+v", v.Secrets)
	}
}

func TestManagerService_State_should_list_the_mounted_collections(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Manager()

	v := svc.State()

	if len(v.Collections) != 1 || v.Collections[0].Name != "Shop" {
		t.Fatalf("collections %+v", v.Collections)
	}
}

func TestImportService_Preview_should_show_the_planned_files(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Plan = flowi.ImportPlan{Collection: c.Manifest.ID, Files: []flowi.PlannedFile{{Rel: "requests/health.req.yaml", Kind: flowi.PlannedRequest, Name: "health"}}}
	pub := &published{}
	svc := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit).Import()
	v := svc.State()

	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/health")
	svc.Preview()
	got := pub.last["import"].(bridge.ImportView)

	if len(v.Kinds) < 8 || v.Collection != string(c.Manifest.ID) {
		t.Fatalf("wizard %+v", v)
	}
	if !got.CanImport || len(got.Files) != 1 || got.Files[0].Rel != "requests/health.req.yaml" || !strings.Contains(got.Summary, "1 request") {
		t.Fatalf("preview %+v", got)
	}
}

func TestSchedulesService_Save_should_add_a_schedule_and_report_bad_input(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()

	problem := svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "@daily", Inputs: "email=a@b.c"})
	badInput := svc.Save("", bridge.ScheduleView{Name: "x", Flow: "signup", Cron: "@daily", Inputs: "no-equals"})
	v := svc.State()

	if problem != "" || len(v.Schedules) != 1 || v.Schedules[0].Name != "nightly" || v.Schedules[0].FlowLabel != "Shop › signup" {
		t.Fatalf("problem %q, schedules %+v", problem, v.Schedules)
	}
	if !strings.Contains(badInput, "name=value") {
		t.Fatalf("bad input said %q", badInput)
	}
}

func TestSchedulesService_State_should_say_a_schedule_in_words_and_when_it_fires(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()
	svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "0 3 * * *"})
	svc.Save("", bridge.ScheduleView{Name: "paused", Flow: "signup", Cron: "@hourly", Disabled: true})

	v := svc.State()

	nightly, paused := v.Schedules[0], v.Schedules[1]
	if nightly.When != "Every day at 03:00" || nightly.NextAt == "" || len(nightly.Fires) != 1 {
		t.Fatalf("nightly %+v", nightly)
	}
	if paused.NextAt != "" || len(paused.Fires) != 0 || paused.Fires == nil {
		t.Fatalf("a disabled schedule is never due, and its firings are an empty list, not null: %+v", paused)
	}
}

func TestReplayerService_Start_should_report_a_bad_latency_without_starting(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Replayer()
	svc.State()

	svc.Start(bridge.ReplayerForm{Latency: "soon"})
	v := svc.State()

	if v.State != "stopped" || !strings.Contains(v.Error, "latency must be a duration") {
		t.Fatalf("replayer %+v", v)
	}
}

func TestReplayerService_Preview_should_list_the_apis_the_saved_requests_call(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c},
		ForwardTargetList: []flowi.ForwardTarget{{Base: "https://a.test", Requests: 2}, {Base: "{{host}}", Problem: "no value", Requests: 1}}},
		bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Replayer().Preview()

	if len(v.Targets) != 2 || v.Targets[0].Base != "https://a.test" || v.Targets[0].Requests != 2 || v.Targets[1].Problem != "no value" {
		t.Fatalf("preview %+v", v)
	}
}

func TestReplayerService_State_should_offer_drafts_and_collections_to_save_requests_in(t *testing.T) {
	a, d := vmtest.SampleCollection(), vmtest.SampleCollection()
	a.Manifest.ID, a.Manifest.Name = "A1", "Shop"
	d.Manifest.ID, d.Manifest.Name = "D1", "untitled-1"
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{a, d}, DraftIDs: map[model.ID]bool{"D1": true}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	var labels []string
	for _, c := range app.Replayer().State().Targets {
		labels = append(labels, c.Label)
	}

	if len(labels) != 3 || labels[1] != "Shop" || labels[2] != "untitled-1 (draft)" {
		t.Fatalf("targets %v", labels)
	}
}

func TestBlueprintsService_State_should_list_blueprints_of_the_collections(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Blueprints = []model.Blueprint{{Meta: model.Meta{ID: "B1", Name: "Login journey"}, Path: "login-journey", Params: []model.Param{{Name: "user", Default: "ann"}}}}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	svc := app.Blueprints()
	app.Start(t.Context())

	v := svc.State()
	own := slices.DeleteFunc(slices.Clone(v.Blueprints), func(b bridge.BlueprintView) bool { return b.BuiltIn })

	if len(own) != 1 || own[0].Kind != "flow" || own[0].Params[0].Default != "ann" {
		t.Fatalf("blueprints %+v", v.Blueprints)
	}
}

// The screen was empty for a workspace without blueprints of its own, though
// new requests start with Flowi's built-in hooks: those are listed too.
// Before: the dataset hook was missing from the list, and no blueprint said what its steps were.
func TestBlueprintsService_State_Given_no_blueprints_Then_it_lists_the_built_in_hooks(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Blueprints().State()

	want := map[string]string{"built-in/http-post": "post-hooks", "built-in/async-pre": "pre-hooks", "built-in/async-post": "post-hooks", "built-in/grpc-pre": "pre-hooks", "built-in/grpc-post": "post-hooks", "built-in/dataset-pre": "pre-hooks", "built-in/dataset-post": "post-hooks"}
	got := map[string]string{}
	for _, b := range v.Blueprints {
		if !b.BuiltIn || b.Name == "" || b.Group == "" || len(b.Steps) != b.Nodes || b.Steps[0].Type == "" || b.Steps[0].Detail == "" {
			t.Fatalf("blueprint %+v, want a named built-in that says its group and lists its steps", b)
		}
		got[b.Key] = b.Kind
	}
	if !maps.Equal(got, want) {
		t.Fatalf("built-ins %v, want %v", got, want)
	}
}

func TestRequestService_Snippet_should_follow_edits_and_formats(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.PreviewResult = engine.Preview{Masked: engine.PreviewRequest{Method: "POST", URL: "https://s/login"}}

	reqs.SetSnippetFormat(v.Node, "wget")
	got := pub.last["request"].(bridge.RequestView)

	if got.Snippet.Format != "wget" || len(got.Snippet.Formats) != 7 {
		t.Fatalf("snippet %+v", got.Snippet)
	}
}

func TestRequestService_UsedBy_and_Cookies_should_answer_for_the_request(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	used := reqs.UsedBy(v.Node)
	cookies := reqs.Cookies(v.Node)

	if used.Rows == nil || cookies.Cookies == nil {
		t.Fatalf("used by %+v, cookies %+v", used, cookies)
	}
}

func TestRequestService_async_and_grpc_requests_should_expose_their_blocks(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests = append(c.Requests,
		model.Request{Meta: model.Meta{ID: "R8", Name: "Events"}, Path: "events", File: "/c/requests/events.req.yaml", Default: "1",
			Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "nats", Server: "nats://localhost", Channel: "orders", Send: &model.AsyncSend{}}}}},
		model.Request{Meta: model.Meta{ID: "R9", Name: "Rpc"}, Path: "rpc", File: "/c/requests/rpc.req.yaml", Default: "1",
			Versions: []model.RequestVersion{{Label: "1", GRPC: &model.GRPC{Server: "grpc://localhost:9", Method: "x.Svc/Get"}}}})
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	open := func(label string) bridge.RequestView {
		for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
			if n.Label == label {
				v, err := reqs.Open(n.ID)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
		}
		t.Fatalf("no request %q", label)
		return bridge.RequestView{}
	}

	async := open("Events")
	reqs.SetMode(async.Node, "send_receive")
	got := pub.last["request"].(bridge.RequestView)
	grpc := open("Rpc")

	if async.Kind != "async" || async.Async == nil || async.Async.Mode != "send" || len(async.Async.Protocols) < 5 {
		t.Fatalf("async %+v", async.Async)
	}
	if got.Async.Mode != "send_receive" || got.Async.Block.Receive == nil {
		t.Fatalf("after SetMode %+v", got.Async)
	}
	if grpc.Kind != "grpc" || grpc.GRPC == nil || grpc.GRPC.Block.Method != "x.Svc/Get" {
		t.Fatalf("grpc %+v", grpc.GRPC)
	}
}

func TestHooksService_should_edit_the_hooks_as_two_documents_and_save_them(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	if _, err := app.Requests().Open(req.ID); err != nil {
		t.Fatal(err)
	}
	hooks := app.Hooks()

	v, err := hooks.Open(req.ID)
	app.Flows().Insert(v.Post, "log", "$.nodes", 0)
	dirty := pub.last["hooks"].(bridge.HooksView).Dirty
	problem := hooks.Save(req.ID)

	if err != nil || v.Pre == "" || v.Post == "" || !dirty {
		t.Fatalf("view %+v, err %v, dirty %v", v, err, dirty)
	}
	if problem != "" || !b.Called("SaveRequest") {
		t.Fatalf("save problem %q, backend calls", problem)
	}
}

func TestSessionService_should_keep_and_restore_the_open_tabs(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, Session: t.TempDir(), Values: map[string]any{"ui.restore_tabs": true}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	session := app.Session()

	session.SaveTabs([]string{"r:C1:R1", "f:C1:F1"})
	app.Shutdown() // waits for the queued write
	got := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithLogger(slog.New(slog.DiscardHandler))).Session().Restore()

	if strings.Join(got, ",") != "r:C1:R1,f:C1:F1" {
		t.Fatalf("restored %v", got)
	}
}

func TestApp_Dirty_should_report_unsaved_edits_in_open_documents(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	clean := app.Dirty()

	app.Requests().SetURL(v.Node, "{{env.base_url}}/signin")

	if clean || !app.Dirty() {
		t.Fatalf("clean %v, dirty after an edit %v", clean, app.Dirty())
	}
}

func TestApp_KeepEdits_Given_an_edited_request_When_quitting_Then_the_edit_is_stored_not_lost(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Requests().SetURL(v.Node, "{{env.base_url}}/signin")

	lost := app.KeepEdits()

	if lost {
		t.Fatal("an edit of a request is kept in its slot on quit; the user should not be asked about it")
	}
}

func TestApp_KeepEdits_Given_an_edited_flow_When_quitting_Then_the_edit_counts_as_lost(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().AddStep(v.Node, "log", 0, 0, 0, false)

	lost := app.KeepEdits()

	if !lost {
		t.Fatal("flows have no edit slot: unsaved edits must be confirmed")
	}
}

func TestWelcomeService_should_show_the_latest_changes_and_the_telemetry_choice(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Welcome()

	v := svc.State()
	tele := svc.Telemetry()

	if v.Version == "" || tele.Level != "off" || tele.Previews["full"] == "" || tele.Explanation == "" {
		t.Fatalf("welcome %+v, telemetry %+v", v, tele)
	}
}

func openTwoUnits(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	return openPair(t, nil)
}

// openPair is openTwoUnits with login waiting for loginNeeds (a file written by hand may make it wait for a later step).
func openPair(t *testing.T, loginNeeds []string) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Pair"}, Path: "pair", File: "/c/flows/pair.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Needs: loginNeeds, Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
		{ID: "wait", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
		{ID: "verify", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2", Path: "auth/verify"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app.Flows(), v, pub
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

func TestRequestService_should_send_the_json_body_and_pin_and_extract(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	err := reqs.ExtractAsVariable(v.Node, "ok", "$.ok")
	file, pinErr := reqs.PinExample(v.Node, "success")

	if got.Response == nil || got.Response.BodyJSON == nil {
		t.Fatalf("no json body: %+v", got.Response)
	}
	if err != nil || pinErr != nil || file == "" {
		t.Fatalf("extract %v, pin %q %v", err, file, pinErr)
	}
}

// Before: sharing a request with its response took three manual, unmasked copies.
func TestRequestService_BugReport_should_write_the_last_send_as_markdown_and_say_what_it_masked(t *testing.T) {
	reqs, v, _, _ := openLogin(t)
	_, before := reqs.BugReport(v.Node)
	reqs.Send(v.Node, "")

	got, err := reqs.BugReport(v.Node)

	if before == nil {
		t.Error("a report before any send did not say to send first")
	}
	if err != nil || !strings.HasPrefix(got.Text, "### ") || !strings.Contains(got.Text, "**cURL**") || got.Masked == nil {
		t.Fatalf("err %v masked %v text:\n%s", err, got.Masked, got.Text)
	}
}

// Before: a failed response was a status chip and a body: the reader worked out what it meant.
func TestRequestService_Given_a_failed_send_When_it_is_a_429_Then_the_view_carries_a_diagnosis_and_the_ticket_the_reason(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 429, Version: "1", RequestPath: "auth/login", At: time.Now(), Header: []engine.Header{{Name: "Retry-After", Value: "6"}}, Body: engine.Body{JSON: map[string]any{"error": "rate_limited"}}}}}

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)
	ticket, err := reqs.BugReport(v.Node)

	if got.Response == nil || got.Response.Diagnosis == nil || got.Response.Diagnosis.Kind != vm.DiagRateLimit || got.Response.Diagnosis.RetryAt == "" {
		t.Fatalf("no rate-limit diagnosis: %+v", got.Response)
	}
	if err != nil || !strings.Contains(ticket.Text, "**Why it failed**") || !strings.Contains(ticket.Text, "You are sending too fast") {
		t.Fatalf("err %v ticket:\n%s", err, ticket.Text)
	}
}

// Before: any send problem dimmed the response as an old one, so the answer to a send that did fail (a timeout, a TLS
// error) could not carry its own explanation, and a refused send would have shown the old response's explanation.
func TestRequestService_Given_a_send_problem_When_the_send_has_its_own_response_Then_it_keeps_the_diagnosis_but_a_refused_send_does_not(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusError, Seed: 8,
		Diags:  diag.List{diag.New(diag.CodeHTTPTimeout, diag.Location{}, map[string]string{"timeout": "30s"})},
		Record: &engine.Record{Version: "1", RequestPath: "auth/login", At: time.Now(), Attempts: []engine.AttemptRecord{{Error: "timed out after 30s"}}}}}
	reqs.Send(v.Node, "")
	own := pub.last["request"].(bridge.RequestView)

	b.SendErr = errors.New("the backend is down")
	reqs.Send(v.Node, "")
	refused := pub.last["request"].(bridge.RequestView)

	if own.SendError == "" || own.Response == nil || own.Response.Diagnosis == nil || own.Response.Diagnosis.Kind != vm.DiagTimeout {
		t.Fatalf("a timeout with its own record should be diagnosed: %+v", own.Response)
	}
	if refused.SendError == "" || refused.Response == nil || refused.Response.Diagnosis != nil {
		t.Fatalf("a refused send shows the older response, which is not what failed: %+v", refused.Response)
	}
}

// Before: nothing said which failures it could not explain, so a wrong guess would have looked like the rule.
func TestRequestService_Given_a_send_that_passed_Then_the_view_has_no_diagnosis_and_the_ticket_no_reason(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)
	ticket, _ := reqs.BugReport(v.Node)

	if got.Response == nil || got.Response.Diagnosis != nil || strings.Contains(ticket.Text, "Why it failed") {
		t.Fatalf("a passing send was diagnosed: %+v\n%s", got.Response, ticket.Text)
	}
}

// Before: the pane could not say how a response differed from the one before it.
func TestRequestService_ComparePrevious_should_list_what_changed_since_the_earlier_send(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	_, none := reqs.ComparePrevious(v.Node)
	reqs.Send(v.Node, "")
	_, onlyOne := reqs.ComparePrevious(v.Node)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": false}}}}}
	reqs.Send(v.Node, "")

	got, err := reqs.ComparePrevious(v.Node)

	if none == nil || onlyOne == nil || !strings.Contains(onlyOne.Error(), "no earlier response") {
		t.Errorf("before a second send: %v, %v", none, onlyOne)
	}
	if err != nil || got.Same || got.OldStatus != 200 || got.NewStatus != 404 || got.BodyMode != "json" || len(got.Body) != 1 || got.Body[0].Path != "$.ok" || got.Body[0].Old != "true" || got.Body[0].New != "false" {
		t.Fatalf("err %v diff %+v", err, got)
	}
}

// Before: only the send just before could be compared; a picked one could not.
func TestRequestService_CompareWith_should_compare_the_shown_response_with_a_picked_send(t *testing.T) {
	// Arrange
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed, Seed: 8,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": false}}}}}
	reqs.Send(v.Node, "")
	exchanges := pub.last["request"].(bridge.RequestView).Exchanges
	var first int
	for _, e := range exchanges {
		if !e.Current {
			first = e.ID
		}
	}

	// Act
	got, err := reqs.CompareWith(v.Node, first)
	_, self := reqs.CompareWith(v.Node, exchanges[0].ID)
	_, unknown := reqs.CompareWith(v.Node, 9999)

	// Assert
	if err != nil || got.OldStatus != 200 || got.NewStatus != 404 {
		t.Errorf("err %v diff %+v: the picked older send is the before", err, got)
	}
	if self == nil || unknown == nil {
		t.Errorf("comparing with itself or with an unknown send gave no error: %v, %v", self, unknown)
	}
}

func countCalls(b *vmtest.Backend, call string) int {
	n := 0
	for _, c := range b.CallLog() {
		if c == call {
			n++
		}
	}
	return n
}

// Before: a check being written could only be tried by sending again, which made another record for a POST.
func TestRequestService_EvalChecks_should_judge_checks_on_the_shown_response_without_sending(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	reqs.Send(v.Node, "")
	sent := countCalls(b, "Send")

	got := reqs.EvalChecks(v.Node, []string{"status == 200", "response.body.ok == false", "vars.token != empty"})

	if len(got.Checks) != 3 || got.At == "" || got.Checks[0].Verdict != "passed" || got.Checks[1].Verdict != "failed" || got.Checks[2].Verdict != "unknown" {
		t.Fatalf("%+v", got)
	}
	if countCalls(b, "Send") != sent {
		t.Fatalf("a check was tried by sending: %v", b.CallLog())
	}
}

func TestRequestService_EvalChecks_Given_no_response_yet_Then_there_is_nothing_to_judge(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.EvalChecks(v.Node, []string{"status == 200"})

	if got.At != "" || got.Checks == nil || len(got.Checks) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestRequestService_URLSpans_and_Suggest_should_know_the_environment(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	spans := reqs.URLSpans(v.Node, "https://x.test/{{env.base_url}}/{{env.nope}}")
	got := reqs.Suggest(v.Node, "https://x.test/{{env.", len("https://x.test/{{env."))

	var parts []string
	for _, s := range spans {
		parts = append(parts, s.Part)
	}
	joined := strings.Join(parts, ",")
	if !strings.Contains(joined, "variable") || !strings.Contains(joined, "unknown-variable") {
		t.Fatalf("parts %v", parts)
	}
	if len(got.Items) == 0 || !strings.HasPrefix(got.Items[0].Insert, "env.") || got.From != len("https://x.test/{{") {
		t.Fatalf("suggestions %+v", got)
	}
}

func TestRequestService_TemplateSpans_should_colour_variables_and_not_read_text_as_a_url(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	// Before: header and query values had no template colour; URLSpans on them would have coloured "Bearer" as a scheme or host.
	spans := reqs.TemplateSpans(v.Node, "Bearer {{env.nope}}")

	var parts []string
	for _, s := range spans {
		parts = append(parts, s.Part)
	}
	if got := strings.Join(parts, ","); got != "text,unknown-variable" {
		t.Fatalf("parts %v, want text then unknown-variable", parts)
	}
}

func TestRequestService_Settings_should_list_what_a_version_may_set(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	reqs.AddSetting(v.Node, "timeout")
	got := reqs.Settings(v.Node)
	problems := reqs.SetSettings(v.Node, []bridge.SettingRowView{{Key: "timeout", Raw: "soon"}})
	schemas := reqs.Schemas(v.Node)

	if len(got.Rows) != 1 || got.Rows[0].Key != "timeout" || len(got.Available) == 0 {
		t.Fatalf("settings %+v", got)
	}
	if len(problems) != 1 {
		t.Fatalf("problems %v", problems)
	}
	if schemas == nil {
		t.Fatal("schemas must be a list")
	}
}

func TestRequestService_ShowExchange_should_show_an_earlier_send_until_ShowLatest(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	reqs.ShowExchange(v.Node, 1)
	shown := pub.last["request"].(bridge.RequestView)
	reqs.ShowLatest(v.Node)
	latest := pub.last["request"].(bridge.RequestView)

	if !shown.ShowingHistory || !strings.HasPrefix(shown.Response.Title, "History · ") || latest.ShowingHistory {
		t.Fatalf("shown %+v, latest %+v", shown.ShowingHistory, latest.ShowingHistory)
	}
}

// Before: the response pane could only step back to "an earlier response" through the footer's history; the request
// itself listed nothing, so there was nothing to pick from beside its response.
func TestRequestService_Exchanges_should_list_this_requests_sends_newest_first_and_mark_the_one_shown(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	reqs.Send(v.Node, "")

	latest := pub.last["request"].(bridge.RequestView).Exchanges
	reqs.ShowExchange(v.Node, latest[1].ID)
	older := pub.last["request"].(bridge.RequestView).Exchanges

	if len(latest) != 2 || !latest[0].Current || latest[1].Current || latest[0].ID <= latest[1].ID {
		t.Fatalf("latest %+v", latest)
	}
	if older[0].Current || !older[1].Current {
		t.Fatalf("after picking the older one: %+v", older)
	}
}

func TestWorkspaceService_NewIn_and_NewScratchRequest_should_create_and_ask_to_open(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().NewScratchRequest()
	scratch, _ := pub.last["open"].(string)
	app.Workspace().NewIn("flow", coll.ID, "journeys/signup", "")
	flow, _ := pub.last["open"].(string)

	if scratch == "" || flow == "" || scratch == flow {
		t.Fatalf("opened %q then %q", scratch, flow)
	}
}

func TestWorkspaceService_NewIn_Given_no_collection_Then_a_message_or_gRPC_draft_opens_in_Scratch(t *testing.T) {
	for _, tc := range []struct{ kind, protocol string }{
		{"async", "mqtt"},
		{"grpc", ""},
	} {
		app, pub := fixture(t)
		app.Start(t.Context())

		app.Workspace().NewIn(tc.kind, "", "", tc.protocol)
		opened, _ := pub.last["open"].(string)

		if opened == "" {
			t.Fatalf("%s: nothing opened", tc.kind)
		}
	}
}

func TestRequestService_SaveTo_should_move_the_request_and_ask_to_open_it(t *testing.T) {
	other := model.Collection{Root: "/d", Manifest: model.Manifest{Meta: model.Meta{ID: "C2", Name: "Other"}, File: "/d/flowi.yaml"}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection(), other}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	if _, err := reqs.Open("r:C1:R1"); err != nil {
		t.Fatal(err)
	}

	reqs.SaveTo("r:C1:R1", "c:C2", "kept/login")

	// Moved to another collection, it is another row: that one opens and this tab closes.
	if pub.last["open"] != "r:C2:R1" || pub.last["close"] != "r:C1:R1" {
		t.Fatalf("open %v, close %v", pub.last["open"], pub.last["close"])
	}
}

func TestRequestService_SetMethod_Given_a_WebDAV_method_Then_its_headers_and_example_body_are_filled_in(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	if err := reqs.SetMethod(v.Node, "propfind"); err != nil {
		t.Fatal(err)
	}

	got := pub.last["request"].(bridge.RequestView)
	depth := ""
	for _, h := range got.Current.Headers {
		if h.Key == "Depth" {
			depth = h.Value
		}
	}
	if got.Current.Method != "PROPFIND" || depth != "1" || !strings.Contains(got.Current.Body.Text, "<D:propfind") || got.BodyFormat != "xml" {
		t.Fatalf("method %q headers %+v format %q", got.Current.Method, got.Current.Headers, got.BodyFormat)
	}
}

func TestRequestService_SaveAsNew_should_copy_to_the_chosen_place_and_open_it_leaving_the_original(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.SaveAsNew(v.Node, "c:C1/requests/auth", "login-two")

	opened, _ := pub.last["open"].(string)
	if opened == "" || opened == v.Node || !b.Called("DuplicateRequestTo C1 auth/login-two") || pub.last["close"] != nil {
		t.Fatalf("open %q close %v calls %v", opened, pub.last["close"], b.CallLog())
	}
}

func TestRequestService_SaveAsNew_Given_a_row_that_is_not_a_place_Then_a_notice_and_no_copy(t *testing.T) {
	reqs, v, pub, b := openLogin(t)

	reqs.SaveAsNew(v.Node, v.Node, "x")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || b.Called("DuplicateRequestTo C1 x") {
		t.Fatalf("notice %+v calls %v", notice, b.CallLog())
	}
}

func TestRequestService_PlaceOf_should_name_the_folder_the_request_is_in(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.PlaceOf(v.Node)

	if got != "c:C1/requests/auth" {
		t.Fatalf("got %q", got)
	}
}

func TestRequestService_SuggestCopyName_should_add_copy_to_the_name(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	got := reqs.SuggestCopyName(v.Node)

	if got != "login-copy" {
		t.Fatalf("got %q", got)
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

func TestRequestService_view_should_name_the_verb_the_tab_and_pickers_colour(t *testing.T) {
	_, v, _, _ := openLogin(t)

	if v.Verb != "POST" {
		t.Fatalf("verb %q", v.Verb)
	}
}

func TestRequestService_DeleteVersion_should_refuse_the_only_version(t *testing.T) {
	reqs, v, _, b := openLogin(t)

	needsConfirm, err := reqs.DeleteVersion(v.Node, false)

	if err == nil || needsConfirm || len(b.Saved) != 0 {
		t.Fatalf("needs confirm %v, err %v, saved %d", needsConfirm, err, len(b.Saved))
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

func TestWorkspaceService_Location_should_say_where_the_collection_of_a_node_lives(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	got := app.Workspace().Location(req.ID)
	none := app.Workspace().Location("screen:welcome")

	if got.Name == "" || got.Scratch || none.Name != "" {
		t.Fatalf("location %+v, of a screen %+v", got, none)
	}
}

// await polls until cond holds, for at most a few seconds (the runner changes state on
// its own goroutines, and the app's actor runs what they post).
func await(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		runtime.Gosched()
	}
}

func TestSchedulesService_StartRunner_should_run_the_schedules_and_StopRunner_end_them(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewActor(t.Context()), (&published{}).emit)
	svc := app.Schedules()
	svc.State()

	svc.StartRunner()
	await(t, "the schedules to run", func() bool { return svc.State().Runner.State == "running" })
	started := svc.State().Runner
	svc.StopRunner()
	await(t, "the schedules to stop", func() bool { return svc.State().Runner.State == "stopped" })
	app.Shutdown()

	if len(started.Upcoming) != 1 || started.Upcoming[0].Name != "nightly" || started.TriggerAddr == "" {
		t.Fatalf("runner %+v", started)
	}
}

func TestBlueprintsService_Where_should_name_the_collection_and_folder_of_a_row(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	got := app.Blueprints().Where(req.ID)
	none := app.Blueprints().Where("screen:welcome")

	if got.Collection == "" || none.Collection != "" {
		t.Fatalf("where %+v, none %+v", got, none)
	}
}

func TestSystemService_ExpressionHelp_should_say_what_a_field_can_read(t *testing.T) {
	app, _ := fixture(t)

	got := app.System().ExpressionHelp("message.check")

	if got.Title == "" || len(got.Names) == 0 || len(got.Tools) == 0 || len(got.Generators) == 0 || len(got.Examples) == 0 {
		t.Fatalf("help %+v", got)
	}
}

func TestRequestService_stored_responses_should_be_listed_shown_pinned_and_deleted(t *testing.T) {
	c := vmtest.SampleCollection()
	rec := engine.Record{Status: 201, Version: "1"}
	b := &vmtest.Backend{Cols: []model.Collection{c}, SavedRecord: &rec, Stored: []flowi.StoredResponse{
		{Kind: flowi.StoredExample, Name: "ok", Status: 200},
		{Kind: flowi.StoredSaved, Version: "1", Name: "201", Status: 201},
		{Kind: flowi.StoredSaved, Version: "1", Name: "last", Status: 201},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	svc := app.Requests()

	listed := svc.StoredResponses(v.Node)
	shown := svc.ShowStored(v.Node, "1", "201")
	title := ""
	if rv, err := svc.Open(v.Node); err == nil && rv.Response != nil {
		title = rv.Response.Title
	}
	problem := svc.DeleteStored(v.Node, "saved", "1", "last")
	after := svc.StoredResponses(v.Node)

	if len(listed) != 3 || listed[0].Kind != "example" || len(after) != 2 || problem != "" || shown != "" {
		t.Fatalf("listed %+v, after %+v, problem %q shown %q", listed, after, problem, shown)
	}
	if !strings.Contains(title, "Saved 201") {
		t.Fatalf("the response pane shows %q", title)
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

func TestWorkspaceService_Reorder_should_keep_the_order_of_a_folder_and_show_it_in_the_tree(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	group, _ := findNode(app.Workspace().Tree().Roots, "requests")

	app.Workspace().Reorder(group.ID, []string{"verify", "login"}, false)

	if !b.Called("SetFolderOrder requests verify,login") {
		t.Fatal("the order was not set")
	}
}

func TestWorkspaceService_Reorder_Given_a_row_that_is_not_a_folder_Then_says_so(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	app.Workspace().Reorder(req.ID, []string{"x"}, false)

	n, ok := pub.last["notice"].(bridge.Notice)
	if !ok || n.Level != "error" {
		t.Fatalf("notice %+v", pub.last["notice"])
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

func TestRequestService_SetVersionDetails_should_give_the_selected_version_a_name_and_a_description(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	app.Requests().SetVersionDetails(v.Node, "  Before the tax change ", "Prices without VAT.")
	got, _ := app.Requests().Open(v.Node)

	if got.Current.Name != "Before the tax change" || got.Current.Docs != "Prices without VAT." || got.VersionNames[0] != "Before the tax change" || len(got.VersionNames) != len(got.Versions) {
		t.Fatalf("version %+v, names %v", got.Current, got.VersionNames)
	}
}

func TestTrashService_Sweep_should_move_stale_drafts_except_those_open_in_a_tab(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Values: map[string]any{"ui.drafts_trash_after": 7 * 24 * time.Hour}, StaleDrafts: []flowi.TrashedItem{
		{ID: "T1", Kind: flowi.TrashRequest, Name: "RQ1", Path: "untitled"},
		{ID: "T2", Kind: flowi.TrashRequest, Name: "RQ2", Path: "untitled-2"},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Trash()

	moved := svc.Sweep([]string{"r:SCRATCH:RQ2"}) // a tab of the second one is open
	view := svc.State()

	if moved != 1 || len(view.Items) != 1 || view.Items[0].Path != "untitled" || view.After != "7 days" {
		t.Fatalf("moved %d, trash %+v", moved, view)
	}
	path, err := svc.Restore("T1")
	problem := svc.Empty()
	if err != nil || path != "untitled" || problem != "" || len(svc.State().Items) != 0 {
		t.Fatalf("restored %q, %v, emptied %q", path, err, problem)
	}
}

func TestRequestService_Missing_should_list_undefined_variables_once_each(t *testing.T) {
	usePassword := func(v *model.RequestVersion) { v.Body.JSON = `{"pw":"{{secret.password}}"}` }
	tests := []struct {
		name    string
		env     string
		secrets []flowi.SecretInfo // the vault's answer
		edit    func(v *model.RequestVersion)
		want    []bridge.MissingVar
	}{
		{name: "all_defined", env: "staging", edit: func(*model.RequestVersion) {}, want: []bridge.MissingVar{}},
		{
			name: "declared_secret_without_a_value_is_missing", env: "staging", edit: usePassword,
			want: []bridge.MissingVar{{Expr: "secret.password", Name: "password", Secret: true}},
		},
		{
			name: "stored_secret_is_defined", env: "staging", edit: usePassword,
			secrets: []flowi.SecretInfo{{Environment: "staging", Name: "password", Set: true}}, want: []bridge.MissingVar{},
		},
		{
			name: "overridden_secret_is_defined", env: "staging", edit: usePassword,
			secrets: []flowi.SecretInfo{{Environment: "staging", Name: "password", Override: true}}, want: []bridge.MissingVar{},
		},
		{
			name: "env_and_secret_missing_in_empty_environment", env: "local",
			edit: func(v *model.RequestVersion) {
				v.Body.JSON = `{"pw":"{{secret.password}}","again":"{{env.base_url}}"}`
			},
			want: []bridge.MissingVar{{Expr: "env.base_url", Name: "base_url"}, {Expr: "secret.password", Name: "password", Secret: true}},
		},
		{
			name: "own_variables_and_generators_count_as_defined", env: "staging",
			edit: func(v *model.RequestVersion) {
				v.Variables = []model.KeyValue{{Key: "email", Value: "a@b.c"}}
				v.Headers = []model.KeyValue{{Key: "X-Mail", Value: "{{var.email}} {{email}} {{$uuid-v4}} {{token}} {{$nope}}"}}
			},
			want: []bridge.MissingVar{{Expr: "token", Name: "token"}, {Expr: "$nope"}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, v, _, app, b := openLoginWith(t)
			b.SecretList = tt.secrets
			app.Workspace().SelectEnvironment(tt.env)
			next := v.Current
			tt.edit(&next)
			reqs.Edit(v.Node, next)

			got := reqs.Missing(v.Node)

			if got.Environment != tt.env || !slices.Equal(got.Vars, tt.want) {
				t.Fatalf("got %+v, want %+v in %q", got, tt.want, tt.env)
			}
		})
	}
}

func TestWorkspaceService_EnvironmentOffers_and_ImportEnvironments_should_copy_what_the_workspace_lacks(t *testing.T) {
	c := vmtest.SampleCollection() // the workspace has staging and local
	shipped := []model.Environment{
		{Meta: model.Meta{Name: "staging"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://other"}}},
		{Meta: model.Meta{Name: "qa"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://qa"}, {Name: "password", Secret: true}}},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, CollEnvs: map[model.ID][]model.Environment{"C1": shipped}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	ws := app.Workspace()

	offers := ws.EnvironmentOffers()
	added, err := ws.ImportEnvironments("C1")

	if len(offers) != 1 || offers[0].Collection != "C1" || !slices.Equal(offers[0].Environments, []string{"qa"}) {
		t.Fatalf("offers %+v", offers)
	}
	if err != nil || !slices.Equal(added, []string{"qa"}) {
		t.Fatalf("added %v, err %v", added, err)
	}
	if len(b.SavedEnvs) != 1 || b.SavedEnvs[0].File != "/d/qa.yaml" || !slices.Equal(b.SavedEnvs[0].Vars, shipped[1].Vars) {
		t.Fatalf("saved %+v", b.SavedEnvs)
	}
}

func TestEnvironmentService_Unset_should_list_env_and_secret_names_the_requests_use(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests[2].Versions[0].Headers = []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.token}} {{email}}"}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	envs, _ := findNode(app.Workspace().Tree().Roots, "environments")
	var local bridge.TreeNode
	for _, n := range envs.Children {
		if n.Label == "local" {
			local = n
		}
	}
	if _, err := app.Environments().Open(local.ID); err != nil {
		t.Fatal(err)
	}

	got := app.Environments().Unset(local.ID)

	want := []bridge.MissingVar{{Expr: "env.base_url", Name: "base_url"}, {Expr: "secret.token", Name: "token", Secret: true}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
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

func TestApp_KeepFlowEdits_Given_an_edited_flow_When_it_is_opened_again_Then_the_edit_is_back_as_unsaved(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "log"}, {ID: "b", Type: "log"},
	}}}
	back := &vmtest.Backend{Cols: []model.Collection{c}}
	first := bridge.NewApp(back, bridge.NewInlineActor(), (&published{}).emit)
	first.Start(t.Context())
	flow, _ := findNode(first.Workspace().Tree().Roots, "flow")
	v, _ := first.Flows().Open(flow.ID)
	first.Flows().AddStep(v.Node, "log", 0, 0, 0, false)
	edited := c.Flows[0]
	edited.Nodes = append(slices.Clone(edited.Nodes), model.Node{ID: "c", Type: "log"})
	back.ParsedFlow = &edited

	err := first.KeepFlowEdits()
	pub := &published{}
	second := bridge.NewApp(back, bridge.NewInlineActor(), pub.emit)
	second.Start(t.Context())
	if _, err := second.Flows().Open(flow.ID); err != nil {
		t.Fatal(err)
	}

	if err != nil || !back.Called("KeepFlowEdits F1") || !back.Called("KeptFlowEdits F1") {
		t.Fatalf("err %v calls %v", err, back.CallLog())
	}
	if got := lastView(pub); !got.Dirty {
		t.Fatal("the kept edit did not come back as an unsaved change")
	}
}

func TestWelcomeService_Given_a_changelog_Then_whats_new_is_its_newest_release(t *testing.T) {
	c := vmtest.SampleCollection()
	log := "# Changelog\n\n## [1.2.0] - 2026-10-01\n\n### Features\n\n- **flows:** a canvas\n"
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithChangelog(log))

	v := app.Welcome().State()

	if !strings.Contains(v.WhatsNew, "a canvas") {
		t.Fatalf("what's new %q", v.WhatsNew)
	}
}

func TestSystemService_ExpressionVocabulary_should_offer_names_for_the_context(t *testing.T) {
	// Arrange
	app, _ := fixture(t)

	// Act
	got := app.System().ExpressionVocabulary("message.check")

	// Assert
	found := false
	for _, it := range got {
		found = found || it.Insert == "all_messages"
	}
	if !found {
		t.Errorf("all_messages is not offered for a message check: %v", got)
	}
}

func TestRequestService_ExpressionNames_should_offer_the_body_fields_the_request_is_known_to_return(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	b.FieldList = []flowi.Completion{{Text: "body.data.id", Detail: "from schema"}}

	got := reqs.ExpressionNames(v.Node)

	found := false
	for _, it := range got {
		found = found || (it.Insert == "body.data.id" && it.Detail == "from schema")
	}
	if !found {
		t.Errorf("body.data.id is not offered: %v", got)
	}
}

func TestRequestService_SaveBody_should_write_the_response_body_where_the_dialog_says_and_do_nothing_on_cancel(t *testing.T) {
	reqs, v, _, app, _ := openLoginWith(t)
	reqs.Send(v.Node, "")
	target := filepath.Join(t.TempDir(), "out.json")
	var offered string
	answer := target
	app.SetPickers(bridge.Pickers{Save: func(_, name string) (string, error) { offered = name; return answer, nil }})

	saved, err := reqs.SaveBody(v.Node)
	answer = ""
	cancelled, cancelErr := reqs.SaveBody(v.Node)

	data, readErr := os.ReadFile(target)
	if err != nil || saved != target || readErr != nil || !strings.Contains(string(data), `"ok": true`) {
		t.Fatalf("saved %q err %v, file %q (%v)", saved, err, data, readErr)
	}
	if offered == "" || cancelled != "" || cancelErr != nil {
		t.Fatalf("offered %q, cancelled %q err %v", offered, cancelled, cancelErr)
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

func paramOf(v bridge.FlowView, name string) string {
	for _, p := range v.Form.Step.Params {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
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

func lastViewOr(pub *published, v bridge.FlowView) bridge.FlowView {
	if got, ok := pub.last["flow"].(bridge.FlowView); ok {
		return got
	}
	return v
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

func TestRequestService_SetOutcomes_should_keep_the_list_as_written_and_an_empty_one_means_the_defaults(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	rows := []model.Outcome{{Name: "success"}, {Name: "failure", Disabled: true}, {Name: "not-found", When: "response.status == 404"}}

	reqs.SetOutcomes(v.Node, rows)
	written := pub.last["request"].(bridge.RequestView).Current.Outcomes
	reqs.SetOutcomes(v.Node, []model.Outcome{})
	reset := pub.last["request"].(bridge.RequestView).Current.Outcomes

	if len(written) != 3 || !written[1].Disabled || written[2].Name != "not-found" {
		t.Errorf("written %+v", written)
	}
	if len(reset) != 0 {
		t.Errorf("an empty list is the defaults, got %#v", reset)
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

func TestSessionService_ShowWelcome_should_be_true_only_the_first_time(t *testing.T) {
	b := &vmtest.Backend{Session: t.TempDir()}
	first := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Session().ShowWelcome()
	second := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Session().ShowWelcome() // the next launch

	if !first || second {
		t.Fatalf("first %v, second %v", first, second)
	}
}

// The response judged the checks the request had when it was sent. One added or edited afterwards has not been
// checked, so the window must not show it as passed.
func TestRequestService_Send_should_say_which_checks_the_response_judged(t *testing.T) {
	reqs, v, _, _ := openLogin(t)
	reqs.SetAssert(v.Node, []string{"status == 200"})

	reqs.Send(v.Node, "")
	reqs.SetAssert(v.Node, []string{"status == 200", "body.ok == true"})
	got, _ := reqs.Open(v.Node) // an update does not repeat a response the window was sent

	if got.Response == nil || len(got.Response.Checks) != 1 || got.Response.Checks[0] != "status == 200" {
		t.Fatalf("checks judged %+v", got.Response)
	}
}

// Before: the window had no way to say what status a request expects, so a negative test needed its hook edited.
func TestRequestService_SetExpect_should_save_a_status_and_refuse_text_that_is_not_one(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	bad := reqs.SetExpect(v.Node, "unauthorized")
	afterBad := pub.last["request"]
	ok := reqs.SetExpect(v.Node, " 4xx ")
	got := pub.last["request"].(bridge.RequestView)

	if bad == "" || ok != "" {
		t.Fatalf("bad %q, ok %q", bad, ok)
	}
	if got.Current.Expect != "4xx" {
		t.Fatalf("expect %q (after the refused text: %v)", got.Current.Expect, afterBad != nil)
	}
	reqs.SetExpect(v.Node, "")
	if again := pub.last["request"].(bridge.RequestView); again.Current.Expect != "" {
		t.Fatalf("not cleared: %q", again.Current.Expect)
	}
}

// Before: the Extract tab never said whether a path matched; the user found out in a later step. The response says
// what each extraction the send tried took, and an extraction added afterwards is not yet listed.
func TestRequestService_Send_should_say_what_each_extraction_took_or_that_it_matched_nothing(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	b.NextSend.Result.Record.Outputs = map[string]any{"token": "abc"}
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "token", From: "body", Path: "$.token"}, {Name: "id", From: "body", Path: "$.id"}})

	reqs.Send(v.Node, "")
	reqs.SetExtract(v.Node, []model.Extraction{{Name: "token", From: "body", Path: "$.token"}, {Name: "id", From: "body", Path: "$.id"}, {Name: "later", From: "status"}})
	got, _ := reqs.Open(v.Node) // an update does not repeat a response the window was sent

	want := []bridge.ExtractedView{{Name: "token", Value: "abc", Found: true}, {Name: "id"}}
	if got.Response == nil || !slices.Equal(got.Response.Extracted, want) {
		t.Fatalf("extracted %+v", got.Response)
	}
}

func TestWorkspaceService_ImportEnvironments_should_keep_colour_base_and_kinds(t *testing.T) {
	// Before: only names, values and the secret flag were copied: a shipped prod lost its colour, its base and its numbers.
	c := vmtest.SampleCollection()
	shipped := []model.Environment{
		// The child is listed first: it must still be written after its base.
		{Meta: model.Meta{Name: "prod"}, Colour: "red", Extends: "base", Vars: []model.EnvVar{{Name: "retries", Value: "3", Kind: model.VarNumber}}},
		{Meta: model.Meta{Name: "base"}, Vars: []model.EnvVar{{Name: "host", Value: "h"}}},
		{Meta: model.Meta{Name: "orphan"}, Extends: "missing"},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, CollEnvs: map[model.ID][]model.Environment{"C1": shipped}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	added, err := app.Workspace().ImportEnvironments("C1")

	if err != nil || !slices.Equal(added, []string{"base", "orphan", "prod"}) {
		t.Fatalf("added %v, err %v", added, err)
	}
	got := map[string]model.Environment{}
	for _, e := range b.SavedEnvs {
		got[e.Name] = e
	}
	if got["prod"].Colour != "red" || got["prod"].Extends != "base" || got["prod"].Vars[0].Kind != model.VarNumber {
		t.Fatalf("prod %+v", got["prod"])
	}
	if got["orphan"].Extends != "" {
		t.Fatalf("orphan keeps a base that does not exist: %+v", got["orphan"])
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

func TestRequestService_Send_Given_other_kinds_of_response_Then_the_view_says_the_kind_and_carries_what_the_viewer_draws(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n"))
	tests := []struct {
		name string
		body engine.Body
		kind string
		has  func(bridge.ResponseView) bool
	}{
		{"a picture", engine.Body{Base64: png, ContentType: "image/png", Size: 6}, "image", func(r bridge.ResponseView) bool { return r.BodyImage == "data:image/png;base64,"+png }},
		{"a page", engine.Body{Text: "<h1>Hi</h1>", ContentType: "text/html; charset=utf-8", Size: 11}, "html", func(r bridge.ResponseView) bool { return r.BodyHTML == "<h1>Hi</h1>" }},
		{"a pdf", engine.Body{Base64: png, ContentType: "application/pdf", Size: 6}, "pdf", func(r bridge.ResponseView) bool { return r.BodyHex != "" && r.BodyImage == "" }},
		{"binary", engine.Body{Base64: png, ContentType: "application/octet-stream", Size: 6}, "binary", func(r bridge.ResponseView) bool { return strings.HasPrefix(r.BodyHex, "00000000  89 50 4e 47") }},
		{"plain text", engine.Body{Text: "hi", ContentType: "text/plain", Size: 2}, "text", func(r bridge.ResponseView) bool { return r.BodyHex == "" && r.BodyHTML == "" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reqs, v, pub, b := openLogin(t)
			b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Body: tt.body}}}

			// Act
			reqs.Send(v.Node, "")
			got := pub.last["request"].(bridge.RequestView).Response

			// Assert
			// Before: the view had no kind or content type for the body, so all of these were drawn as text.
			if got.BodyKind != tt.kind || got.ContentType != tt.body.ContentType || !tt.has(*got) {
				t.Fatalf("kind %q type %q response %+v", got.BodyKind, got.ContentType, got)
			}
		})
	}
}

func TestRequestService_ExampleTaken_Given_a_name_that_is_taken_When_asked_Then_the_screen_is_told(t *testing.T) {
	// Before: pinning replaced an example of the same name without a word.
	reqs, v, _, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.TakenExamples = map[string]bool{"success": true}

	taken, err := reqs.ExampleTaken(v.Node, "", "", "success")
	free, errFree := reqs.ExampleTaken(v.Node, "", "", "other")

	if err != nil || errFree != nil {
		t.Fatalf("errors %v %v", err, errFree)
	}
	if !taken || free {
		t.Fatalf("taken %t, free %t", taken, free)
	}
}

func TestRequestService_ExampleTaken_Given_nothing_sent_When_asked_Then_it_says_to_send_first(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	_, err := reqs.ExampleTaken(v.Node, "", "", "x")

	if err == nil {
		t.Fatal("no error for a request that was never sent")
	}
}

// Before: a chip showed only whether its name was defined; the value and the place to set it were in another screen.
func TestRequestService_VariableHint_should_give_the_value_and_for_an_unset_name_the_row_a_click_adds(t *testing.T) {
	reqs, _, _, _ := openLogin(t)

	known := reqs.VariableHint("env.base_url")
	unset := reqs.VariableHint("env.nope")
	secret := reqs.VariableHint("secret.nope")
	generator := reqs.VariableHint("$nope")

	if !known.Known || !strings.HasPrefix(known.Text, "base_url → ") || known.Name != "" {
		t.Errorf("known %+v", known)
	}
	if unset.Known || unset.Name != "nope" || unset.Secret || unset.Environment == "" {
		t.Errorf("unset %+v", unset)
	}
	if secret.Known || secret.Name != "nope" || !secret.Secret {
		t.Errorf("secret %+v", secret)
	}
	if generator.Known || generator.Name != "" || generator.Environment != "" {
		t.Errorf("generator %+v", generator)
	}
}

// Before: saving a schedule from the window rebuilt it from the form and dropped any alert address set elsewhere.
func TestSchedulesService_Save_should_keep_the_alert_addresses_and_show_them_again(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()

	problem := svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "@daily", OnFailure: " env:SLACK_HOOK ", OnSuccess: "https://hooks.example/ok"})
	v := svc.State()

	if problem != "" || v.Schedules[0].OnFailure != "env:SLACK_HOOK" || v.Schedules[0].OnSuccess != "https://hooks.example/ok" {
		t.Fatalf("problem %q, schedules %+v", problem, v.Schedules)
	}
}

// Before: the window inferred a passing check from the absence of an error note; the engine now says each result.
func TestRequestService_should_carry_what_the_send_said_about_each_check(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.Mu.Lock()
	b.NextSend.Result.Checks = []engine.CheckEval{{Line: "status == 200", Verdict: engine.CheckPassed}, {Line: "status == 201", Verdict: engine.CheckFailed, Note: "status = 200"}}
	b.Mu.Unlock()

	reqs.Send(v.Node, "")

	got := pub.last["request"].(bridge.RequestView).Response.CheckResults
	if len(got) != 2 || got[0].Verdict != "passed" || got[1].Verdict != "failed" || got[1].Note != "status = 200" {
		t.Fatalf("%+v", got)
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
