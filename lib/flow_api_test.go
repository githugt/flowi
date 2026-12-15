// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func userCreation(t *testing.T, w *Workspace) (FlowTarget, model.Flow) {
	t.Helper()
	target, err := w.Flows().Find("user-creation", "")
	if err != nil {
		t.Fatal(err)
	}
	_, f, err := w.flowFor(target)
	if err != nil {
		t.Fatal(err)
	}
	return target, f
}

func TestFlowLayout_Given_no_file_Then_empty(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)

	l, diags, err := w.Flows().Layout(target)

	if err != nil || len(diags) != 0 || len(l.Nodes) != 0 || l.Flow != f.ID {
		t.Fatalf("layout %+v %v %v", l, diags, err)
	}
}

func TestSaveFlowLayout_should_round_trip_and_drop_unknown_ids(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	l := model.Layout{Nodes: map[string]model.Point{"login": {X: 10, Y: -20}, "ghost": {X: 1, Y: 1}}, Collapsed: []string{"session", "ghost"}}

	err := w.Flows().SaveLayout(target, l)
	got, diags, loadErr := w.Flows().Layout(target)

	file := strings.TrimSuffix(f.File, ".arazzo.yaml") + ".layout.yaml"
	data, _ := os.ReadFile(file)
	if err != nil || loadErr != nil || len(diags) != 0 || got.Nodes["login"] != (model.Point{X: 10, Y: -20}) || len(got.Nodes) != 1 ||
		!slices.Equal(got.Collapsed, []string{"session"}) || got.Flow != f.ID {
		t.Fatalf("got %+v %v %v %v\n%s", got, diags, err, loadErr, data)
	}
}

