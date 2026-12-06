// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"runtime"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func tryStarted(id string) engine.Event {
	return engine.NodeStarted{Path: id, Node: id, Type: "request"}
}
func trySent(id, method, url string, status int) engine.Event {
	return engine.RecordCaptured{Path: id, Node: id, Record: engine.Record{Status: status, Request: engine.SentRequest{Method: method, URL: url}}}
}
func tryDone(id string, st engine.Status, ms int, diags ...diag.Diagnostic) engine.Event {
	return engine.NodeFinished{Path: id, Node: id, Type: "request", Status: st, Duration: time.Duration(ms) * time.Millisecond, Diags: diags}
}

// tryShop is chainApp with a protected environment and a plain one, known to the app from the start.
func tryShop(t *testing.T) (*bridge.App, *vmtest.Backend, *published) {
	t.Helper()
	v := func(method, url string) []model.RequestVersion {
		return []model.RequestVersion{{Label: "1", Method: method, URL: url}}
	}
	c := vmtest.SampleCollection()
	c.Requests = []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "Create"}, Path: "orders/create", File: "/c/requests/orders/create.req.yaml", Versions: v("POST", "{{env.base_url}}/orders")},
		{Meta: model.Meta{ID: "R2", Name: "Get"}, Path: "orders/get", File: "/c/requests/orders/get.req.yaml", Versions: v("GET", "{{env.base_url}}/orders/{{order_id}}")},
		{Meta: model.Meta{ID: "R3", Name: "Cancel"}, Path: "orders/cancel", File: "/c/requests/orders/cancel.req.yaml", Versions: v("DELETE", "{{env.base_url}}/orders/{{order_id}}")},
	}
	c.Flows = nil
	c.Environments = []model.Environment{{Meta: model.Meta{Name: "prod"}, File: "/e/prod.yaml", Protected: true}, {Meta: model.Meta{Name: "staging"}, File: "/e/staging.yaml"}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Links = []flowi.LinkDecision{
		{Request: "orders/get", Input: "order_id", From: "orders/create", Field: "$.id"},
		{Request: "orders/cancel", Input: "order_id", From: "orders/create", Field: "$.id"},
	}
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "create", Request: "orders/create", What: "POST"}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, b, pub
}

func TestCollection_TryChain_Given_a_draft_that_passes_Then_every_step_is_reported_with_the_value_each_mapping_gave_and_nothing_is_written(t *testing.T) {
	// Arrange
	app, b, pub := tryShop(t)
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{
			tryStarted("create"), trySent("create", "POST", "https://staging.shop.test/orders", 201), tryDone("create", engine.StatusPassed, 70),
			tryStarted("get"), trySent("get", "GET", "https://staging.shop.test/orders/o-9", 200), tryDone("get", engine.StatusPassed, 20),
			engine.RunFinished{Status: engine.StatusPassed, Duration: 90 * time.Millisecond},
		},
		Result: engine.RunResult{Status: engine.StatusPassed, Report: report.Run{Outputs: []report.OutputValue{{Name: "wire1", Value: "o-9"}}}},
	}

	// Act
	got, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "staging", false)

	// Assert
	if err != nil || got.Status != "passed" || got.Stopped != "" || got.Millis != 90 || len(got.Steps) != 2 || got.Environment != "staging" {
		t.Fatalf("got %+v err %v", got, err)
	}
	create, get := got.Steps[0], got.Steps[1]
	if create.Status != "passed" || create.Millis != 70 || create.HTTP != 201 || create.Sent != "POST https://staging.shop.test/orders" || create.Writes != "POST" {
		t.Fatalf("create %+v", create)
	}
	if len(get.Values) != 1 || get.Values[0] != (bridge.ChainTryValue{Input: "order_id", From: "nodes.create.body.id", Value: "o-9", Seen: true}) {
		t.Fatalf("get values %+v", get.Values)
	}
	if !strings.Contains(got.Note, "changed data on staging: create (POST)") {
		t.Fatalf("note %q", got.Note)
	}
	if b.Called("NewFlow") || b.Called("SaveFlow") || b.Called("RunFlow") || len(b.SavedFlows) != 0 {
		t.Fatalf("a try must write and save nothing: %v", b.CallLog())
	}
	draft := b.LastTryDraft
	if len(draft.Nodes) != 2 || len(draft.Outputs) != 1 || draft.Outputs[0].Value != "{{nodes.create.body.id}}" || b.LastTryOptions.Env != "staging" {
		t.Fatalf("draft %+v options %+v", draft, b.LastTryOptions)
	}
	if ev, _ := pub.last["chaintry"].(bridge.ChainTryProgress); ev.ID != "get" || ev.Status != "passed" {
		t.Fatalf("last progress %+v", pub.last["chaintry"])
	}
}

