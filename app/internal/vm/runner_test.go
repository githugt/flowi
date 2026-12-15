// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// shop is a collection with a sign-in that keeps a token for the collection, requests that read it, and a request that reads
// a value only the environment gives.
func shop() model.Collection {
	v := func(method, url string, extract ...model.Extraction) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Method: method, URL: url, Extract: extract}}
	}
	return model.Collection{
		Root:     "/c",
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}},
		Environments: []model.Environment{
			{Meta: model.Meta{Name: "staging"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://s"}}},
		},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "R-pay", Name: "Charge"}, Path: "pay/charge", File: "/c/requests/pay/charge.req.yaml", Versions: v("POST", "{{env.base_url}}/charge")},
			{Meta: model.Meta{ID: "R-get", Name: "Get order"}, Path: "orders/get", File: "/c/requests/orders/get.req.yaml", Versions: v("GET", "{{env.base_url}}/orders/{{order_id}}")},
			{Meta: model.Meta{ID: "R-create", Name: "Create order"}, Path: "orders/create", File: "/c/requests/orders/create.req.yaml",
				Versions: v("POST", "{{env.base_url}}/orders", model.Extraction{Name: "order_id", From: "body", Path: "$.id", Keep: model.KeepCollection})},
			{Meta: model.Meta{ID: "R-health", Name: "Health"}, Path: "health", File: "/c/requests/health.req.yaml", Versions: v("GET", "{{env.base_url}}/health")},
			{Meta: model.Meta{ID: "R-host", Name: "Host page"}, Path: "orders/host", File: "/c/requests/orders/host.req.yaml", Versions: v("GET", "{{env.base_url}}/{{base_url}}")},
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "F-1", Name: "Checkout"}, Path: "checkout", Nodes: []model.Node{
			{ID: "make", Type: "request", Group: "Set up", Request: &model.RequestCall{Request: model.Ref{ID: "R-create"}}},
			{ID: "pay", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R-pay"}}},
		}}},
	}
}

func runIDs(r *vm.Runner) []string {
	var out []string
	for _, s := range r.Steps() {
		out = append(out, s.ID)
	}
	return out
}

func mustRunner(t *testing.T, scope, ref string) *vm.Runner {
	t.Helper()
	r, err := vm.NewRunner(shop(), scope, ref)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNewRunner_Given_a_collection_Then_the_folders_come_first_as_in_the_tree_and_each_is_a_group(t *testing.T) {
	// Arrange
	// Act
	r := mustRunner(t, vm.RunCollection, "")

	// Assert
	want := []string{"orders/create", "orders/get", "orders/host", "pay/charge", "health"}
	if got := runIDs(r); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if g := r.Steps()[0].Group; g != "orders" {
		t.Errorf("group = %q", g)
	}
	if r.Ticked() != 5 {
		t.Errorf("ticked = %d: every request starts ticked", r.Ticked())
	}
}

func TestNewRunner_Given_a_folder_Then_only_its_requests_are_listed_and_a_subfolder_is_a_group_below_it(t *testing.T) {
	// Arrange
	c := shop()
	c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: "R-deep", Name: "Deep"}, Path: "orders/old/deep", File: "/c/requests/orders/old/deep.req.yaml", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/d"}}})

	// Act
	r, err := vm.NewRunner(c, vm.RunFolder, "orders")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got, want := runIDs(r), []string{"orders/old/deep", "orders/create", "orders/get", "orders/host"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if g := r.Steps()[1].Group; g != "" {
		t.Errorf("a request straight in the folder has no group, got %q", g)
	}
	if g := r.Steps()[0].Group; g != "old" {
		t.Errorf("subfolder group = %q", g)
	}
}

func TestNewRunner_Given_one_request_Then_it_is_a_list_of_one_that_can_be_run_many_times(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunRequest, "R-health")

	// Act
	r.SetIterations(3)
	f, err := r.Draft("x", false)

	// Assert
	if err != nil || len(f.Nodes) != 1 || f.Nodes[0].Type != "batch" || len(f.Nodes[0].Body) != 1 {
		t.Fatalf("flow %+v err %v", f.Nodes, err)
	}
	if times := f.Nodes[0].Params[0]; times.Key != "times" || times.Value != int64(3) {
		t.Errorf("times = %+v", times)
	}
}

