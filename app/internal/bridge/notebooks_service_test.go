// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// memoryNotebooks holds one notebook and records what the screen asks of it.
type memoryNotebooks struct {
	edited    flowi.NotebookBlockEdit
	ranOnly   []int
	ranEnv    string
	ranText   string // the page text the run was given
	needsText string // the page text Needs was asked about
	err       error
	targets   []flowi.NotebookTarget // what NotebookTargets answers when set
	moved     [2]string              // from and to of the last Move
	deleted   string
	hold      bool          // Run waits for its context to end, to hold a run open
	entered   chan struct{} // closed when a held Run has started
}

func (m *memoryNotebooks) NotebookTargets(model.ID) ([]flowi.NotebookTarget, error) {
	if m.targets != nil {
		return m.targets, nil
	}
	return []flowi.NotebookTarget{{Kind: "request", ID: "R1", Path: "auth/login", Name: "Login", Method: "POST", Gives: []string{"token"}, Description: "Exchange a login for a token."}, {Kind: "flow", ID: "F1", Path: "checkout", Name: "Checkout"}, {Kind: "request", ID: "R2", Path: "graphql/echo", Name: "GraphQL echo", Method: "POST", Version: model.RequestVersion{Method: "POST", Body: model.Body{GraphQL: &model.GraphQL{Query: "{ a }"}}}}}, nil
}

func (m *memoryNotebooks) NotebookList(model.ID) ([]flowi.NotebookInfo, error) {
	return []flowi.NotebookInfo{{Name: "sign-in", Blocks: 2, Problems: 1}}, nil
}

func (m *memoryNotebooks) NotebookRead(_ model.ID, name string) (flowi.NotebookPage, error) {
	if name != "sign-in" {
		return flowi.NotebookPage{}, flowi.ErrNoNotebook
	}
	return flowi.NotebookPage{Name: name, Text: "intro\n# Sign in\n```flowi\n```\n",
		Parts:  []flowi.NotebookPart{{Block: -1, Text: "# Sign in\n"}, {Block: 0, Saved: "> ✓ 200"}},
		Blocks: []flowi.NotebookBlock{{Index: 0, Name: "login", Kind: "request", Target: "auth/login", Values: map[string]string{"email": "a@example.com"}, Expect: "200"}}}, nil
}

func (m *memoryNotebooks) NotebookMove(_ model.ID, from, to string) error {
	m.moved = [2]string{from, to}
	return m.err
}

func (m *memoryNotebooks) NotebookDuplicate(_ model.ID, name string) (string, error) {
	return name + "-copy", m.err
}

func (m *memoryNotebooks) NotebookDelete(_ model.ID, name string) error {
	m.deleted = name
	return m.err
}

func (m *memoryNotebooks) NotebookSave(model.ID, string, string, bool) error { return m.err }

func (m *memoryNotebooks) NotebookRun(ctx context.Context, _ model.ID, _, text string, o flowi.NotebookRunOptions) (flowi.NotebookRun, error) {
	m.ranOnly, m.ranEnv, m.ranText = o.Only, o.Env, text
	if m.hold {
		close(m.entered)
		<-ctx.Done()
	}
	return flowi.NotebookRun{Passed: 1, Failed: 1, Results: []flowi.NotebookBlockResult{
		{Index: 0, Status: "passed", Summary: "200 POST", HTTP: 200, Duration: 120 * time.Millisecond, Body: "{}", Lang: "json", Values: map[string]string{"token": "(redacted)", "subject": "u-1"},
			Checks: []flowi.NotebookCheck{{Name: "status == 200", Status: "passed"}}},
		{Index: 1, Status: "error", Summary: "nothing was sent", Problem: "no value for token"},
	}}, m.err
}

func (m *memoryNotebooks) NotebookHTML(name, _ string) string { return "<html>" + name }

func (m *memoryNotebooks) NotebookPreview(name, text string) flowi.NotebookPage {
	return flowi.NotebookPage{Name: name, Text: text, Parts: []flowi.NotebookPart{{Block: -1, Text: text}}}
}

