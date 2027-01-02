// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// runShop is a collection with a sign-in that keeps a token, a request that reads it, and a charge; a protected
// environment and a plain one.
func runShop(t *testing.T) (*bridge.App, *vmtest.Backend, *published) {
	t.Helper()
	v := func(method, url string, extract ...model.Extraction) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Method: method, URL: url, Extract: extract}}
	}
	c := vmtest.SampleCollection()
	c.Requests = []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "Create"}, Path: "orders/create", File: "/c/requests/orders/create.req.yaml",
			Versions: v("POST", "{{env.base_url}}/orders", model.Extraction{Name: "order_id", From: "body", Path: "$.id", Keep: model.KeepCollection})},
		{Meta: model.Meta{ID: "R2", Name: "Get"}, Path: "orders/get", File: "/c/requests/orders/get.req.yaml", Versions: v("GET", "{{env.base_url}}/orders/{{order_id}}")},
		{Meta: model.Meta{ID: "R3", Name: "Pay"}, Path: "pay/charge", File: "/c/requests/pay/charge.req.yaml", Versions: v("POST", "{{env.base_url}}/charge")},
	}
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Checkout"}, Path: "checkout", File: "/c/flows/checkout.arazzo.yaml", Nodes: []model.Node{
		{ID: "make", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}},
		{ID: "pay", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R3"}}},
	}}}
	c.Environments = []model.Environment{{Meta: model.Meta{Name: "prod"}, File: "/e/prod.yaml", Protected: true}, {Meta: model.Meta{Name: "staging"}, File: "/e/staging.yaml"}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, b, pub
}

func passedRun(nodes ...string) *vmtest.Running {
	var ev []engine.Event
	for _, n := range nodes {
		ev = append(ev, engine.NodeStarted{Path: n, Node: n, Type: "request"}, engine.NodeFinished{Path: n, Node: n, Type: "request", Status: engine.StatusPassed, Duration: 5 * time.Millisecond})
	}
	ev = append(ev, engine.RunFinished{Status: engine.StatusPassed, Duration: 20 * time.Millisecond})
	return &vmtest.Running{EventList: ev, Result: engine.RunResult{Status: engine.StatusPassed}}
}

func downRun() *vmtest.Running {
	down := diag.Diagnostic{Code: diag.CodeHTTPFailed, Severity: diag.SeverityError, Args: map[string]string{"detail": `Get "https://pay.shop.example/charge": dial tcp: i/o timeout`}}
	return &vmtest.Running{
		EventList: []engine.Event{
			engine.NodeStarted{Node: "create"}, engine.NodeFinished{Node: "create", Status: engine.StatusPassed},
			engine.NodeStarted{Node: "get"}, engine.NodeFinished{Node: "get", Status: engine.StatusPassed},
			engine.NodeStarted{Node: "charge"}, engine.NodeFinished{Node: "charge", Status: engine.StatusError, Diags: diag.List{down}},
			engine.RunFinished{Status: engine.StatusFailed},
		},
		Result: engine.RunResult{Status: engine.StatusFailed},
	}
}

// ended waits for the run that was just started and answers with the window as it then is.
func ended(app *bridge.App) func(bridge.RunWindow, error) (bridge.RunWindow, error) {
	return func(started bridge.RunWindow, err error) (bridge.RunWindow, error) {
		if err != nil {
			return started, err
		}
		app.Run().WaitRun()
		return app.Run().View()
	}
}

func rowIDs(v bridge.RunWindow) []string {
	var ids []string
	for _, g := range v.Groups {
		for _, r := range g.Steps {
			ids = append(ids, r.ID)
		}
	}
	return ids
}

