// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// thing is an API whose answer to GET /thing can change, to make a response drift from what was learned.
type thing struct {
	mode atomic.Value // "", "new" or "missing"
	hits atomic.Int32 // how many requests reached it
	srv  *httptest.Server
}

func newThing(t *testing.T) *thing {
	t.Helper()
	th := &thing{}
	th.mode.Store("")
	th.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		th.hits.Add(1)
		doc := map[string]any{"id": "t-1", "owner": map[string]any{"name": "ada"}}
		switch th.mode.Load().(string) {
		case "new":
			doc["plan"] = "pro"
		case "missing":
			delete(doc, "owner")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(doc)
	}))
	t.Cleanup(th.srv.Close)
	return th
}

// addThingRequest saves a request that calls the API at url, and returns its path.
func (fx dbgFx) addThingRequest(path, url string) {
	fx.t.Helper()
	col := fx.w.Collections().List()[0].Manifest.ID
	target, err := fx.w.Requests().New(col, path)
	if err != nil {
		fx.t.Fatal(err)
	}
	r := requestOf(fx.t, fx.w, target)
	v := model.RequestVersion{Label: r.Versions[0].Label, Method: "GET", URL: url, Assert: []string{"status == 200"}}
	r.Versions[0], r.Default = v, ""
	if err := fx.w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		fx.t.Fatal(err)
	}
}

func failureOf(t *testing.T, f *mcp.Failure, code string) {
	t.Helper()
	if f == nil || string(f.Code) != code {
		t.Fatalf("want a %s failure, got %+v", code, f)
	}
}

func TestMCPValidate_Given_a_clean_collection_Then_it_is_ok_with_no_problem_and_no_secret(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	out := fx.ok("flowi_validate", `{}`)

	if out["ok"] != true || out["errors"] != float64(0) {
		t.Errorf("a collection that validates: %v", out)
	}
	if _, more := out["next_cursor"]; more {
		t.Errorf("a short list must not page: %v", out)
	}
	if text, _ := fx.call("flowi_validate", `{}`); strings.Contains(text, dbgSecretSentinel) {
		t.Errorf("the secret is in the output: %s", text)
	}
}

func TestMCPValidate_Given_errors_and_warnings_Then_errors_come_first_with_file_and_line_and_the_list_pages(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	stale := fx.requestNode("stale", "probe/echo")
	stale.Request.Request.Path = "old/echo" // a path hint that is out of date: a warning
	broken := model.Node{ID: "broken", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "01JA0000000000000000NOPE00", Path: "probe/gone"}}}
	fx.addFlow("quality/problems", []model.Node{stale, broken})

	all := fx.ok("flowi_validate", `{}`)
	first := fx.ok("flowi_validate", `{"limit":1}`)
	second := fx.ok("flowi_validate", `{"limit":1,"cursor":"1"}`)

	problems := all["problems"].([]any)
	if all["ok"] != false || all["errors"].(float64) < 1 || len(problems) < 2 {
		t.Fatalf("a flow that points at a request that does not exist must fail the validation: %v", all)
	}
	if sev := problems[0].(map[string]any)["severity"]; sev != "error" {
		t.Errorf("an error must come before a warning: %v", problems)
	}
	if file := problems[0].(map[string]any)["file"]; file == nil || file == "" {
		t.Errorf("a problem names its file: %v", problems[0])
	}
	if first["next_cursor"] != "1" || len(first["problems"].([]any)) != 1 || first["omitted"] == nil {
		t.Errorf("the first page: %v", first)
	}
	if got := second["problems"].([]any); len(got) != 1 || got[0].(map[string]any)["message"] != problems[1].(map[string]any)["message"] {
		t.Errorf("the second page must be the second problem: %v", second)
	}
}