func TestNewRunner_Given_an_unknown_request_Then_it_says_so_in_plain_words(t *testing.T) {
	// Arrange
	// Act
	_, err := vm.NewRunner(shop(), vm.RunRequest, "R-nope")

	// Assert
	if err == nil || !strings.Contains(err.Error(), "not in Shop") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunner_Warnings_Given_a_step_before_the_one_that_sets_its_value_Then_it_warns_and_fix_moves_the_setter_up(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders") // create, get, host: put get first
	r.Move("orders/get", "orders/create")

	// Act
	w := r.Warnings()
	r.Fix(w[0])

	// Assert
	if len(w) != 1 || w[0].Step != "orders/get" || w[0].Value != "order_id" || w[0].Setter != "orders/create" || !w[0].Later {
		t.Fatalf("warnings %+v", w)
	}
	if got := runIDs(r); got[0] != "orders/create" || got[1] != "orders/get" {
		t.Errorf("order after fix %v", got)
	}
	if len(r.Warnings()) != 0 {
		t.Errorf("still warns: %+v", r.Warnings())
	}
}

func TestRunner_Warnings_Given_the_setter_is_not_ticked_Then_it_warns_that_nothing_sets_it_and_fix_ticks_it(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders")
	r.Toggle("orders/create")

	// Act
	w := r.Warnings()
	r.Fix(w[0])

	// Assert
	if len(w) != 1 || w[0].Later {
		t.Fatalf("warnings %+v", w)
	}
	if r.Ticked() != 3 {
		t.Errorf("ticked = %d after the fix", r.Ticked())
	}
}

func TestRunner_Warnings_Given_the_value_comes_from_the_environment_Then_the_order_has_no_say_and_nothing_warns(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders")
	r.Move("orders/host", "orders/create") // host reads base_url, which staging gives

	// Act
	w := r.Warnings()

	// Assert
	for _, x := range w {
		if x.Value == "base_url" {
			t.Fatalf("warned about %+v", x)
		}
	}
}

func TestRunner_Move_Given_a_step_dragged_down_Then_it_lands_after_the_target_and_up_before_it(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders") // create, get, host

	// Act
	r.Move("orders/create", "orders/get")
	down := runIDs(r)
	r.Move("orders/host", "orders/get")
	up := runIDs(r)

	// Assert
	if !slices.Equal(down, []string{"orders/get", "orders/create", "orders/host"}) {
		t.Errorf("down %v", down)
	}
	if !slices.Equal(up, []string{"orders/host", "orders/get", "orders/create"}) {
		t.Errorf("up %v", up)
	}
}

func TestRunner_Reset_Given_a_list_changed_Then_it_is_as_it_was_opened(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders")
	before := runIDs(r)
	r.Move("orders/create", "orders/host")
	r.Toggle("orders/get")

	// Act
	r.Reset()

	// Assert
	if !slices.Equal(runIDs(r), before) || r.Ticked() != 3 {
		t.Fatalf("got %v ticked %d", runIDs(r), r.Ticked())
	}
}

func TestRunner_Draft_Given_settings_Then_each_step_carries_what_a_failure_does_its_retries_and_its_time_limit(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunCollection, "")
	r.Toggle("health")
	r.SetFail(vm.RunGoesOn)
	r.SetRetries(2)
	r.SetTimeout(7)

	// Act
	f, err := r.Draft("all", false)

	// Assert
	if err != nil || len(f.Nodes) != 4 {
		t.Fatalf("flow %+v err %v", f.Nodes, err)
	}
	for _, n := range f.Nodes {
		if n.OnError != "continue" || n.Retries != 2 || n.Timeout != 7*time.Second || n.Type != "request" || n.Request == nil {
			t.Errorf("node %+v", n)
		}
	}
	if f.Nodes[0].ID != "create" || f.Nodes[0].Group != "orders" || f.Nodes[0].Request.Request.ID != "R-create" {
		t.Errorf("first node %+v", f.Nodes[0])
	}
}

func TestRunner_Draft_Given_skip_the_rest_of_the_folder_Then_a_failure_jumps_to_the_first_step_of_the_next_folder(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunCollection, "") // orders: create get host | pay: charge | health
	r.SetFail(vm.RunSkipsFolder)

	// Act
	f, _ := r.Draft("all", false)

	// Assert
	by := map[string]string{}
	for _, n := range f.Nodes {
		by[n.ID] = n.OnError
	}
	if by["create"] != "goto:charge" || by["host"] != "goto:charge" || by["charge"] != "goto:health" || by["health"] != "" {
		t.Fatalf("on_error by step %v", by)
	}
}