func (m *memoryNotebooks) NotebookNeeds(_ model.ID, text, _, _ string, _ int) ([]flowi.NotebookNeed, error) {
	m.needsText = text
	return []flowi.NotebookNeed{{Name: "token", Where: "a header", Suggest: []string{"{{blocks.login.token}}"}}}, m.err
}

func (m *memoryNotebooks) NotebookSetBlock(text string, _ int, e flowi.NotebookBlockEdit) (string, error) {
	m.edited = e
	return text + "+set", m.err
}

func (m *memoryNotebooks) NotebookAddStep(_ model.ID, text string, after int, s flowi.NotebookStep) (string, int, error) {
	m.edited = flowi.NotebookBlockEdit{Kind: s.Kind, Target: s.Target}
	return text + "+added", after + 1, m.err
}

func (m *memoryNotebooks) NotebookRemoveBlock(text string, _ int) (string, error) {
	return text + "+removed", m.err
}

func (m *memoryNotebooks) NotebookNew(_ model.ID, name, _ string, _ flowi.NotebookStyle, _ []flowi.NotebookStep) (flowi.NotebookPage, error) {
	return flowi.NotebookPage{Name: name}, m.err
}

func notebooksFixture(t *testing.T, mem *memoryNotebooks) (*bridge.App, *published) {
	t.Helper()
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), pub.emit, bridge.WithNotebooks(mem))
	app.Start(t.Context())
	return app, pub
}

// Before: n/a. A notebook could be read and run only from the command line.
func TestNotebooksService_State_Given_a_collection_Then_its_notebooks_and_what_a_block_can_run_are_listed(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{})

	v := app.Notebooks().State()

	if len(v.Scopes) != 1 || len(v.Scopes[0].Notebooks) != 1 || v.Scopes[0].Notebooks[0].Problems != 1 || len(v.Scopes[0].Targets) != 3 || len(v.Styles) != 3 {
		t.Fatalf("view %+v", v)
	}
	if v.Scopes[0].Targets[0].Method != "POST" {
		t.Errorf("targets %+v", v.Scopes[0].Targets)
	}
	// Before: the verb of a request that is not plain HTTP was left out, so a GraphQL request showed a grey REQ in the picker.
	if got := v.Scopes[0].Targets[2].Method; got != "GQL" {
		t.Errorf("a GraphQL request says %q, want GQL", got)
	}
}

// notebookTargetOf is a request of the given version, as the library lists it for a block to run.
func notebookTargetOf(path string, v model.RequestVersion) flowi.NotebookTarget {
	return flowi.NotebookTarget{Kind: "request", ID: model.ID("R-" + path), Path: path, Name: path, Method: v.Method, Version: v}
}

func TestNotebooksService_State_Given_requests_of_every_kind_Then_each_target_says_the_verb_the_tree_lists_it_with(t *testing.T) {
	// Before: n/a for the kinds below. Only HTTP and GraphQL were tried, and the verb of every request that is not plain HTTP
	// was left out, so a pill read REQ for gRPC, WebSocket, MQTT and database requests as well.
	cases := []struct {
		name string
		v    model.RequestVersion
		want string
	}{
		{"http get", model.RequestVersion{Method: "GET"}, "GET"},
		{"http post", model.RequestVersion{Method: "POST"}, "POST"},
		{"graphql", model.RequestVersion{Method: "POST", Body: model.Body{GraphQL: &model.GraphQL{Query: "{ a }"}}}, "GQL"},
		{"grpc", model.RequestVersion{GRPC: &model.GRPC{}}, "GRPC"},
		{"websocket", model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolWS}}, "WS"},
		{"server-sent events", model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolSSE}}, "SSE"},
		{"mqtt", model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolMQTT}}, "MQTT"},
		{"kafka", model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolKafka}}, "KAFKA"},
		{"service bus", model.RequestVersion{Async: &model.Async{Protocol: model.ProtocolServiceBus}}, "BUS"},
		{"database", model.RequestVersion{Dataset: &model.Dataset{Driver: "postgres"}}, "POSTGRES"},
		{"a database with no driver yet", model.RequestVersion{Dataset: &model.Dataset{}}, "SQL"},
	}
	var targets []flowi.NotebookTarget
	for _, c := range cases {
		targets = append(targets, notebookTargetOf(c.name, c.v))
	}
	targets = append(targets, flowi.NotebookTarget{Kind: "flow", ID: "F1", Path: "checkout", Name: "Checkout"})
	app, _ := notebooksFixture(t, &memoryNotebooks{targets: targets})

	got := app.Notebooks().State().Scopes[0].Targets

	for i, c := range cases {
		if got[i].Path != c.name || got[i].Method != c.want {
			t.Errorf("%s: pill says %q, want %q", c.name, got[i].Method, c.want)
		}
	}
	if flow := got[len(cases)]; flow.Kind != "flow" || flow.Method != "" {
		t.Errorf("a flow has no verb: %+v", flow)
	}
}

