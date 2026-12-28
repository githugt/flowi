// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

func recordedSession(t *testing.T, w *Workspace) *recording.Session {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(rw, `{"id":7,"name":"Rex"}`)
	}))
	t.Cleanup(up.Close)
	u, err := url.Parse(up.URL)
	if err != nil {
		t.Fatal(err)
	}
	id := w.Collections().List()[0].Manifest.ID
	s := recording.New(recording.Options{Upstream: u, Known: w.KnownEndpoints(id)})
	for _, p := range []string{"/pets/7", "/pets/8", "/pets"} {
		req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, p, nil)
		s.ServeHTTP(httptest.NewRecorder(), req)
	}
	return s
}

func TestKeepRecording_Given_a_session_Then_the_collection_gets_its_requests_and_examples(t *testing.T) {
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	s := recordedSession(t, w)

	res, diags := s.Keep(recording.KeepOptions{Folder: "recorded/pets", Examples: true, BaseURL: "{{env.base_url}}"})
	if diags.HasErrors() {
		t.Fatalf("keep: %v", diags)
	}
	kept, err := w.KeepRecording(id, res)
	if err != nil {
		t.Fatal(err)
	}
	if kept.Requests != 2 || kept.Examples != 2 {
		t.Fatalf("kept = %+v, want 2 requests and 2 examples", kept)
	}
	root := w.Collections().List()[0].Root
	for _, p := range kept.Paths {
		if _, err := filepath.Glob(filepath.Join(root, "requests", p+".req.yaml")); err != nil {
			t.Error(err)
		}
	}
	files, _ := filepath.Glob(filepath.Join(root, "requests", "recorded", "pets", "*", "*.req.yaml"))
	if len(files) != 2 {
		t.Fatalf("request files = %v, want 2", files)
	}

	// Keeping the same recording again writes nothing new.
	again, err := w.KeepRecording(id, res)
	if err != nil || again.Requests != 0 {
		t.Errorf("a second keep = %+v, %v; want no new requests", again, err)
	}
}

func TestKnownEndpoints_Given_requests_with_variables_Then_the_shape_of_the_path_is_compared(t *testing.T) {
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	known := w.KnownEndpoints(id)
	c := w.Collections().List()[0]
	if len(c.Requests) == 0 || len(c.Requests[0].Versions) == 0 {
		t.Fatal("the demo collection has requests")
	}
	v := c.Requests[0].Versions[0]
	tpl := shapeOf(pathOfURL(v.URL))
	if !known(v.Method, "anything", strings.ReplaceAll(tpl, "*", "{{id}}")) {
		t.Errorf("%s %s should be known", v.Method, tpl)
	}
	if known(v.Method, "anything", "/no/such/place/{{id}}") || known("DELETE", "x", "/definitely/not/here") {
		t.Error("an endpoint the collection does not have should not be known")
	}
	if known2 := w.KnownEndpoints("no-such-collection"); known2("GET", "x", tpl) {
		t.Error("an unknown collection knows nothing")
	}
}

func TestPathOfURL_and_shapeOf(t *testing.T) {
	for raw, want := range map[string]string{
		"{{env.base_url}}/orders/{{id}}?x=1": "/orders/{{id}}",
		"https://api.example.com/v1/orders":  "/v1/orders",
		"/orders":                            "/orders",
	} {
		if got := pathOfURL(raw); got != want {
			t.Errorf("pathOfURL(%q) = %q, want %q", raw, got, want)
		}
	}
	if shapeOf("/orders/{{id}}/items/{{item}}") != "/orders/*/items/*" {
		t.Error("variables should become *")
	}
}

func recordCalls(t *testing.T, w *Workspace, calls ...[3]string) *recording.Session {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(rw, `{"id":7,"name":"Rex"}`)
	}))
	t.Cleanup(up.Close)
	u, _ := url.Parse(up.URL)
	id := w.Collections().List()[0].Manifest.ID
	s := recording.New(recording.Options{Upstream: u, Known: w.KnownEndpoints(id), Saved: w.SavedEndpoints(id)})
	for _, c := range calls {
		req := httptest.NewRequestWithContext(context.Background(), c[0], c[1], strings.NewReader(c[2]))
		req.Header.Set("Content-Type", "application/json")
		s.ServeHTTP(httptest.NewRecorder(), req)
	}
	return s
}

func savedAt(t *testing.T, w *Workspace, path string) model.Request {
	t.Helper()
	for _, r := range w.Collections().List()[0].Requests {
		if r.Path == path {
			return r
		}
	}
	t.Fatalf("no request at %s", path)
	return model.Request{}
}