func TestCollection_TryChain_Given_a_step_that_fails_Then_it_says_where_it_stopped_why_and_what_is_still_there(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	why := diag.New(diag.CodeRunInputMissing, diag.Location{}, map[string]string{"name": "order_id", "flow": "reach-get"})
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{
			tryStarted("create"), trySent("create", "POST", "https://staging.shop.test/orders", 201), tryDone("create", engine.StatusPassed, 70),
			tryStarted("get"), trySent("get", "GET", "https://staging.shop.test/orders/", 404), tryDone("get", engine.StatusFailed, 20, why),
		},
		Result: engine.RunResult{Status: engine.StatusFailed, Report: report.Run{Outputs: []report.OutputValue{{Name: "wire1", Value: "o-9"}}}},
	}

	// Act
	got, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{Cleanups: []string{"orders/cancel"}}, "staging", false)

	// Assert
	if err != nil || got.Status != "failed" || !strings.HasPrefix(got.Stopped, "Stopped at step 2, Get, because ") || !strings.Contains(got.Stopped, "order_id") || !strings.Contains(got.Stopped, "The 1 step after it did not run") {
		t.Fatalf("got %+v err %v", got, err)
	}
	if got.Steps[1].Status != "failed" || got.Steps[1].HTTP != 404 || got.Steps[1].Code == "" || got.Steps[2].Status != "" || !got.Steps[2].Cleanup {
		t.Fatalf("steps %+v", got.Steps)
	}
	if !strings.Contains(got.Note, "create (POST)") || !strings.Contains(got.Note, "cleanup step did not run, so nothing was undone") {
		t.Fatalf("note %q", got.Note)
	}
}

// Before: a value from a response that is a credential would have gone to the window as it was.
func TestCollection_TryChain_Given_a_mapping_that_carries_a_credential_Then_its_value_is_hidden(t *testing.T) {
	// Arrange
	app, b, _ := chainApp(t)
	b.Links = append(b.Links, flowi.LinkDecision{Request: "orders/get", Input: "api_token", From: "orders/create", Field: "$.token"})
	b.Cols[0].Requests[1].Versions[0].URL = "{{env.base_url}}/orders/{{order_id}}?t={{api_token}}"
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{tryStarted("create"), tryDone("create", engine.StatusPassed, 5), tryStarted("get"), tryDone("get", engine.StatusPassed, 5)},
		Result: engine.RunResult{Status: engine.StatusPassed, Report: report.Run{Outputs: []report.OutputValue{
			{Name: "wire1", Value: "a-very-secret-value"}, {Name: "wire2", Value: "o-9"}, {Name: "wire3", Value: "o-9"}}}},
	}

	// Act
	got, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "", false)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	values := got.Steps[len(got.Steps)-1].Values
	if len(values) != 2 {
		t.Fatalf("want a value for order_id and for api_token: %+v", values)
	}
	for _, v := range values {
		if strings.Contains(v.Value, "secret") {
			t.Fatalf("a credential was shown: %+v", v)
		}
		if v.Input == "api_token" && (!v.Masked || v.Value != "••••••") {
			t.Fatalf("token value %+v", v)
		}
	}
}