func TestFlowLayout_Given_malformed_file_Then_diagnostic_not_error(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	file := strings.TrimSuffix(f.File, ".arazzo.yaml") + ".layout.yaml"
	if err := os.WriteFile(file, []byte("nodes: [oops\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	l, diags, err := w.Flows().Layout(target)

	if err != nil || len(diags) == 0 || len(l.Nodes) != 0 {
		t.Fatalf("layout %+v diags %v err %v", l, diags, err)
	}
}

func TestSaveFlow_should_write_canonical_and_reload(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	f.Description = "Edited on the canvas."

	err := w.Flows().Save(target, f, SaveOptions{})

	_, got, _ := w.flowFor(target)
	if err != nil || got.Description != "Edited on the canvas." {
		t.Fatalf("err %v got %q", err, got.Description)
	}
}

func TestSaveFlow_Given_comments_Then_FLW_WRITE_001(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	data, _ := os.ReadFile(f.File)
	if err := os.WriteFile(f.File, append([]byte("# mine\n"), data...), 0o644); err != nil {
		t.Fatal(err)
	}

	err := w.Flows().Save(target, f, SaveOptions{})

	if codes := codesOfErr(err); !slices.Equal(codes, []diag.Code{diag.CodeWriteDropsComments}) {
		t.Fatalf("got %v", err)
	}
}

func TestNewFlow_should_create_and_reject_bad_paths(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	target, err := w.Flows().New(c.Manifest.ID, "journeys/signup")
	_, bad := w.Flows().New(c.Manifest.ID, "../x")
	_, dup := w.Flows().New(c.Manifest.ID, "user-creation")

	_, f, findErr := w.flowFor(target)
	if err != nil || findErr != nil || f.Path != "journeys/signup" || len(f.Nodes) != 0 {
		t.Fatalf("err %v %v flow %+v", err, findErr, f)
	}
	if _, statErr := os.Stat(filepath.Join(c.Root, "flows", "journeys", "signup.arazzo.yaml")); statErr != nil {
		t.Fatal(statErr)
	}
	for _, e := range []error{bad, dup} {
		if codes := codesOfErr(e); !slices.Equal(codes, []diag.Code{diag.CodeWriteRequestPath}) {
			t.Fatalf("got %v", e)
		}
	}
}

func TestNodeCatalog_should_cover_every_node_type(t *testing.T) {
	cat := NodeCatalog()

	for _, typ := range model.NodeTypes() {
		i := slices.IndexFunc(cat, func(s NodeSpec) bool { return s.Type == string(typ) })
		if i < 0 || cat[i].Group == "" || cat[i].Summary == "" {
			t.Fatalf("missing or incomplete spec for %s: %+v", typ, cat)
		}
	}
	delay := cat[slices.IndexFunc(cat, func(s NodeSpec) bool { return s.Type == "delay" })]
	runTill := cat[slices.IndexFunc(cat, func(s NodeSpec) bool { return s.Type == "run_till" })]
	if !slices.ContainsFunc(delay.Params, func(p NodeParam) bool { return p.Name == "duration" && p.Kind == "text" && p.Required }) ||
		!slices.ContainsFunc(runTill.Params, func(p NodeParam) bool { return p.Name == "interval" && p.Kind == "duration" }) {
		t.Fatalf("delay %+v run_till %+v", delay.Params, runTill.Params)
	}
}

func TestNewUntitledFlow_should_pick_the_next_free_name_without_asking_for_a_path(t *testing.T) {
	w := demoWorkspace(t)
	flow, _ := onboardingFlow(t, w)

	first, err1 := w.Flows().NewUntitled(flow.Collection)
	second, err2 := w.Flows().NewUntitled(flow.Collection)

	if err1 != nil || err2 != nil {
		t.Fatalf("%v %v", err1, err2)
	}
	_, a, _ := w.flowFor(first)
	_, b, _ := w.flowFor(second)
	if a.Path != "untitled" || b.Path != "untitled-2" {
		t.Fatalf("paths %q %q", a.Path, b.Path)
	}
}

// Steps only Flowi can run are told to the person editing, not raised by
// Validate: the example flows are full of them and must stay clean.
func TestFlowCompatibility_should_name_the_steps_other_Arazzo_tools_cannot_run(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Flows().Find("user-creation", "")

	got := w.Flows().Compatibility(target)

	if len(got) == 0 {
		t.Fatal("the example flow has Flowi-only steps")
	}
	for _, d := range got {
		if d.Code != diag.CodeArazzoCustom || d.Severity != diag.SeverityWarning || d.Pos.Line == 0 || !strings.HasSuffix(d.File, "user-creation.arazzo.yaml") {
			t.Fatalf("diagnostic %+v", d)
		}
	}
	if diags := w.Maintenance().Validate(); slices.ContainsFunc(diags, func(d diag.Diagnostic) bool { return d.Code == diag.CodeArazzoCustom }) {
		t.Fatal("Validate raises the custom-step warning")
	}
}

func TestFlowCompatibility_should_name_what_an_async_step_loses_in_arazzo(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	req := saveAsync(t, w, "rpc/ask", &model.Async{Protocol: "ws", Server: "ws://h", Channel: "c",
		Send: &model.AsyncSend{}, Receive: &model.AsyncReceive{Match: "body.ok"}})
	flow, err := w.Flows().New(c.Manifest.ID, "ask-flow")
	if err != nil {
		t.Fatal(err)
	}
	_, f, _ := w.flowFor(flow)
	f.Nodes = []model.Node{{ID: "ask", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: req.Request, Path: "rpc/ask"}}}}
	if err := w.Flows().Save(flow, f, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	got := w.Flows().Compatibility(flow)

	if len(got) != 2 || got[0].Code != diag.CodeArazzoLimit || got[1].Code != diag.CodeArazzoLimit {
		t.Fatalf("got %v", got)
	}
}

func TestFlowSource_should_show_the_draft_as_flow_text_and_as_the_arazzo_file(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	f.Outputs = append(f.Outputs, model.Output{Name: "added", Value: "1"}) // an unsaved edit

	src, err := w.Flows().Source(target, f)

	if err != nil || !strings.Contains(src.Flow, "added") || !strings.Contains(src.Flow, "nodes:") ||
		!strings.HasPrefix(src.File, "arazzo:") || !strings.Contains(src.File, "x-flowi-flow") {
		t.Fatalf("source %+v %v", src, err)
	}
}

func TestParseFlowSource_should_round_trip_what_FlowSource_shows(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	src, _ := w.Flows().Source(target, f)

	got, diags, err := w.Flows().ParseSource(target, src.Flow)

	if err != nil || len(diags) != 0 || len(got.Nodes) != len(f.Nodes) || got.ID != f.ID || got.File != f.File || got.Path != f.Path {
		t.Fatalf("got %+v %v %v", got, diags, err)
	}
}

func TestParseFlowSource_Given_broken_text_Then_diagnostics_and_no_error(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := userCreation(t, w)

	_, diags, err := w.Flows().ParseSource(target, "nodes: [oops\n")

	if err != nil || len(diags) == 0 {
		t.Fatalf("diags %v err %v", diags, err)
	}
}

func TestParseFlowSource_Given_unknown_key_Then_diagnostic(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := userCreation(t, w)

	_, diags, _ := w.Flows().ParseSource(target, "bogus: 1\nnodes: []\n")

	if len(diags) == 0 {
		t.Fatal("an unknown key should be reported")
	}
}

func TestCheckFlowDraft_should_report_what_is_wrong_with_the_flow_and_nothing_else(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	f.Nodes = append(f.Nodes, model.Node{ID: "ghost", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "01JZZZZZZZZZZZZZZZZZZZZZZZ"}}})
	before := w.Maintenance().Validate()

	// Act
	got := w.Flows().CheckDraft(target, f)

	// Assert
	if !slices.ContainsFunc(got, func(d diag.Diagnostic) bool { return d.Code == diag.CodeRefUnknownRequest }) {
		t.Fatalf("a step that calls a request that does not exist must be reported, got %v", got)
	}
	for _, d := range got {
		if d.File != f.File {
			t.Errorf("%v is about another file than the flow being edited", d)
		}
	}
	if len(w.Maintenance().Validate()) != len(before) {
		t.Error("checking a draft must not change the workspace")
	}
}