func TestMCPValidate_Given_a_cursor_the_list_did_not_give_Then_invalid_arguments_says_how_to_start_again(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	for _, cursor := range []string{"abc", "-1", "999"} {
		_, f := fx.call("flowi_validate", `{"cursor":"`+cursor+`"}`)

		failureOf(t, f, "invalid_arguments")
		if !strings.Contains(mustJSON(f), "leave cursor out") {
			t.Errorf("cursor %q: %s", cursor, mustJSON(f))
		}
	}
}

func TestMCPImpact_Given_a_request_a_flow_uses_Then_the_flow_is_in_the_report_and_no_secret_is_shown(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("quality/uses-echo", []model.Node{fx.requestNode("e", "probe/echo", model.KeyValue{Key: "n", Value: "1"})})

	out := fx.ok("flowi_impact", `{"request":"probe/echo"}`)

	text := mustJSON(out)
	if _, ok := out["report"]; !ok || !strings.Contains(text, "quality/uses-echo") {
		t.Errorf("the flow that uses the request is not in the report: %s", text)
	}
	if strings.Contains(text, dbgSecretSentinel) {
		t.Errorf("the secret is in the output: %s", text)
	}
}

func TestMCPImpact_Given_a_misspelled_request_Then_not_found_names_the_nearest_and_the_search(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	text, f := fx.call("flowi_impact", `{"request":"probe/ecoh"}`)

	failureOf(t, f, "not_found")
	if !strings.Contains(text, "probe/echo") || !strings.Contains(mustJSON(f.Next), "flowi_find") {
		t.Errorf("no nearest name or no way to search: %s %+v", text, f.Next)
	}
}

func TestMCPImpact_Given_a_version_the_request_does_not_have_Then_it_is_a_failure_not_an_empty_report(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	text, f := fx.call("flowi_impact", `{"request":"probe/echo","version":"99"}`)

	if f == nil {
		t.Fatalf("an unknown version gave a report: %s", text)
	}
}

func TestMCPDrift_Given_a_read_only_server_Then_update_is_refused_and_the_schemas_are_untouched(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	th := newThing(t)
	fx.addThingRequest("quality/thing", th.srv.URL+"/thing")
	fx.addFlow("quality/watch", []model.Node{fx.requestNode("t", "quality/thing")})

	root := fx.w.Collections().List()[0].Root
	before := snapshotTree(t, root)

	text, f := fx.call("flowi_drift", `{"flow":"quality/watch","update":true}`)

	failureOf(t, f, "read_only")
	if !strings.Contains(text, "--allow-writes") {
		t.Errorf("the refusal must say how the person allows it: %s", text)
	}
	if after := snapshotTree(t, root); after != before || th.hits.Load() != 0 {
		t.Errorf("a refused update changed files or sent %d requests", th.hits.Load())
	}
}

func TestMCPDrift_Given_an_environment_that_is_not_allowed_or_a_flow_that_is_misspelled_Then_nothing_is_sent_and_the_failure_helps(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowEnvs: []string{"local"}})
	th := newThing(t)
	fx.addThingRequest("quality/thing", th.srv.URL+"/thing")
	fx.addFlow("quality/watch", []model.Node{fx.requestNode("t", "quality/thing")})

	envText, envFailure := fx.call("flowi_drift", `{"flow":"quality/watch","env":"staging"}`)
	flowText, flowFailure := fx.call("flowi_drift", `{"flow":"quality/wacth"}`)

	failureOf(t, envFailure, "out_of_scope")
	if !strings.Contains(envText, "local") {
		t.Errorf("the allowed environments are not named: %s", envText)
	}
	failureOf(t, flowFailure, "not_found")
	if !strings.Contains(flowText, "quality/watch") || !strings.Contains(mustJSON(flowFailure.Next), "flowi_find") {
		t.Errorf("the nearest flow is not named: %s", flowText)
	}
	if th.hits.Load() != 0 {
		t.Errorf("%d requests went out", th.hits.Load())
	}
}