func TestRunner_Draft_Given_a_wait_Then_a_delay_sits_between_steps_and_not_before_the_first(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFolder, "orders")
	r.SetWait(250)

	// Act
	f, _ := r.Draft("o", false)

	// Assert
	var types []string
	for _, n := range f.Nodes {
		types = append(types, string(n.Type))
	}
	if !slices.Equal(types, []string{"request", "delay", "request", "delay", "request"}) {
		t.Fatalf("types %v", types)
	}
	if d := f.Nodes[1].Params[0].Value; d != "250ms" {
		t.Errorf("delay %v", d)
	}
}

func TestRunner_Draft_Given_nothing_ticked_Then_it_says_to_tick_a_step(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunRequest, "R-health")
	r.Toggle("health")

	// Act
	_, err := r.Draft("x", false)

	// Assert
	if !errors.Is(err, vm.ErrNothingToRun) {
		t.Fatalf("err = %v", err)
	}
}

func TestRunner_Draft_Given_settings_out_of_range_Then_they_are_clamped(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunCollection, "")

	// Act
	r.SetIterations(0)
	r.SetRetries(99)
	r.SetWait(-5)
	r.SetFail("nonsense")

	// Assert
	if r.Iterations != 1 || r.Retries != 5 || r.Wait != 0 || r.Fail != vm.RunStops {
		t.Fatalf("%+v", r)
	}
}

func TestRunner_Flow_Given_a_flow_Then_its_steps_and_groups_load_and_an_unticked_step_is_left_out_of_the_run_only(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunFlow, "F-1")
	r.Toggle("pay")

	// Act
	f, err := r.Draft("Checkout", false)

	// Assert
	if err != nil || r.Title() != "Shop › Flows › checkout" {
		t.Fatalf("err %v title %q", err, r.Title())
	}
	if s := r.Steps(); s[0].Name != "Create order" || s[0].Group != "Set up" || s[0].Verb != "POST" {
		t.Errorf("steps %+v", s)
	}
	if f.Nodes[0].Skipped || !f.Nodes[1].Skipped || f.Nodes[1].ID != "pay" {
		t.Errorf("nodes %+v", f.Nodes)
	}
	if f.Nodes[0].OnError != "" {
		t.Errorf("a flow's own choice was changed: %q", f.Nodes[0].OnError)
	}
}

func TestRunner_CanMove_Given_a_flow_with_arrows_Then_its_steps_stay_where_they_are(t *testing.T) {
	// Arrange
	c := shop()
	c.Flows[0].Nodes[1].Needs = []string{"make"}
	r, _ := vm.NewRunner(c, vm.RunFlow, "F-1")

	// Act
	r.Move("pay", "make")

	// Assert
	if r.CanMove() || r.Steps()[0].ID != "make" {
		t.Fatalf("moved: %v", runIDs(r))
	}
}

func TestRunner_UseRequests_Given_steps_a_goal_needs_Then_they_are_ticked_in_order_before_the_goal(t *testing.T) {
	// Arrange
	r := mustRunner(t, vm.RunRequest, "R-get")

	// Act
	r.UseRequests([]string{"orders/create", "orders/get"})

	// Assert
	if got := runIDs(r); !slices.Equal(got, []string{"orders/create", "orders/get"}) || r.Ticked() != 2 || r.Scope() != vm.RunCollection {
		t.Fatalf("got %v scope %s", got, r.Scope())
	}
	if s := r.Steps()[0]; s.Node != "create" || s.Group != "orders" {
		t.Errorf("added step %+v", s)
	}
}

func TestFlowsReaching_Given_a_request_Then_the_flows_that_send_it_are_listed_without_the_one_being_run(t *testing.T) {
	// Arrange
	c := shop()

	// Act
	all := vm.FlowsReaching(c, "R-pay", "")
	none := vm.FlowsReaching(c, "R-pay", "F-1")

	// Assert
	if len(all) != 1 || all[0].Path != "checkout" || all[0].Steps != 2 || len(none) != 0 {
		t.Fatalf("all %+v none %+v", all, none)
	}
}

func TestRunnerCron_Given_each_way_to_repeat_Then_the_expression_is_the_one_the_scheduler_reads(t *testing.T) {
	// Arrange
	cases := []struct {
		every, at string
		days      []int
		want      string
	}{
		{vm.EveryHour, "", nil, "0 * * * *"},
		{vm.EveryDay, "09:30", nil, "30 9 * * *"},
		{vm.Weekdays, "07:05", nil, "5 7 * * 1-5"},
		{vm.OnDays, "22:00", []int{3, 1, 3}, "0 22 * * 1,3"},
	}

	for _, c := range cases {
		// Act
		got, err := vm.RunnerCron(c.every, c.at, c.days)

		// Assert
		if err != nil || got != c.want {
			t.Errorf("%s %s: got %q, %v, want %q", c.every, c.at, got, err, c.want)
		}
	}
}