// Before: there was no Run window, and a folder or a collection could not be run as a whole.
func TestRunner_Open_Given_a_collection_Then_the_requests_are_grouped_by_folder_and_all_ticked(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)

	// Act
	v, err := app.Run().Open("c:C1", "")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if v.Scope != "collection" || v.Phase != "setup" || v.Method != "here" || v.Ticked != 3 || len(v.Groups) != 2 || v.Groups[0].Name != "orders" || v.Groups[1].Name != "pay" {
		t.Fatalf("view %+v", v)
	}
	if v.Action.Kind != "start" || !v.Action.Enabled || !strings.Contains(v.Summary, "3 steps") {
		t.Errorf("action %+v summary %q", v.Action, v.Summary)
	}
}

// Before: a step that needs a value set by a later step failed in the middle of the run.
func TestRunner_Fix_Given_a_step_before_the_one_that_sets_its_value_Then_the_window_warns_and_the_fix_puts_it_right(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)
	_, _ = app.Run().Open("c:C1", "")
	v, _ := app.Run().Move("orders/get", "orders/create")

	// Act
	fixed, err := app.Run().Fix(v.Warnings[0].Step)

	// Assert
	if len(v.Warnings) != 1 || !strings.Contains(v.Warnings[0].Text, "sets later") || !strings.HasPrefix(v.Warnings[0].Fix, "Move") {
		t.Fatalf("warnings %+v", v.Warnings)
	}
	if err != nil || len(fixed.Warnings) != 0 || rowIDs(fixed)[0] != "orders/create" {
		t.Errorf("after the fix %v %v", rowIDs(fixed), fixed.Warnings)
	}
}

// Before: nothing sent a chosen list of requests, in an order chosen, as one run.
func TestRunner_Start_Given_a_list_Then_it_runs_as_a_try_in_the_chosen_environment_and_each_step_has_a_result(t *testing.T) {
	// Arrange
	app, b, pub := runShop(t)
	b.NextRun = passedRun("create", "get", "charge")
	_, _ = app.Run().Open("c:C1", "")
	_, _ = app.Run().SetEnv("staging")
	_, _ = app.Run().SetFail("go")

	// Act
	v, err := ended(app)(app.Run().Start(false))

	// Assert
	if err != nil || v.Phase != "finished" || v.Result == nil || v.Result.Status != "passed" || v.Result.Passed != 3 || v.Action.Kind != "rerun" {
		t.Fatalf("view %+v err %v", v.Result, err)
	}
	if b.LastTryOptions.Env != "staging" || len(b.LastTryDraft.Nodes) != 3 || b.LastTryDraft.Nodes[0].OnError != "continue" {
		t.Errorf("options %+v draft %+v", b.LastTryOptions, b.LastTryDraft.Nodes)
	}
	if pub.last["runner"] == nil {
		t.Error("no runner event was published")
	}
	if first := v.Groups[0].Steps[0]; first.Result == nil || first.Result.State != "passed" {
		t.Errorf("first row %+v", first)
	}
}

// Before: a run in an environment that asks first could start without the question.
func TestRunner_Start_Given_a_protected_environment_and_a_step_that_changes_data_Then_it_is_refused_until_confirmed(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "create", Request: "orders/create", What: "POST"}}
	b.NextRun = passedRun("create", "get", "charge")
	_, _ = app.Run().Open("c:C1", "")
	_, _ = app.Run().SetEnv("prod")

	// Act
	refused, err := ended(app)(app.Run().Start(false))
	lines, _ := app.Run().Writes()
	ran, _ := ended(app)(app.Run().Start(true))

	// Assert
	if err != nil || refused.Phase != "setup" || !strings.Contains(refused.Notice, "prod asks before steps that change data") {
		t.Fatalf("refused %+v err %v", refused.Notice, err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "create") || ran.Phase != "finished" {
		t.Errorf("lines %v phase %s", lines, ran.Phase)
	}
}