func TestCollection_TryChain_Given_a_protected_environment_and_a_write_When_not_confirmed_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed}}

	// Act
	_, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "prod", false)
	lines, linesErr := app.Collection().TryChainWrites("C1", "R2", bridge.ChainChoices{})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "prod is a protected environment") || b.Called("TryFlow") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
	if linesErr != nil || len(lines) != 1 || lines[0] != "create: POST (orders/create)" {
		t.Fatalf("lines %v err %v: the question lists the writing steps as a flow's run does", lines, linesErr)
	}
}

func TestCollection_TryChain_Given_a_protected_environment_When_confirmed_Then_it_runs_there(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed}}

	// Act
	got, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "prod", true)

	// Assert
	if err != nil || got.Environment != "prod" || b.LastTryOptions.Env != "prod" {
		t.Fatalf("got %+v err %v options %+v", got, err, b.LastTryOptions)
	}
}

func TestCollection_TryChain_Given_a_protected_environment_and_only_reads_When_not_confirmed_Then_it_runs_without_asking(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	b.FlowWritesOf = nil
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed}}

	// Act
	_, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "prod", false)

	// Assert
	if err != nil || !b.Called("TryFlow") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
}

func TestCollection_TryChain_Given_an_input_that_waits_for_a_choice_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	b.Links = append(b.Links, flowi.LinkDecision{Request: "orders/get", Input: "order_id", From: "orders/cancel", Field: "$.id"})

	// Act
	_, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "staging", false)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "Choose where") || b.Called("TryFlow") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
}

func TestCollection_TryChain_Given_the_library_refuses_Then_the_reason_comes_back(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	b.TryErr = diag.List{diag.New(diag.CodeRequestEnvUnknown, diag.Location{}, map[string]string{"env": "nowhere", "collection": "Shop"})}.Err()

	// Act
	_, err := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "staging", false)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Fatalf("err %v", err)
	}
}

func TestCollection_TryChain_Given_a_run_in_progress_When_cancelled_Then_it_ends_cancelled_and_the_next_try_can_start(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	hold := make(chan struct{})
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{tryStarted("create")},
		Hold:      hold,
		Result:    engine.RunResult{Status: engine.StatusCancelled},
	}
	var got bridge.ChainTry
	var err error
	done := make(chan struct{})

	// Act
	go func() {
		got, err = app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "staging", false)
		close(done)
	}()
	tryContext := func() context.Context {
		b.Mu.Lock()
		defer b.Mu.Unlock()
		return b.LastTryContext
	}
	for tryContext() == nil {
		runtime.Gosched() // polling for the run to start; the run itself is held by a channel
	}
	app.Collection().CancelTryChain("C1", "R2")
	<-tryContext().Done()
	close(hold)
	<-done

	// Assert
	if err != nil || got.Status != "cancelled" || !strings.HasPrefix(got.Stopped, "Cancelled at step 1, Create") {
		t.Fatalf("got %+v err %v", got, err)
	}
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed}}
	if _, again := app.Collection().TryChain("C1", "R2", bridge.ChainChoices{}, "staging", false); again != nil {
		t.Fatalf("a second try after the first ended: %v", again)
	}
}

// failedAtGet makes the next run stop at "get" after "create" went through, as the chain with a cancel cleanup does.
func failedAtGet(b *vmtest.Backend) {
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{
			tryStarted("create"), trySent("create", "POST", "https://staging.shop.test/orders", 201),
			engine.NodeFinished{Path: "create", Node: "create", Type: "request", Status: engine.StatusPassed, Outputs: map[string]any{"status": 201, "id": "o-9", "token": "••••••"}},
			tryStarted("get"), trySent("get", "GET", "https://staging.shop.test/orders/o-9", 500), tryDone("get", engine.StatusFailed, 20),
		},
		Result: engine.RunResult{Status: engine.StatusFailed, Report: report.Run{Vars: map[string]any{"order_id": "o-9"}}},
	}
}

