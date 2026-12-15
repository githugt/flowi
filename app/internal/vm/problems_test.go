// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"sync/atomic"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/uithread"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestProblemsVM_messages_and_targets(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Diags: diag.List{
		diag.New(diag.CodeRefUnknownRequest, diag.Location{File: "/c/requests/auth/login.req.yaml", Pos: diag.Position{Line: 3, Column: 5}}, map[string]string{"ref": "id X"}),
		diag.New(diag.CodeLintWhitespace, diag.Location{File: "/c/environments/staging.yaml"}, map[string]string{"field": "base_url"}),
		diag.New(diag.CodeYAMLSyntax, diag.Location{File: "/c/flowi.yaml"}, map[string]string{"detail": "bad"}),
	}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)

	p.Refresh()
	w.Wait()

	items := p.Items()
	if len(items) != 3 || items[0].Severity != "error" || !strings.Contains(items[0].Message, "unknown request id X") || items[0].Where != "Shop › requests/auth/login.req.yaml:3:5" {
		t.Fatalf("items %+v", items)
	}
	if items[0].Node != "r:C1:R1" || items[1].Node != "e:/c/environments/staging.yaml" || items[2].Node != "" {
		t.Fatalf("targets %q %q %q", items[0].Node, items[1].Node, items[2].Node)
	}
	if p.Summary() != "2 errors, 1 warning" {
		t.Fatalf("summary %q", p.Summary())
	}
}

func TestProblems_should_list_what_the_last_send_of_a_request_reported_and_clear_it_when_it_passes(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)
	p.Refresh()
	w.Wait()
	target := flowi.RequestTarget{Collection: "C1", Request: "R1"}
	failed := diag.List{diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "status == 200", "message": ""})}

	p.SetRun(target, failed)
	listed := p.Items()
	p.Refresh() // a validation refresh keeps the run problems
	w.Wait()
	kept := len(p.Items())
	p.SetRun(target, nil)

	if len(listed) != 1 || listed[0].Node != "r:C1:R1" || !strings.Contains(listed[0].Message, "status == 200") || kept != 1 || len(p.Items()) != 0 {
		t.Fatalf("listed %+v kept %d after pass %d", listed, kept, len(p.Items()))
	}
}

func TestSendVM_should_report_the_diagnostics_of_each_finished_send(t *testing.T) {
	f := newSendFixture(t)
	f.b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed,
		Diags: diag.List{diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "status == 200", "message": ""})}}}
	var got diag.List
	var from flowi.RequestTarget
	f.send.OnResult(func(t flowi.RequestTarget, d diag.List) { from, got = t, d })

	f.send.Send(f.req, vm.SendOptions{})
	f.w.Wait()

	if len(got) != 1 || from != f.req.Target() {
		t.Fatalf("from %+v got %v", from, got)
	}
}

func TestProblems_Summary_should_count_run_problems_too(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	p := vm.NewProblems(b, w, ws)

	p.SetRun(flowi.RequestTarget{Collection: "C1", Request: "R1"}, diag.List{diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "x", "message": ""})})

	if p.Summary() != "1 error, 0 warnings" {
		t.Fatalf("summary %q", p.Summary())
	}
}

func TestProblems_ClearRun_should_forget_what_sends_reported_and_keep_the_validation_problems(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)
	p.Refresh()
	w.Wait()
	validation := len(p.Items())
	failed := diag.List{diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "status == 200", "message": ""})}
	p.SetRun(flowi.RequestTarget{Collection: "C1", Request: "R1"}, failed)

	p.ClearRun()

	if len(p.Items()) != validation {
		t.Fatalf("items %d, want the %d validation problems", len(p.Items()), validation)
	}
}

func TestProblems_Given_an_error_in_a_flow_file_Then_the_row_opens_the_flow(t *testing.T) {
	// Before: nodeFor knew requests and environments only, so a validation error in a flow file was a dead row.
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Checkout"}, Path: "checkout", File: "/c/flows/checkout.flow.yaml"}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, Diags: diag.List{
		diag.New(diag.CodeYAMLSyntax, diag.Location{File: "/c/flows/checkout.flow.yaml", Pos: diag.Position{Line: 12, Column: 5}}, map[string]string{"detail": "bad"}),
	}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)

	p.Refresh()
	w.Wait()

	got := p.Items()[0]
	if got.Node != "f:C1:F1" || got.Where != "Shop › flows/checkout.flow.yaml:12:5" {
		t.Fatalf("node %q, where %q", got.Node, got.Where)
	}
}