// Before: a run that failed with a server that did not answer could only be run again the same way.
func TestRunner_Start_Given_a_server_that_did_not_answer_Then_a_run_against_saved_answers_is_offered_with_the_reason_and_runs_through_the_replayer(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.NextRun = downRun()
	_, _ = app.Run().Open("c:C1", "")
	failed, _ := ended(app)(app.Run().Start(false))
	b.NextRun = passedRun("create", "get", "charge")

	// Act
	again, err := ended(app)(app.Run().StartAgainstSaved([]string{failed.Offer.Host}, false))

	// Assert
	if failed.Offer == nil || failed.Offer.Host != "pay.shop.example" || !strings.Contains(failed.Offer.Reason, "did not answer") {
		t.Fatalf("offer %+v", failed.Offer)
	}
	if err != nil || again.Offer != nil || again.Result.Status != "passed" || len(again.Result.Saved) != 1 {
		t.Errorf("again %+v err %v", again.Result, err)
	}
	if len(b.ServedWith) != 1 || b.LastTryOptions.Transport == nil {
		t.Errorf("served %d, transport %v", len(b.ServedWith), b.LastTryOptions.Transport)
	}
}

// Before: a run could not be kept, so the work of choosing and ordering the steps was lost with the window.
func TestRunner_SaveAsFlow_Given_a_run_Then_the_flow_is_written_with_the_order_and_a_second_save_is_refused(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	_, _ = app.Run().Open("c:C1", "")
	_, _ = app.Run().Toggle("pay/charge")

	// Act
	kept, err := app.Run().SaveAsFlow("Orders smoke")
	again, _ := app.Run().SaveAsFlow("Another")

	// Assert
	if err != nil || !kept.Kept.Saved || kept.Kept.Path != "orders-smoke" || kept.Info == "" {
		t.Fatalf("kept %+v err %v", kept.Kept, err)
	}
	if len(b.SavedFlows) != 1 || len(b.SavedFlows[0].Nodes) != 2 || b.SavedFlows[0].Nodes[0].Group != "orders" {
		t.Errorf("saved %+v", b.SavedFlows)
	}
	if !strings.Contains(again.Notice, "kept as a flow already") {
		t.Errorf("second save: %q", again.Notice)
	}
}

// Before: a schedule could only be made from a flow that already existed, after leaving the run.
func TestRunner_ScheduleIt_Given_a_run_that_is_not_kept_Then_it_asks_to_keep_it_and_once_kept_the_schedule_is_added(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	_, _ = app.Run().Open("c:C1", "schedule")
	_, _ = app.Run().SetEnv("staging")

	// Act
	refused, _ := app.Run().ScheduleIt()
	_, _ = app.Run().SaveAsFlow("Orders smoke")
	_, _ = app.Run().SetSchedule("Orders daily", "weekdays", "08:15", nil)
	done, err := app.Run().ScheduleIt()

	// Assert
	if !strings.Contains(refused.Notice, "keep it as a flow first") || refused.Action.Enabled {
		t.Fatalf("refused %q enabled %v", refused.Notice, refused.Action.Enabled)
	}
	if err != nil || len(b.ScheduleList) != 1 {
		t.Fatalf("done %q err %v schedules %v", done.Notice, err, b.ScheduleList)
	}
	if s := b.ScheduleList[0]; s.Name != "Orders daily" || s.Flow != "orders-smoke" || s.Cron != "15 8 * * 1-5" || s.Env != "staging" || s.Collection != "Shop" {
		t.Errorf("schedule %+v", s)
	}
	// Before: a saved schedule said nothing about schedules being off.
	if !strings.Contains(done.Info, "Scheduled") || !strings.Contains(done.Info, "Schedules are off") {
		t.Errorf("info %q", done.Info)
	}
}