func TestCheckFlowDraft_Given_a_sound_flow_Then_nothing_is_reported(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)

	if got := w.Flows().CheckDraft(target, f); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

// Before: a save wrote over whatever was on disk, so a change made by an editor or git after the flow was opened was lost
// without a word.
func TestSaveFlow_Given_the_file_changed_since_it_was_loaded_When_saving_with_Expect_Then_FLW_WRITE_005_and_the_file_is_kept(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	loaded, err := w.Flows().Sum(target)
	if err != nil || loaded == "" {
		t.Fatalf("sum %q err %v", loaded, err)
	}
	data, _ := os.ReadFile(f.File)
	changed := strings.Replace(string(data), "\n", "\n\n", 1) // an outside edit, no comments added
	if err := os.WriteFile(f.File, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Description = "Mine."

	err = w.Flows().Save(target, f, SaveOptions{Expect: loaded})

	after, _ := os.ReadFile(f.File)
	if codes := codesOfErr(err); !slices.Equal(codes, []diag.Code{diag.CodeWriteChangedOnDisk}) || string(after) != changed {
		t.Fatalf("got %v, file kept: %v", err, string(after) == changed)
	}
}

func TestSaveFlow_Given_an_unchanged_file_or_no_Expect_Then_it_saves(t *testing.T) {
	w := demoWorkspace(t)
	target, f := userCreation(t, w)
	loaded, _ := w.Flows().Sum(target)
	f.Description = "First."
	first := w.Flows().Save(target, f, SaveOptions{Expect: loaded})
	stale := w.Flows().Save(target, f, SaveOptions{Expect: loaded}) // the first save changed the file: this one is stale
	overwrite := w.Flows().Save(target, f, SaveOptions{})           // no Expect: an overwrite on purpose

	if first != nil || overwrite != nil || !slices.Equal(codesOfErr(stale), []diag.Code{diag.CodeWriteChangedOnDisk}) {
		t.Fatalf("first %v stale %v overwrite %v", first, stale, overwrite)
	}
}

func TestFlowSource_Given_only_some_steps_Then_the_text_reads_back_as_those_steps_and_a_url_is_not_steps(t *testing.T) {
	// Before: the app copied steps to the clipboard through this text with nothing showing it holds up for a flow
	// that is only steps, or that a stray paste is refused.
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	target := FlowTarget{Collection: c.Manifest.ID, Flow: c.Flows[0].ID}
	some := model.Flow{Nodes: c.Flows[0].Nodes[:1]}

	text, err := w.Flows().Source(target, some)
	back, diags, readErr := w.Flows().ParseSource(target, text.Flow)
	_, junk, _ := w.Flows().ParseSource(target, "https://example.com/x")

	if err != nil || readErr != nil || diags.HasErrors() || len(back.Nodes) != 1 || back.Nodes[0].ID != some.Nodes[0].ID {
		t.Fatalf("text %q: read back %d nodes, %v, %v, %v", text.Flow, len(back.Nodes), diags, err, readErr)
	}
	if !junk.HasErrors() {
		t.Error("a url was read as steps")
	}
}

func TestParseFlowSnippet_Given_a_request_named_by_path_alone_Then_it_is_read_and_the_flow_text_form_refuses_it(t *testing.T) {
	// Before: steps copied for another collection name each request by path alone, but Flows.ParseSource insisted on an id.
	w := demoWorkspace(t)
	target, _ := userCreation(t, w)
	text := "id: " + string(target.Flow) + "\nnodes:\n  - id: call\n    type: request\n    request:\n      path: auth/login\n"

	got, diags, err := w.Flows().ParseSnippet(target, text)
	_, strict, _ := w.Flows().ParseSource(target, text)

	if err != nil || len(diags) != 0 || len(got.Nodes) != 1 || got.Nodes[0].Request.Request.Path != "auth/login" || got.Nodes[0].Request.Request.ID != "" {
		t.Fatalf("got %+v diags %v err %v", got.Nodes, diags, err)
	}
	if !strict.HasErrors() {
		t.Fatal("ParseFlowSource accepted a reference with no id")
	}
}
