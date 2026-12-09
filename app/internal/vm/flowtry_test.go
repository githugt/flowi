// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func tryDraft() model.Flow {
	return model.Flow{Meta: model.Meta{Name: "reach-get"}, Nodes: []model.Node{{ID: "login", Type: "request"}, {ID: "create", Type: "request"}, {ID: "get", Type: "request"}}}
}

func started(id string) engine.Event { return engine.NodeStarted{Path: id, Node: id, Type: "request"} }
func sent(id, method, url string, status int) engine.Event {
	return engine.RecordCaptured{Path: id, Node: id, Record: engine.Record{Status: status, Request: engine.SentRequest{Method: method, URL: url}}}
}
func finished(id string, st engine.Status, ms int, diags ...diag.Diagnostic) engine.Event {
	return engine.NodeFinished{Path: id, Node: id, Type: "request", Status: st, Duration: time.Duration(ms) * time.Millisecond, Diags: diags}
}

func TestRunTry_Given_a_draft_that_passes_Then_each_step_has_its_status_duration_and_what_it_sent_and_the_values_come_back(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{NextRun: &vmtest.Running{
		EventList: []engine.Event{
			started("login"), sent("login", "POST", "https://staging.example.test/login?api_key=hand-typed", 200), finished("login", engine.StatusPassed, 40),
			started("create"), sent("create", "POST", "https://user:pw@staging.example.test/orders", 201), finished("create", engine.StatusPassed, 70),
			started("get"), sent("get", "GET", "https://staging.example.test/orders/o-1", 200), finished("get", engine.StatusPassed, 20),
			engine.RunFinished{Status: engine.StatusPassed, Duration: 130 * time.Millisecond},
		},
		Result: engine.RunResult{Status: engine.StatusPassed, Report: report.Run{Outputs: []report.OutputValue{{Name: "w1", Value: "o-1"}, {Name: "w2", Value: 7}}}},
	}}
	var seen []string

	// Act
	got, err := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{Env: "staging"}, func(s vm.TryStep) { seen = append(seen, s.Node+":"+s.Status) })

	// Assert
	if err != nil || got.Status != "passed" || vm.FirstFailedTry(got) != -1 || got.Problem != "" || got.Duration != 130*time.Millisecond {
		t.Fatalf("got %+v err %v", got, err)
	}
	login := got.Steps[0]
	if login.Status != "passed" || login.Duration != 40*time.Millisecond || login.Method != "POST" || login.HTTP != 200 || login.URL != "https://staging.example.test/login" {
		t.Fatalf("login %+v: the query must not be shown", login)
	}
	if strings.Contains(got.Steps[1].URL, "pw") || got.Steps[2].URL != "https://staging.example.test/orders/o-1" {
		t.Fatalf("urls %q %q: the password must not be shown", got.Steps[1].URL, got.Steps[2].URL)
	}
	if got.Values["w1"] != "o-1" || got.Values["w2"] != "7" {
		t.Fatalf("values %v", got.Values)
	}
	if strings.Join(seen, " ") != "login:running login:passed create:running create:passed get:running get:passed" {
		t.Fatalf("progress %v", seen)
	}
	if b.LastTryOptions.Env != "staging" || b.LastTryDraft.Name != "reach-get" || b.Called("RunFlow") {
		t.Fatalf("options %+v calls %v", b.LastTryOptions, b.CallLog())
	}
}