func TestCollection_RunChainCleanup_Given_a_try_that_stopped_before_its_cleanup_Then_only_the_cleanup_runs_with_what_the_earlier_steps_made(t *testing.T) {
	// Before: a try that failed halfway left what it had created on the server, and the dialog could only say
	// "nothing was undone".
	// Arrange
	app, b, _ := tryShop(t)
	choices := bridge.ChainChoices{Cleanups: []string{"orders/cancel"}}
	failedAtGet(b)
	if _, err := app.Collection().TryChain("C1", "R2", choices, "staging", false); err != nil {
		t.Fatal(err)
	}
	b.NextRun = &vmtest.Running{
		EventList: []engine.Event{tryStarted("cancel"), trySent("cancel", "DELETE", "https://staging.shop.test/orders/o-9", 204), tryDone("cancel", engine.StatusPassed, 15)},
		Result:    engine.RunResult{Status: engine.StatusPassed},
	}

	// Act
	got, err := app.Collection().RunChainCleanup("C1", "R2", choices, "staging", false)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	opts := b.LastTryOptions
	if len(opts.Only) != 1 || opts.Only[0] != "cancel" || opts.Prior["create"]["id"] != "o-9" || opts.PriorVars["order_id"] != "o-9" {
		t.Errorf("options %+v: only the cleanup, reading what create made", opts)
	}
	if _, masked := opts.Prior["create"]["token"]; masked {
		t.Errorf("a masked value was handed on: %v", opts.Prior["create"])
	}
	if cancel := got.Steps[2]; cancel.Status != "passed" || cancel.HTTP != 204 || got.Steps[1].Status != "failed" || got.Status != "failed" {
		t.Errorf("steps %+v status %s", got.Steps, got.Status)
	}
	if !strings.Contains(got.Note, "The cleanup step ran after it") {
		t.Errorf("note %q", got.Note)
	}
}

func TestCollection_RunChainCleanup_Given_nothing_to_clean_up_from_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	choices := bridge.ChainChoices{Cleanups: []string{"orders/cancel"}}

	// Act
	_, noTry := app.Collection().RunChainCleanup("C1", "R2", choices, "staging", false)
	failedAtGet(b)
	_, _ = app.Collection().TryChain("C1", "R2", choices, "staging", false)
	_, noCleanup := app.Collection().RunChainCleanup("C1", "R2", bridge.ChainChoices{}, "staging", false)

	// Assert
	if noTry == nil || !strings.Contains(noTry.Error(), "Try it again") {
		t.Errorf("without a try: %v", noTry)
	}
	if noCleanup == nil {
		t.Error("a chain that changed since the try (no cleanup in it) must be refused")
	}
	if n := countCalls(b, "TryFlow"); n != 1 {
		t.Errorf("%d tries were sent, want only the one", n)
	}
}

func TestCollection_RunChainCleanup_Given_a_protected_environment_When_not_confirmed_Then_it_asks_and_names_the_cleanup_writes(t *testing.T) {
	// Arrange
	app, b, _ := tryShop(t)
	choices := bridge.ChainChoices{Cleanups: []string{"orders/cancel"}}
	b.FlowWritesOf = []flowi.FlowWrite{{Step: "create", Request: "orders/create", What: "POST"}, {Step: "cancel", Request: "orders/cancel", What: "DELETE"}}
	failedAtGet(b)
	if _, err := app.Collection().TryChain("C1", "R2", choices, "prod", true); err != nil {
		t.Fatal(err)
	}
	before := countCalls(b, "TryFlow")

	// Act
	_, err := app.Collection().RunChainCleanup("C1", "R2", choices, "prod", false)
	lines, linesErr := app.Collection().TryChainCleanupWrites("C1", "R2", choices)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "prod is a protected environment") || countCalls(b, "TryFlow") != before {
		t.Errorf("err %v: nothing may be sent unasked", err)
	}
	if linesErr != nil || len(lines) != 1 || lines[0] != "cancel: DELETE (orders/cancel)" {
		t.Errorf("lines %v err %v: only the cleanup's writes are listed", lines, linesErr)
	}
}