func TestRunnerCron_Given_a_bad_time_or_no_day_Then_it_says_what_to_fix(t *testing.T) {
	// Arrange
	// Act
	_, badTime := vm.RunnerCron(vm.EveryDay, "25:00", nil)
	_, noDay := vm.RunnerCron(vm.OnDays, "09:00", nil)

	// Assert
	if badTime == nil || !strings.Contains(badTime.Error(), "25:00") || !errors.Is(noDay, vm.ErrNoDays) {
		t.Fatalf("%v / %v", badTime, noDay)
	}
}

func TestFlowPathOf_Given_a_name_Then_it_is_lowercase_words_joined_by_dashes(t *testing.T) {
	// Arrange
	// Act
	got := vm.FlowPathOf("  Shop API · Orders, daily! ")

	// Assert
	if got != "shop-api-orders-daily" {
		t.Fatalf("got %q", got)
	}
}

func TestUnreachedHost_Given_a_connection_failure_Then_the_server_is_named_and_a_bad_answer_names_none(t *testing.T) {
	// Arrange
	down := `request failed: Get "https://pay.shop.example/charge?x=1": dial tcp 10.0.0.1:443: i/o timeout — hint: check the address`

	// Act
	host := vm.UnreachedHost("FLW-HTTP-001", down)
	notDown := vm.UnreachedHost("", "the server answered 500")

	// Assert
	if host != "pay.shop.example" || notDown != "" {
		t.Fatalf("host %q notDown %q", host, notDown)
	}
}

func TestFoldRun_Given_a_list_run_twice_Then_a_step_counts_its_passes_and_failures_and_names_the_time_round_that_failed(t *testing.T) {
	// Arrange
	d := diag.Diagnostic{Code: diag.CodeHTTPFailed, Severity: diag.SeverityError, Args: map[string]string{"detail": "boom"}}
	run := &vmtest.Running{
		EventList: []engine.Event{
			engine.NodeStarted{Node: "get", Lane: "[0]"}, engine.NodeFinished{Node: "get", Lane: "[0]", Status: engine.StatusPassed, Duration: 10 * time.Millisecond},
			engine.NodeStarted{Node: "get", Lane: "[1]"}, engine.NodeFinished{Node: "get", Lane: "[1]", Status: engine.StatusFailed, Duration: 20 * time.Millisecond, Diags: diag.List{d}},
			engine.NodeFinished{Node: "each_run", Status: engine.StatusFailed},
			engine.RunFinished{Duration: 50 * time.Millisecond},
		},
		Result: engine.RunResult{Status: engine.StatusFailed},
	}
	var seen []string

	// Act
	res := vm.FoldRun(run, []string{"get", "pay"}, func(r *vm.RunnerResult) { seen = append(seen, r.Steps["get"].State) })

	// Assert
	get := res.Steps["get"]
	if get.Passed != 1 || get.Failed != 1 || get.State != vm.ResultFailed || get.Lane != "[1]" || get.Millis != 30 || get.Problem == "" {
		t.Fatalf("get %+v", get)
	}
	if res.Steps["pay"].State != vm.ResultWaiting || res.Status != "failed" || res.Duration != 50*time.Millisecond {
		t.Errorf("pay %+v result %+v", res.Steps["pay"], res)
	}
	if want := []string{"running", "passed", "running", "failed"}; !slices.Equal(seen, want) {
		t.Errorf("progress %v, want %v", seen, want)
	}
}

// Before: a step that failed the first time round and passed the second stayed "running", and ended as "not run".
func TestFoldRun_Given_a_step_that_fails_and_then_passes_Then_it_ends_as_failed(t *testing.T) {
	// Arrange
	run := &vmtest.Running{
		EventList: []engine.Event{
			engine.NodeStarted{Node: "get", Lane: "[0]"}, engine.NodeFinished{Node: "get", Lane: "[0]", Status: engine.StatusFailed},
			engine.NodeStarted{Node: "get", Lane: "[1]"}, engine.NodeFinished{Node: "get", Lane: "[1]", Status: engine.StatusPassed},
		},
		Result: engine.RunResult{Status: engine.StatusFailed},
	}

	// Act
	res := vm.FoldRun(run, []string{"get"}, nil)

	// Assert
	if got := res.Steps["get"].State; got != vm.ResultFailed {
		t.Errorf("state %q, want failed", got)
	}
}