// Before: Run… on a flow ran the saved flow as it was, with no way to leave a step out for one run.
func TestRunner_Start_Given_a_flow_Then_it_runs_as_that_flow_with_the_unticked_step_left_out(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.NextRun = passedRun("make", "pay")
	v, err := app.Run().Open("f:C1:F1", "")
	_, _ = app.Run().Toggle("pay")

	// Act
	ran, _ := ended(app)(app.Run().Start(false))

	// Assert
	if err != nil || v.Scope != "flow" || !v.Kept.Own || v.Kept.Path != "checkout" {
		t.Fatalf("view %+v err %v", v.Kept, err)
	}
	if ran.Phase != "finished" || b.LastRunOptions.Draft == nil || !b.LastRunOptions.Draft.Nodes[1].Skipped || b.LastRunOptions.Draft.Nodes[0].Skipped {
		t.Errorf("phase %s options %+v", ran.Phase, b.LastRunOptions)
	}
}

// Before: nothing ended a run from the window.
func TestRunner_Cancel_Given_the_window_is_closed_while_a_run_goes_Then_the_run_is_cancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		app, b, _ := runShop(t)
		hold := make(chan struct{})
		b.NextRun = &vmtest.Running{Hold: hold, Result: engine.RunResult{Status: engine.StatusCancelled}}
		_, _ = app.Run().Open("c:C1", "")
		_, _ = app.Run().Start(false)
		tried := func() context.Context {
			b.Mu.Lock()
			defer b.Mu.Unlock()
			return b.LastTryContext
		}
		synctest.Wait() // the run goroutine has reached its backend call
		if tried() == nil {
			t.Fatal("the run never reached the backend")
		}

		// Act
		app.Run().Cancel()
		<-tried().Done()
		close(hold)
		app.Run().WaitRun()
		v, _ := app.Run().View()

		// Assert
		if v.Result == nil || v.Result.Status != "cancelled" {
			t.Fatalf("result %+v", v.Result)
		}
	})
}

// Before: a window that was not open answered with a Go error string.
func TestRunner_Toggle_Given_no_window_is_open_Then_it_says_so_in_plain_words(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)

	// Act
	_, err := app.Run().Toggle("orders/get")

	// Assert
	if err == nil || err.Error() != "the Run window is not open" {
		t.Fatalf("err = %v", err)
	}
}

// Before: only a flow had a Run entry, so a folder or one request could not be run from its row.
func TestRunner_Open_Given_a_request_row_and_a_folder_row_Then_the_window_lists_that_request_and_that_folder(t *testing.T) {
	// Arrange
	app, _, _ := runShop(t)
	folder := ""
	var find func(n []bridge.TreeNode)
	find = func(n []bridge.TreeNode) {
		for _, x := range n {
			if x.Kind == "folder" && x.Label == "orders" && x.Tree == "requests" {
				folder = x.ID
			}
			find(x.Children)
		}
	}
	find(app.Workspace().Tree().Roots)

	// Act
	req, reqErr := app.Run().Open("r:C1:R2", "cli")
	fol, folErr := app.Run().Open(folder, "")

	// Assert
	if reqErr != nil || req.Scope != "request" || req.Total != 1 || req.Method != "cli" || len(req.Groups) != 1 || req.Groups[0].Steps[0].ID != "orders/get" {
		t.Fatalf("request window %+v err %v", req.Groups, reqErr)
	}
	if folder == "" || folErr != nil || fol.Scope != "folder" || fol.Total != 2 {
		t.Fatalf("folder %q window %+v err %v", folder, fol.Groups, folErr)
	}
}