// Before: a note was drawn as a warning, in the panel and on the hover card.
func TestProblems_Given_a_note_Then_it_keeps_its_severity_and_is_counted_as_a_note(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	p := vm.NewProblems(b, w, ws)
	note := diag.New(diag.CodeLintWhitespace, diag.Location{File: "/c/environments/staging.yaml"}, map[string]string{"field": "base_url"})
	note.Severity = diag.SeverityNote
	warning := diag.New(diag.CodeLintWhitespace, diag.Location{File: "/c/environments/staging.yaml"}, map[string]string{"field": "token"})
	warning.Severity = diag.SeverityWarning

	// Act
	p.SetRun(flowi.RequestTarget{Collection: "C1", Request: "R1"}, diag.List{note, warning})
	got := []string{p.Items()[0].Severity, p.Items()[1].Severity}

	// Assert
	if got[0] != "note" || got[1] != "warning" {
		t.Errorf("severities %v, want [note warning]", got)
	}
	if p.Summary() != "0 errors, 1 warning, 1 note" {
		t.Errorf("summary %q", p.Summary())
	}
}

func TestProblems_Given_a_warning_in_a_collection_file_Then_it_says_what_it_can_be_ignored_by(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Checkout"}, Path: "checkout", File: "/c/flows/checkout.flow.yaml"}}
	warn := func(code diag.Code, file string, args map[string]string) diag.Diagnostic {
		d := diag.New(code, diag.Location{File: file}, args)
		d.Severity = diag.SeverityWarning
		return d
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, Diags: diag.List{
		warn(diag.CodeLintPlainKey, "/c/requests/auth/login.req.yaml", map[string]string{"host": "api.example.test"}),
		warn(diag.CodeSpecSecurity, "/c/descriptions/shop.openapi.yaml", map[string]string{"where": "GET /x", "spec": "shop"}),
		warn(diag.CodeLintWhitespace, "/c/flows/checkout.flow.yaml", map[string]string{"field": "x"}),
		diag.New(diag.CodeYAMLSyntax, diag.Location{File: "/c/flowi.yaml"}, map[string]string{"detail": "bad"}),
		warn(diag.CodeLintWhitespace, "/elsewhere/x.yaml", map[string]string{"field": "x"}),
	}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)

	// Act
	p.Refresh()
	w.Wait()

	// Assert
	items := p.Items()
	if got := items[0].Ignore; got == nil || got.Collection != "C1" || got.File != "requests/auth/login.req.yaml" || got.Kind != "request" || got.Host != "api.example.test" {
		t.Errorf("request warning: %+v", got)
	}
	if got := items[1].Ignore; got == nil || got.Kind != "description" || got.Host != "" {
		t.Errorf("description warning: %+v", got)
	}
	if got := items[2].Ignore; got == nil || got.Kind != "flow" {
		t.Errorf("flow warning: %+v", got)
	}
	if items[3].Ignore != nil || items[4].Ignore != nil {
		t.Errorf("an error, and a file outside every collection, cannot be ignored: %+v %+v", items[3].Ignore, items[4].Ignore)
	}
}

func TestProblems_Given_a_warning_from_a_send_Then_it_can_be_ignored_and_stays_out_afterwards(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)
	target := flowi.RequestTarget{Collection: "C1", Request: "R1"}
	deprecated := diag.New(diag.CodeRunDeprecated, diag.Location{}, map[string]string{"request": "Login", "notice": "gone on 1 May"})
	deprecated.Severity = diag.SeverityWarning
	failed := diag.New(diag.CodeRunExpectFailed, diag.Location{}, map[string]string{"request": "Login", "expected": "200", "status": "500"})

	// Act
	p.SetRun(target, diag.List{deprecated, failed})

	// Assert: the warning says what it can be ignored by, the error does not
	items := p.Items()
	if len(items) != 2 || items[0].Ignore == nil || items[0].Ignore.Kind != "request" || items[0].Ignore.File != "requests/auth/login.req.yaml" || items[1].Ignore != nil {
		t.Fatalf("items %+v", items)
	}

	// Act: ignoring it takes it out now, and a later send does not bring it back
	rule := flowi.IgnoreRule{Code: diag.CodeRunDeprecated}
	_ = b.IgnoreProblem("C1", rule)
	p.DropRun("C1", rule)
	p.SetRun(target, diag.List{deprecated, failed})

	// Assert
	if items := p.Items(); len(items) != 1 || items[0].Code != string(diag.CodeRunExpectFailed) {
		t.Fatalf("after ignoring: %+v", items)
	}
}