func TestFoldRun_Given_a_list_run_three_times_Then_every_time_round_of_a_step_is_kept_with_what_it_sent(t *testing.T) {
	// Arrange
	rec := func(status int) engine.Record {
		return engine.Record{Status: status, Request: engine.SentRequest{Method: "GET", URL: "https://shop.example/orders?page=1"}}
	}
	run := &vmtest.Running{
		EventList: []engine.Event{
			engine.NodeStarted{Node: "get", Path: "get[0]", Lane: "[0]"}, engine.RecordCaptured{Node: "get", Path: "get[0]", Record: rec(200)},
			engine.NodeFinished{Node: "get", Path: "get[0]", Lane: "[0]", Status: engine.StatusPassed, Duration: 10 * time.Millisecond},
			engine.NodeStarted{Node: "get", Path: "get[1]", Lane: "[1]"}, engine.RecordCaptured{Node: "get", Path: "get[1]", Record: rec(500)},
			engine.NodeFinished{Node: "get", Path: "get[1]", Lane: "[1]", Status: engine.StatusFailed, Duration: 20 * time.Millisecond},
			engine.NodeStarted{Node: "get", Path: "get[2]", Lane: "[2]"}, engine.RecordCaptured{Node: "get", Path: "get[2]", Record: rec(201)},
			engine.NodeFinished{Node: "get", Path: "get[2]", Lane: "[2]", Status: engine.StatusPassed, Duration: 30 * time.Millisecond},
		},
		Result: engine.RunResult{Status: engine.StatusFailed},
	}

	// Act
	res := vm.FoldRun(run, []string{"get"}, nil)

	// Assert
	if want := []vm.CallAt{{Node: "get", Index: 0}, {Node: "get", Index: 1}, {Node: "get", Index: 2}}; !slices.Equal(res.Order, want) {
		t.Errorf("order %v, want %v", res.Order, want)
	}
	calls := res.Steps["get"].Calls
	if len(calls) != 3 {
		t.Fatalf("calls %d, want 3", len(calls))
	}
	for i, want := range []int{200, 500, 201} {
		if calls[i].Record == nil || calls[i].Record.Status != want || calls[i].Lane != "["+string(rune('0'+i))+"]" {
			t.Errorf("call %d: %+v", i, calls[i])
		}
	}
	if calls[1].Status != engine.StatusFailed || calls[1].Millis != 20 {
		t.Errorf("failed call %+v", calls[1])
	}
}

func TestFoldRun_Given_a_step_that_sent_nothing_Then_its_call_has_no_record_and_a_record_is_not_carried_to_the_next_call(t *testing.T) {
	// Arrange
	run := &vmtest.Running{
		EventList: []engine.Event{
			engine.RecordCaptured{Node: "get", Path: "get[0]", Record: engine.Record{Status: 200}},
			engine.NodeFinished{Node: "get", Path: "get[0]", Lane: "[0]", Status: engine.StatusPassed},
			engine.NodeFinished{Node: "get", Path: "get[1]", Lane: "[1]", Status: engine.StatusSkipped, Reason: "its when was false"},
		},
		Result: engine.RunResult{Status: engine.StatusPassed},
	}

	// Act
	calls := vm.FoldRun(run, []string{"get"}, nil).Steps["get"].Calls

	// Assert
	if len(calls) != 2 || calls[0].Record == nil || calls[1].Record != nil || calls[1].Reason != "its when was false" {
		t.Fatalf("calls %+v", calls)
	}
}

func TestFoldRun_Given_two_steps_run_twice_Then_the_order_is_the_sequence_the_calls_ended_in(t *testing.T) {
	// Arrange
	fin := func(node, lane string) engine.Event {
		return engine.NodeFinished{Node: node, Path: node + lane, Lane: lane, Status: engine.StatusPassed}
	}
	run := &vmtest.Running{EventList: []engine.Event{fin("a", "[0]"), fin("b", "[0]"), fin("a", "[1]"), fin("b", "[1]")}, Result: engine.RunResult{Status: engine.StatusPassed}}

	// Act
	res := vm.FoldRun(run, []string{"a", "b"}, nil)

	// Assert
	want := []vm.CallAt{{"a", 0}, {"b", 0}, {"a", 1}, {"b", 1}}
	if !slices.Equal(res.Order, want) {
		t.Fatalf("order %v, want %v", res.Order, want)
	}
}