// Before: a recording of an endpoint the collection had was dropped without a word, and there was no way to keep it as an
// example, a version, a scenario, or to replace what the request sent.
func TestKeepRecording_Given_requests_the_collection_has_Then_a_recording_replaces_adds_a_version_or_a_scenario_and_can_be_undone(t *testing.T) {
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	first := recordCalls(t, w, [3]string{"POST", "/orders", `{"item":"mug","priority":"normal"}`})
	plan, _ := first.Plan(recording.KeepOptions{Folder: "rec"})
	if _, err := w.KeepRecording(id, plan.Result, plan.Changes...); err != nil {
		t.Fatal(err)
	}
	saved := plan.Requests[0].Path

	// A second recording of the endpoint: the saved request is the base and the call a member.
	act := func(action string) recording.Plan {
		s := recordCalls(t, w, [3]string{"POST", "/orders", `{"item":"mug","priority":"vip"}`})
		r := s.Requests()[0]
		if r.Saved == nil || r.Saved.Path != saved || r.Base {
			t.Fatalf("request = %+v, want a member of %s", r, saved)
		}
		s.Update([]string{r.Key}, recording.Patch{Action: &action})
		p, diags := s.Plan(recording.KeepOptions{Folder: "rec", Taken: []string{saved}})
		if diags.HasErrors() {
			t.Fatal(diags)
		}
		return p
	}

	// Scenario: the saved request gets a scenario holding the difference, and nothing else changes.
	p := act(recording.ActionScenario)
	kept, err := w.KeepRecording(id, p.Result, p.Changes...)
	if err != nil || len(kept.Scenarios) != 1 || kept.Scenarios[0] != "priority-vip" {
		t.Fatalf("kept = %+v, %v; want a scenario named priority-vip", kept, err)
	}
	if !strings.Contains(savedAt(t, w, saved).Versions[0].Body.JSON, "normal") {
		t.Error("a scenario changed the request")
	}

	// Version: another version with the recorded body.
	p = act(recording.ActionVersion)
	kept, err = w.KeepRecording(id, p.Result, p.Changes...)
	if err != nil || len(kept.AddedVersions) != 1 {
		t.Fatalf("kept = %+v, %v; want one added version", kept, err)
	}
	r := savedAt(t, w, saved)
	if len(r.Versions) != 2 || r.Versions[1].Label != "2" || !strings.Contains(r.Versions[1].Body.JSON, "vip") || r.Versions[1].Name != "priority vip" {
		t.Fatalf("versions = %+v", r.Versions)
	}
	if err := w.UndoChanges(id, kept.AppliedChanges); err != nil || len(savedAt(t, w, saved).Versions) != 1 {
		t.Errorf("undo of a version: %v, %d versions", err, len(savedAt(t, w, saved).Versions))
	}

	// Overwrite: the body is replaced, what the person wrote stays, and undoing puts it back.
	r = savedAt(t, w, saved)
	r.Versions[0].Docs = "Makes an order."
	if err := w.Requests().Save(RequestTarget{Collection: id, Request: r.ID}, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	p = act(recording.ActionOverwrite)
	kept, err = w.KeepRecording(id, p.Result, p.Changes...)
	if err != nil || len(kept.Overwritten) != 1 {
		t.Fatalf("kept = %+v, %v", kept, err)
	}
	after := savedAt(t, w, saved).Versions[0]
	if !strings.Contains(after.Body.JSON, "vip") || after.Docs != "Makes an order." {
		t.Errorf("after overwrite: body %q, docs %q", after.Body.JSON, after.Docs)
	}
	if err := w.UndoChanges(id, kept.AppliedChanges); err != nil || !strings.Contains(savedAt(t, w, saved).Versions[0].Body.JSON, "normal") {
		t.Errorf("undo of an overwrite: %v, %q", err, savedAt(t, w, saved).Versions[0].Body.JSON)
	}
}

func TestMergeRecorded_Given_a_recorded_call_Then_the_wire_is_replaced_and_what_the_person_wrote_stays(t *testing.T) {
	old := model.RequestVersion{
		Label: "1", Method: "GET", URL: "{{env.base_url}}/pets/{{id}}", Docs: "mine",
		Headers:   []model.KeyValue{{Key: "Authorization", Value: "{{secret.my_token}}"}, {Key: "X-Debug", Value: "1"}, {Key: "User-Agent", Value: "flowi"}},
		Variables: []model.KeyValue{{Key: "id", Value: "42"}},
	}
	rec := model.RequestVersion{
		Label: "1", Method: "GET", URL: "http://127.0.0.1:9911/pets/{{id}}",
		Query:     []model.KeyValue{{Key: "expand", Value: "owner"}},
		Headers:   []model.KeyValue{{Key: "Authorization", Value: "{{secret.authorization}}"}, {Key: "User-Agent", Value: "curl/8"}, {Key: "X-Trace", Value: "t"}},
		Variables: []model.KeyValue{{Key: "id", Value: "7"}},
	}
	got := MergeIncoming(old, rec, false)
	if literal := MergeIncoming(model.RequestVersion{URL: "https://api.test/pets/{{id}}"}, model.RequestVersion{URL: "{{env.base_url}}/pets/{{id}}"}, false); literal.URL != "https://api.test/pets/{{id}}" {
		t.Errorf("the host you have stays: %q", literal.URL)
	}
	if got.URL != "{{env.base_url}}/pets/{{id}}" || got.Docs != "mine" || len(got.Query) != 1 {
		t.Errorf("url %q docs %q query %v", got.URL, got.Docs, got.Query)
	}
	hs := map[string]string{}
	for _, h := range got.Headers {
		hs[h.Key] = h.Value
	}
	if hs["Authorization"] != "{{secret.my_token}}" || hs["User-Agent"] != "flowi" || hs["X-Debug"] != "1" || hs["X-Trace"] != "t" {
		t.Errorf("headers = %v", hs)
	}
	if got.Variables[0].Value != "42" {
		t.Errorf("variables = %v, the value you set stays", got.Variables)
	}
	if lines := DescribeMerge(old, got); len(lines) == 0 {
		t.Error("nothing was described")
	}
}