func TestMCPDrift_Given_a_response_that_changed_since_learning_Then_it_is_reported_and_update_makes_it_the_baseline(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowWrites: true})
	th := newThing(t)
	fx.addThingRequest("quality/thing", th.srv.URL+"/thing")
	fx.addFlow("quality/watch", []model.Node{fx.requestNode("t", "quality/thing")})
	fx.ok("flowi_run_flow", `{"flow":"quality/watch"}`) // learns the schema: the server may write
	clean := fx.ok("flowi_drift", `{"flow":"quality/watch"}`)
	th.mode.Store("missing")

	drifted := fx.ok("flowi_drift", `{"flow":"quality/watch"}`)
	accepted := fx.ok("flowi_drift", `{"flow":"quality/watch","update":true}`)
	again := fx.ok("flowi_drift", `{"flow":"quality/watch"}`)

	if strings.Contains(mustJSON(clean), `"missing"`) {
		t.Errorf("an API that did not change has no drift: %v", clean)
	}
	if !strings.Contains(mustJSON(drifted), "owner") || !strings.Contains(mustJSON(drifted), "missing") {
		t.Errorf("the field that is gone is not reported: %v", drifted)
	}
	if accepted["accepted_changes"] == nil || accepted["accepted_changes"].(float64) < 1 {
		t.Errorf("update must say how many changes it accepted: %v", accepted)
	}
	if strings.Contains(mustJSON(again), `"missing"`) {
		t.Errorf("after accepting, the same API has no drift: %v", again)
	}
}

func TestMCPDrift_Given_a_read_only_server_Then_a_check_reports_drift_but_changes_no_file(t *testing.T) {
	// Learn with a server that may write, then check with one that may not, over the same collection.
	writer := dbgFixture(t, MCPOptions{AllowWrites: true})
	th := newThing(t)
	writer.addThingRequest("quality/thing", th.srv.URL+"/thing")
	writer.addFlow("quality/watch", []model.Node{writer.requestNode("t", "quality/thing")})
	writer.ok("flowi_run_flow", `{"flow":"quality/watch"}`)
	reader, err := newMCPTools(writer.w, MCPOptions{AllowEnvs: []string{AllEnvs}})
	if err != nil {
		t.Fatal(err)
	}
	root := writer.w.Collections().List()[0].Root
	before := snapshotTree(t, root)
	th.mode.Store("new")

	var drift mcp.Tool
	for _, tl := range reader.tools() {
		if tl.Name == "flowi_drift" {
			drift = tl
		}
	}
	res, err := drift.Handler(t.Context(), json.RawMessage(`{"flow":"quality/watch"}`))

	if err != nil || !strings.Contains(res.Text, "plan") {
		t.Fatalf("the new field is not reported: %v %s", err, res.Text)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("a drift check on a read-only server changed files:\nbefore %s\nafter  %s", before, after)
	}
	if !drift.ReadOnly || !drift.Idempotent {
		t.Errorf("on a read-only server flowi_drift must say it is read-only and idempotent: %+v", drift)
	}
}

// snapshotTree is the names and sizes of the files under root, to tell that nothing was written.
func snapshotTree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		b.WriteString(p + ":" + hex.EncodeToString(sum[:8]) + ";")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// Before: the run could not reach the API and the answer listed no difference, which read as no drift.
func TestMCPDrift_Given_the_api_cannot_be_reached_Then_the_answer_says_the_check_is_incomplete(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowWrites: true})
	th := newThing(t)
	fx.addThingRequest("quality/thing", th.srv.URL+"/thing")
	fx.addFlow("quality/watch", []model.Node{fx.requestNode("t", "quality/thing")})
	fx.ok("flowi_run_flow", `{"flow":"quality/watch"}`)
	th.srv.Close()

	got := fx.ok("flowi_drift", `{"flow":"quality/watch"}`)

	if got["incomplete"] == nil {
		t.Fatalf("an outage is not said: %v", got)
	}
}