func TestNotebooksService_Open_Given_a_block_that_runs_a_graphql_request_Then_the_block_carries_its_verb(t *testing.T) {
	// Before: the block of a GraphQL request was given no verb and the page wrote REQ in its header.
	mem := &memoryNotebooks{targets: []flowi.NotebookTarget{notebookTargetOf("auth/login", model.RequestVersion{Method: "POST", Body: model.Body{GraphQL: &model.GraphQL{Query: "{ a }"}}})}}
	app, _ := notebooksFixture(t, mem)
	scope := string(vmtest.SampleCollection().Manifest.ID)

	v, err := app.Notebooks().Open(scope, "sign-in")

	if err != nil || len(v.Blocks) != 1 || v.Blocks[0].Method != "GQL" {
		t.Fatalf("blocks %+v, %v", v.Blocks, err)
	}
}

func TestNotebooksService_Open_Given_a_notebook_Then_the_page_comes_with_its_title_parts_and_blocks_named_for_what_they_run(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{})
	scope := string(vmtest.SampleCollection().Manifest.ID)

	v, err := app.Notebooks().Open(scope, "sign-in")

	if err != nil {
		t.Fatal(err)
	}
	if v.Title != "Sign in" || len(v.Parts) != 2 || v.Parts[1].Saved != "> ✓ 200" || len(v.Blocks) != 1 || v.Blocks[0].Label != "Login" || v.Blocks[0].Method != "POST" || v.Blocks[0].Assert == nil {
		t.Errorf("page %+v", v)
	}
	// Before: what a block leaves was known only after a run, and its request's description was not shown.
	if g := v.Blocks[0].Gives; len(g) != 1 || g[0] != "token" || v.Blocks[0].Description != "Exchange a login for a token." {
		t.Errorf("gives %v, description %q", g, v.Blocks[0].Description)
	}
	// Before: a block could not say which row of the tree it runs, so its header could not open the request.
	if want := "r:" + scope + ":R1"; v.Blocks[0].Node != want {
		t.Errorf("node %q, want %q", v.Blocks[0].Node, want)
	}
}

func TestNotebooksService_Open_Given_no_such_notebook_Then_it_says_so_in_words(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{})

	_, err := app.Notebooks().Open("C1", "nope")

	if err == nil || err.Error() == "" {
		t.Errorf("err = %v", err)
	}
}