func TestProblems_Given_a_warning_from_a_flow_run_Then_it_is_listed_ignorable_and_stays_out_once_ignored(t *testing.T) {
	// Before: a flow run's warnings went to the Run log and a count only, so they could not be ignored.
	warned := engine.Warning{Diag: diag.New(diag.CodeRunFlaky, diag.Location{}, map[string]string{"node": "Login (x)", "try": "2", "tries": "3"})}
	events := []engine.Event{warned, engine.RunFinished{Status: engine.StatusPassed}}
	r, b, w, _ := runFixture(t, events)
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	p := vm.NewProblems(b, w, ws)
	r.OnWarnings(p.SetFlowRun)
	r.IgnoreWith(p.IgnoredFor)

	// Act
	r.Run("staging", nil)
	w.Wait()

	// Assert: listed on the flow, with what it can be ignored by
	items := p.Items()
	if len(items) != 1 || items[0].Where != "last run" || items[0].Node != "f:C1:F1" || items[0].Ignore == nil || items[0].Ignore.Kind != "flow" || items[0].Ignore.File != "flows/signup.arazzo.yaml" {
		t.Fatalf("items %+v", items)
	}

	// Act: ignored in the whole collection, it goes now and a later run does not bring it back, in the log or the count
	rule := flowi.IgnoreRule{Code: diag.CodeRunFlaky}
	_ = b.IgnoreProblem("C1", rule)
	p.DropRun("C1", rule)
	afterDrop := len(p.Items())
	b.NextRun = &vmtest.Running{EventList: events, Result: engine.RunResult{Status: engine.StatusPassed}}
	r.Run("staging", nil)
	w.Wait()

	// Assert
	if afterDrop != 0 || len(p.Items()) != 0 || r.Warnings() != 0 {
		t.Fatalf("after ignoring: dropped %d, then %v, warnings %d", afterDrop, p.Items(), r.Warnings())
	}
}

// readsOffTheUI is a backend that notes the goroutine its ignore rules were read on.
type readsOffTheUI struct {
	*vmtest.Backend
	readOn atomic.Uint64
}

func (r *readsOffTheUI) IgnoredProblems(c model.ID) ([]flowi.IgnoreRule, error) {
	r.readOn.Store(uithread.GoroutineID())
	return r.Backend.IgnoredProblems(c)
}

func TestProblems_Given_a_send_that_finishes_first_Then_the_ignore_rules_are_read_off_the_UI_goroutine_and_still_filter_it(t *testing.T) {
	// Before: the first send after a collection opened read the ignore file on the UI goroutine (the guard logged a UIThreadViolation).
	// Arrange: a worker that posts to a queue the test drains, as the app's UI goroutine does
	ui := uithread.GoroutineID()
	b := &readsOffTheUI{Backend: &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}}
	posted := make(chan func(), 16)
	w := vm.NewWorker(func(f func()) { posted <- f })
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	for len(posted) > 0 {
		(<-posted)()
	}
	p := vm.NewProblems(b, w, ws)
	rule := flowi.IgnoreRule{Code: diag.CodeRunDeprecated}
	_ = b.IgnoreProblem("C1", rule)
	target := flowi.RequestTarget{Collection: "C1", Request: "R1"}
	deprecated := diag.New(diag.CodeRunDeprecated, diag.Location{}, map[string]string{"request": "Login", "notice": "gone on 1 May"})
	deprecated.Severity = diag.SeverityWarning
	failed := diag.New(diag.CodeRunExpectFailed, diag.Location{}, map[string]string{"request": "Login", "expected": "200", "status": "500"})

	// Act
	p.SetRun(target, diag.List{deprecated, failed})
	w.Wait()
	for len(posted) > 0 {
		(<-posted)()
	}

	// Assert: read on a worker goroutine, and what the collection ignores is not listed
	if got := b.readOn.Load(); got == 0 || got == ui {
		t.Errorf("the ignore rules were read on goroutine %d, the UI goroutine is %d", got, ui)
	}
	if items := p.Items(); len(items) != 1 || items[0].Code != string(diag.CodeRunExpectFailed) {
		t.Fatalf("items %+v", items)
	}
}

func TestProblems_Given_two_sends_that_finish_before_the_rules_are_read_Then_the_newer_report_stays(t *testing.T) {
	// Arrange
	b := &readsOffTheUI{Backend: &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}}
	posted := make(chan func(), 16)
	w := vm.NewWorker(func(f func()) { posted <- f })
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	w.Wait()
	for len(posted) > 0 {
		(<-posted)()
	}
	p := vm.NewProblems(b, w, ws)
	target := flowi.RequestTarget{Collection: "C1", Request: "R1"}
	failed := diag.New(diag.CodeRunExpectFailed, diag.Location{}, map[string]string{"request": "Login", "expected": "200", "status": "500"})

	// Act: the first send reports a failure and the second, a moment later, passes
	p.SetRun(target, diag.List{failed})
	p.SetRun(target, nil)
	w.Wait()
	for len(posted) > 0 {
		(<-posted)()
	}

	// Assert
	if items := p.Items(); len(items) != 0 {
		t.Fatalf("the older report came back over the newer: %+v", items)
	}
}
