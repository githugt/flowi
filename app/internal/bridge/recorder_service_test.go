// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/bridge"
	flowi "github.com/githugt/flowi/lib"
)

func waitRecorder(t *testing.T, app *bridge.App, state string) bridge.RecorderView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v := app.Recorder().State()
		if v.State == state {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("the recorder is %q, want %q (error %q)", v.State, state, v.Error)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Before: "Save into" offered only collections that were saved to a folder, and the folder was a separate box.
func TestRecorder_State_Given_a_workspace_Then_one_choice_names_the_collection_and_the_folder_and_the_built_in_rules_are_there(t *testing.T) {
	app, _, _ := runShop(t)
	v := app.Recorder().State()
	if v.State != "idle" || v.Form.Addr != "127.0.0.1:8787" || len(v.Places) < 2 {
		t.Fatalf("view = %+v", v)
	}
	if top := v.Places[0]; top.Depth != 0 {
		t.Errorf("first place = %+v, want a collection", top)
	}
	last := v.Places[1]
	if !strings.HasSuffix(last.Label, " / recorded (new folder)") || v.Form.Place != last.Row {
		t.Errorf("places %+v, default %q: want the collection's new recorded folder offered and chosen when there is one collection", v.Places, v.Form.Place)
	}
	if len(v.Rules) != 2 || v.Rules[0].Label != "CORS preflight" || v.Rules[1].Label != "Static files" {
		t.Errorf("rules = %+v, want the two built-ins", v.Rules)
	}
	if v.Calls == nil || v.Requests == nil || v.Ignored == nil {
		t.Error("lists must be empty, not null, for the window")
	}
}

func TestRecorder_Given_a_recording_Then_the_view_shows_calls_requests_and_ignored_and_keep_writes_them(t *testing.T) {
	app, b, _ := runShop(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1}`)
	}))
	t.Cleanup(up.Close)
	form := app.Recorder().State().Form
	form.Addr, form.Upstream, form.Examples = "127.0.0.1:0", up.URL, true

	app.Recorder().Start(form)
	v := waitRecorder(t, app, "recording")
	for _, p := range []string{"/pets/1", "/pets/2", "/health"} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+v.Addr+p, nil)
		req.Header.Set("Authorization", "Bearer fake-token")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	if msg := app.Recorder().SetRules(append(v.Rules, bridge.RecRule{Kind: "path", Op: "starts", Value: "/health"})); msg != "" {
		t.Fatalf("rules refused: %s", msg)
	}
	deadline := time.Now().Add(5 * time.Second)
	for app.Recorder().State().Counts.Calls < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	v = app.Recorder().State()
	if v.Counts.Calls != 3 || v.Counts.Requests != 1 || v.Counts.Ignored != 1 || len(v.Calls) != 3 || v.Calls[0].Path != "/health" {
		t.Fatalf("counts %+v calls %+v", v.Counts, v.Calls)
	}
	if len(v.Requests) != 1 || v.Requests[0].Name != "Get a pet" || v.Requests[0].Calls != 2 || v.Requests[0].NameFrom != "rule" {
		t.Fatalf("requests = %+v", v.Requests)
	}
	if len(v.Ignored) != 1 || v.Ignored[0].Reason != "Path starts with /health" || !v.Ignored[0].CanAdd {
		t.Fatalf("ignored = %+v", v.Ignored)
	}
	if d := app.Recorder().Call(v.Calls[2].Seq); d.Method != "GET" || d.ResBody != `{"id":1}` || d.URL == "" {
		t.Errorf("detail = %+v", d)
	}

	app.Recorder().Edit([]string{v.Requests[0].Key}, bridge.RecEdit{Name: ptr("Fetch a pet")})
	app.Recorder().Stop()
	review := waitRecorder(t, app, "review")
	if !slices.Equal(review.Credentials, []string{"authorization"}) {
		t.Errorf("credentials offered = %v, want authorization", review.Credentials)
	}
	app.Recorder().Keep(nil, "", "local")
	v = waitRecorder(t, app, "idle")
	if v.Kept == nil || v.Kept.Environment != "local" || !slices.Equal(v.Kept.Secrets, []string{"authorization"}) {
		t.Errorf("kept secrets = %+v, want authorization stored in local", v.Kept)
	}
	if got := b.KeptRecordings[0].Requests[0].Path; !strings.HasPrefix(got, "recorded/") {
		t.Errorf("request path %q, want it under the folder the place named", got)
	}
	if !slices.Contains(b.CallLog(), "KeepRecording C1") {
		t.Errorf("the place the form chose was not turned into its collection: %v", b.CallLog())
	}
	if v.Kept == nil || v.Kept.Requests != 1 || v.Kept.Examples != 1 || len(b.KeptRecordings) != 1 || b.KeptRecordings[0].Requests[0].Name != "Fetch a pet" {
		t.Fatalf("kept %+v, backend got %d results", v.Kept, len(b.KeptRecordings))
	}
}

func TestRecorder_SetRules_Given_a_rule_that_cannot_be_used_Then_the_message_comes_back(t *testing.T) {
	app, _, _ := runShop(t)
	if msg := app.Recorder().SetRules([]bridge.RecRule{{Kind: "path", Op: "starts", Value: "health"}}); msg == "" {
		t.Error("a path without a leading slash should be refused with a message")
	}
}

func ptr(s string) *string { return &s }

// Before: the setup offered the first three APIs in the order the saved requests were found, Flowi's own replayer
// among them, so with many requests it was a list of noise.
func TestRecorder_State_Given_many_APIs_Then_they_are_listed_most_used_first_without_Flowis_own_addresses(t *testing.T) {
	app, b, _ := runShop(t)
	b.Mu.Lock()
	b.ForwardTargetList = []flowi.ForwardTarget{
		{Base: "https://rare.test", Requests: 1},
		{Base: "http://127.0.0.1:8525", Requests: 9},
		{Base: "http://localhost:8787", Requests: 4},
		{Base: "https://busy.test", Requests: 7},
		{Base: "{{host}}", Problem: "no value", Requests: 8},
		{Base: "http://localhost:9000", Requests: 2},
	}
	b.Mu.Unlock()

	v := app.Recorder().State()

	var got []string
	for _, u := range v.Upstreams {
		got = append(got, u.URL)
	}
	want := []string{"https://busy.test", "http://localhost:9000", "https://rare.test"}
	if !slices.Equal(got, want) {
		t.Errorf("upstreams = %v, want %v (most used first; the replayer, the recorder and the unresolved one left out)", got, want)
	}
	if v.Upstreams[0].Requests != 7 {
		t.Errorf("the first one counts %d requests, want 7", v.Upstreams[0].Requests)
	}
}

// Before: calls to one endpoint that sent different things were folded into one request that kept the first body, and
// there was nothing to choose between two requests for one endpoint.
func TestRecorder_Given_two_looks_at_one_endpoint_Then_the_view_has_a_base_and_a_member_whose_action_and_base_can_change(t *testing.T) {
	app, b, _ := runShop(t)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1}`)
	}))
	t.Cleanup(up.Close)
	form := app.Recorder().State().Form
	form.Addr, form.Upstream = "127.0.0.1:0", up.URL
	app.Recorder().Start(form)
	v := waitRecorder(t, app, "recording")
	for _, body := range []string{`{"priority":"normal"}`, `{"priority":"vip"}`} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, "http://"+v.Addr+"/orders", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
	}
	for deadline := time.Now().Add(5 * time.Second); app.Recorder().State().Counts.Calls < 2; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the calls were not held")
		}
	}
	v = app.Recorder().State()
	if len(v.Requests) != 2 || !v.Requests[0].Base || v.Requests[1].Base || v.Requests[1].Variation != 1 || v.Requests[1].Why != "priority: normal → vip" || v.Requests[1].Action != "leave" {
		t.Fatalf("requests = %+v", v.Requests)
	}
	if v.Counts.Requests != 1 {
		t.Errorf("counted %d requests, want 1", v.Counts.Requests)
	}

	scenario := "scenario"
	app.Recorder().Edit([]string{v.Requests[1].Key}, bridge.RecEdit{Action: &scenario})
	app.Recorder().SetBase(v.Requests[1].Key)
	v = app.Recorder().State()
	if v.Requests[0].Base || !v.Requests[1].Base {
		t.Fatalf("after SetBase: %+v", v.Requests)
	}
	app.Recorder().Stop()
	waitRecorder(t, app, "review")
	b.Mu.Lock()
	b.ChangeLines = []string{"body is replaced"}
	b.Mu.Unlock()
	if changes := app.Recorder().Changes(nil, ""); len(changes) != 1 || changes[0].Action != "scenario" || len(changes[0].Lines) != 1 {
		t.Errorf("changes = %+v, want the scenario said in words", changes)
	}
}