func TestNotebooksService_SetBlock_Given_a_form_with_empty_values_and_blank_checks_Then_only_what_was_filled_goes_into_the_text_and_nothing_is_announced(t *testing.T) {
	// Before: every edit wrote the file and announced it, so a change could not be left unsaved or undone.
	mem := &memoryNotebooks{}
	app, pub := notebooksFixture(t, mem)

	got, err := app.Notebooks().SetBlock("page", 0, bridge.NotebookBlockForm{Name: " login ", Kind: "request", Target: "auth/login",
		Values: map[string]string{"email": "a@example.com", "": "x", "code": ""}, Expect: " 201 ", Assert: []string{"status == 201", "  ", ""}})

	if err != nil || got != "page+set" {
		t.Fatalf("got %q, err %v", got, err)
	}
	e := mem.edited
	if e.Name != "login" || e.Expect != "201" || !slices.Equal(e.Assert, []string{"status == 201"}) || len(e.Values) != 1 || e.Values["email"] != "a@example.com" {
		t.Errorf("edit %+v", e)
	}
	if slices.Contains(pub.names, "notebooks") {
		t.Errorf("an edit that writes nothing was announced: %v", pub.names)
	}
}

func TestNotebooksService_SetBlock_Given_a_block_that_would_not_run_Then_the_reason_is_returned(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{err: errors.New("assert \"status ==\": unexpected end")})

	_, err := app.Notebooks().SetBlock("page", 0, bridge.NotebookBlockForm{Kind: "request", Target: "auth/login"})

	if err == nil || err.Error() != "assert \"status ==\": unexpected end" {
		t.Errorf("err = %v", err)
	}
}

func TestNotebooksService_AddStep_Given_a_request_Then_the_text_has_a_block_for_it_after_the_chosen_one_and_its_index_comes_back(t *testing.T) {
	mem := &memoryNotebooks{}
	app, _ := notebooksFixture(t, mem)

	got, err := app.Notebooks().AddStep("C1", "page", 0, bridge.NotebookStepForm{Kind: "request", Target: "auth/login"})

	if err != nil || got.Index != 1 || got.Text != "page+added" || mem.edited.Target != "auth/login" {
		t.Errorf("got %+v err %v edited %+v", got, err, mem.edited)
	}
}

func TestNotebooksService_RemoveBlock_Given_a_page_Then_the_text_without_the_block_comes_back(t *testing.T) {
	app, _ := notebooksFixture(t, &memoryNotebooks{})

	got, err := app.Notebooks().RemoveBlock("page", 0)

	if err != nil || got != "page+removed" {
		t.Errorf("got %q err %v", got, err)
	}
}

func TestNotebooksService_Preview_Given_a_draft_Then_the_page_it_makes_comes_back_with_its_title(t *testing.T) {
	// Before: the page could be read only from its file, so Read could not show a draft that was typed and not saved.
	app, _ := notebooksFixture(t, &memoryNotebooks{})

	v, err := app.Notebooks().Preview("C1", "guides/start", "# A draft\n\nWords.\n")

	if err != nil || v.Title != "A draft" || v.Name != "guides/start" || len(v.Parts) != 1 {
		t.Errorf("page %+v err %v", v, err)
	}
}

func TestNotebooksService_Needs_Given_a_draft_Then_the_draft_text_is_what_is_asked_about(t *testing.T) {
	mem := &memoryNotebooks{}
	app, _ := notebooksFixture(t, mem)

	got, err := app.Notebooks().Needs("C1", "the draft", "request", "auth/verify", -1)

	if err != nil || mem.needsText != "the draft" || len(got) != 1 || got[0].Suggest[0] != "{{blocks.login.token}}" {
		t.Errorf("got %+v err %v asked of %q", got, err, mem.needsText)
	}
}

func TestNotebooksService_Run_Given_some_blocks_Then_only_they_run_in_the_chosen_environment_and_the_results_carry_what_the_page_shows(t *testing.T) {
	mem := &memoryNotebooks{}
	app, _ := notebooksFixture(t, mem)

	v, err := app.Notebooks().Run("C1", "sign-in", "the draft", "staging", []int{0}, true)

	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(mem.ranOnly, []int{0}) || mem.ranEnv != "staging" || mem.ranText != "the draft" || v.Passed != 1 || v.Failed != 1 || len(v.Results) != 2 {
		t.Fatalf("ran %v in %q: %+v", mem.ranOnly, mem.ranEnv, v)
	}
	r := v.Results[0]
	if r.Millis != 120 || r.Body != "{}" || len(r.Checks) != 1 || len(r.Values) != 2 || r.Values[0].Name != "subject" || v.Results[1].Problem == "" {
		t.Errorf("result %+v", r)
	}
}