// Before: an update that came within 33 ms of the last one was dropped, so while a slow step ran the window still showed
// the step before it as unfinished.
func TestRunner_Start_Given_steps_that_end_in_quick_succession_before_a_slow_one_Then_the_window_still_hears_of_them(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Arrange
		app, b, pub := runShop(t)
		hold := make(chan struct{})
		b.NextRun = &vmtest.Running{Hold: hold, Result: engine.RunResult{Status: engine.StatusPassed}, EventList: []engine.Event{
			engine.NodeStarted{Node: "create"}, engine.NodeFinished{Node: "create", Status: engine.StatusPassed},
			engine.NodeStarted{Node: "get"},
		}}
		_, _ = app.Run().Open("c:C1", "")

		// Act
		_, _ = app.Run().Start(false)

		// Assert
		states := func() string {
			pub.mu.Lock()
			defer pub.mu.Unlock()
			v, _ := pub.last["runner"].(bridge.RunWindow)
			var out []string
			for _, g := range v.Groups {
				for _, r := range g.Steps {
					if r.Result != nil {
						out = append(out, r.ID+" "+r.Result.State)
					}
				}
			}
			return strings.Join(out, ", ")
		}
		want := "orders/create passed, orders/get running"
		time.Sleep(time.Second) // fake time: lets the update throttle fire
		synctest.Wait()
		if got := states(); got != want {
			t.Errorf("while the run goes the window shows %q, want %q", got, want)
		}
		if _, err := app.Run().Open("c:C1", ""); err == nil {
			t.Error("opening another run while one goes should be refused, not cancel it")
		}
		close(hold)
		app.Run().WaitRun()
	})
}

// Before: a list run several times showed only the last time round of each step, and nothing of what a step sent.
func TestRunner_Sequence_Given_a_list_run_three_times_Then_the_calls_come_in_the_order_they_happened_and_each_can_be_opened(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	rec := func(status int) engine.Record {
		return engine.Record{Status: status, Request: engine.SentRequest{Method: "POST", URL: "https://shop.example/orders"}}
	}
	var ev []engine.Event
	for i, status := range []int{201, 500, 201} {
		lane, path := fmt.Sprintf("[%d]", i), fmt.Sprintf("create[%d]", i)
		fin := engine.NodeFinished{Node: "create", Path: path, Lane: lane, Status: engine.StatusPassed, Duration: 5 * time.Millisecond}
		if status == 500 {
			fin.Status = engine.StatusFailed
		}
		ev = append(ev, engine.NodeStarted{Node: "create", Path: path, Lane: lane}, engine.RecordCaptured{Node: "create", Path: path, Record: rec(status)}, fin)
	}
	ev = append(ev, engine.RunFinished{Status: engine.StatusFailed})
	b.NextRun = &vmtest.Running{EventList: ev, Result: engine.RunResult{Status: engine.StatusFailed}}
	_, _ = app.Run().Open("c:C1", "")
	_, _ = app.Run().SetIterations(3)

	// Act
	v, err := ended(app)(app.Run().Start(false))
	seq, callsErr := app.Run().Sequence(0)
	later, _ := app.Run().Sequence(2)
	second, secondErr := app.Run().Call("orders/create", 1)
	_, outOfRange := app.Run().Call("orders/create", 3)
	_, noStep := app.Run().Call("orders/none", 0)

	// Assert
	if err != nil || callsErr != nil || secondErr != nil {
		t.Fatalf("%v %v %v", err, callsErr, secondErr)
	}
	if row := v.Groups[0].Steps[0]; row.Result == nil || row.Result.Calls != 3 {
		t.Errorf("the row says how many times it ran: %+v", row.Result)
	}
	calls := seq.Rows
	if len(calls) != 3 || seq.Total != 3 || calls[0].Round != "Time 1 of 3" || calls[2].Round != "Time 3 of 3" || calls[1].State != "failed" || calls[0].State != "passed" || !calls[1].Sent {
		t.Fatalf("sequence %+v", seq)
	}
	if calls[1].Code != "500" || calls[1].Step != "orders/create" || calls[1].Name == "" || calls[1].Index != 1 {
		t.Errorf("second %+v", calls[1])
	}
	if len(later.Rows) != 1 || later.Rows[0].Seq != 2 || seq.Run != 1 || v.RunNo != 1 {
		t.Errorf("from 2: %+v run %d/%d", later, seq.Run, v.RunNo)
	}
	if second.Response == nil || second.Response.Code != "500" || second.Row.Label != "Time 2 of 3" {
		t.Errorf("second call %+v", second)
	}
	if outOfRange == nil || noStep == nil {
		t.Errorf("out of range %v, no such step %v", outOfRange, noStep)
	}
}