func TestRunTry_Given_a_step_that_fails_Then_it_is_the_first_failure_with_its_reason_and_the_later_steps_did_not_run(t *testing.T) {
	// Arrange
	why := diag.New(diag.CodeRunInputMissing, diag.Location{}, map[string]string{"name": "order_id", "flow": "reach-get"})
	b := &vmtest.Backend{NextRun: &vmtest.Running{
		EventList: []engine.Event{
			started("login"), sent("login", "POST", "https://staging.example.test/login", 200), finished("login", engine.StatusPassed, 40),
			started("create"), sent("create", "POST", "https://staging.example.test/orders", 422), finished("create", engine.StatusFailed, 60, why),
			engine.NodeFinished{Path: "get", Node: "get", Type: "request", Status: engine.StatusSkipped},
		},
		Result: engine.RunResult{Status: engine.StatusFailed},
	}}

	// Act
	got, err := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{}, nil)

	// Assert
	i := vm.FirstFailedTry(got)
	if err != nil || i != 1 || got.Steps[1].HTTP != 422 || !strings.Contains(got.Steps[1].Problem, "order_id") || got.Steps[1].Code != string(diag.CodeRunInputMissing) {
		t.Fatalf("got %+v err %v", got, err)
	}
	if got.Steps[2].Status != "skipped" || got.Steps[2].Problem != "" {
		t.Fatalf("a step that never ran has no problem: %+v", got.Steps[2])
	}
}

func TestRunTry_Given_a_step_that_fails_with_nothing_said_Then_the_answer_of_the_server_is_the_reason(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{NextRun: &vmtest.Running{
		EventList: []engine.Event{started("login"), sent("login", "POST", "https://x.test/login", 503), finished("login", engine.StatusFailed, 5)},
		Result:    engine.RunResult{Status: engine.StatusFailed},
	}}

	// Act
	got, _ := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{}, nil)

	// Assert
	if got.Steps[0].Problem != "the server answered 503" {
		t.Fatalf("problem %q", got.Steps[0].Problem)
	}
}

func TestRunTry_Given_a_run_the_engine_refuses_Then_an_error_and_no_steps(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{TryErr: errors.New("the environment staging is not in this collection")}

	// Act
	got, err := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{Env: "staging"}, nil)

	// Assert
	if err == nil || len(got.Steps) != 0 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestRunTry_Given_steps_of_a_hook_flow_Then_only_the_drafts_own_steps_are_counted(t *testing.T) {
	// Before: a step of a request's hook flow with the same id as a draft step would have moved that step.
	// Arrange
	b := &vmtest.Backend{NextRun: &vmtest.Running{
		EventList: []engine.Event{
			started("login"),
			engine.NodeStarted{Path: "login/hook/login", Node: "login", Depth: 1},
			engine.NodeFinished{Path: "login/hook/login", Node: "login", Depth: 1, Status: engine.StatusFailed},
			finished("login", engine.StatusPassed, 9),
		},
		Result: engine.RunResult{Status: engine.StatusPassed},
	}}

	// Act
	got, _ := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{}, nil)

	// Assert
	if got.Steps[0].Status != "passed" || got.Steps[0].Duration != 9*time.Millisecond {
		t.Fatalf("login %+v", got.Steps[0])
	}
}

// Before: a step's outputs had no response body, because the engine leaves it out of its events, so a cleanup run after
// a failed try could not read {{nodes.create.body.id}} and the builder could not see what a list returned.
func TestRunTry_Given_a_step_with_a_json_response_Then_its_outputs_hold_the_body(t *testing.T) {
	// Arrange
	record := engine.RecordCaptured{Path: "create", Node: "create", Record: engine.Record{Status: 201, Body: engine.Body{JSON: map[string]any{"id": "o-1"}}}}
	b := &vmtest.Backend{NextRun: &vmtest.Running{
		EventList: []engine.Event{started("create"), record, finished("create", engine.StatusPassed, 5), engine.RunFinished{Status: engine.StatusPassed}},
		Result:    engine.RunResult{Status: engine.StatusPassed},
	}}

	// Act
	got, err := vm.RunTry(context.Background(), b, "C1", tryDraft(), flowi.RunOptions{}, nil)

	// Assert
	body, _ := got.Outputs["create"]["body"].(map[string]any)
	if err != nil || body["id"] != "o-1" {
		t.Fatalf("outputs %v err %v", got.Outputs, err)
	}
}