func TestNotebooksService_Run_Given_a_run_going_Then_a_second_is_refused_and_Stop_ends_the_first(t *testing.T) {
	mem := &memoryNotebooks{hold: true, entered: make(chan struct{})}
	app, _ := notebooksFixture(t, mem)
	type outcome struct {
		v   bridge.NotebookRunView
		err error
	}
	first := make(chan outcome, 1)
	go func() {
		v, err := app.Notebooks().Run("C1", "sign-in", "", "", nil, false)
		first <- outcome{v, err}
	}()
	<-mem.entered

	_, second := app.Notebooks().Run("C1", "sign-in", "", "", nil, false)
	app.Notebooks().StopRun()

	if second == nil {
		t.Error("a second run was allowed while the first was going")
	}
	select {
	case got := <-first:
		if !got.v.Cancelled {
			t.Errorf("the stopped run does not say so: %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Stop did not end the run")
	}
}

func TestNotebooksService_Given_no_notebooks_backend_Then_it_lists_nothing_and_says_why_for_the_rest(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	_, err := app.Notebooks().Open("C1", "x")

	if v := app.Notebooks().State(); len(v.Scopes) != 0 || err == nil {
		t.Errorf("view %+v, err %v", v, err)
	}
}

func TestNotebooksService_Move_Duplicate_Delete_Given_a_notebook_Then_each_reaches_the_library_and_announces_the_change(t *testing.T) {
	// Before: a notebook could not be renamed, moved, copied or deleted from the window.
	mem := &memoryNotebooks{}
	app, pub := notebooksFixture(t, mem)
	scope := string(vmtest.SampleCollection().Manifest.ID)

	moveErr := app.Notebooks().Move(scope, "sign-in", " guides/sign-in ")
	copied, dupErr := app.Notebooks().Duplicate(scope, "sign-in")
	delErr := app.Notebooks().Delete(scope, "sign-in")

	if moveErr != nil || dupErr != nil || delErr != nil {
		t.Fatalf("%v %v %v", moveErr, dupErr, delErr)
	}
	if mem.moved != [2]string{"sign-in", "guides/sign-in"} || copied != "sign-in-copy" || mem.deleted != "sign-in" {
		t.Errorf("moved %v, copied %q, deleted %q", mem.moved, copied, mem.deleted)
	}
	if pub.last["notebooks"] == nil {
		t.Error("the notebooks were not announced")
	}
}

func TestTrashService_Restore_Given_a_notebook_window_Then_the_notebooks_list_is_announced_again(t *testing.T) {
	// Before: a notebook put back from the Trash stayed out of the sidebar's Notebooks section until the window was reloaded.
	app, pub := notebooksFixture(t, &memoryNotebooks{})
	pub.last = map[string]any{}

	_, _ = app.Trash().Restore("trash-1")

	if pub.last["notebooks"] == nil {
		t.Error("the notebooks were not announced after a restore")
	}
}

func TestNotebooksService_SetBlock_Given_a_number_Then_it_is_passed_on_and_one_that_is_no_number_is_refused(t *testing.T) {
	// Before: a block had no number of its own.
	mem := &memoryNotebooks{}
	app, _ := notebooksFixture(t, mem)
	form := bridge.NotebookBlockForm{Kind: "request", Target: "auth/login"}

	form.Number = " 4 "
	_, err := app.Notebooks().SetBlock("page", 0, form)
	if err != nil || mem.edited.Number != 4 {
		t.Fatalf("number %d, err %v", mem.edited.Number, err)
	}
	for _, bad := range []string{"0", "-1", "four"} {
		form.Number = bad
		if _, err := app.Notebooks().SetBlock("page", 0, form); err == nil || !strings.Contains(err.Error(), "whole number") {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}
