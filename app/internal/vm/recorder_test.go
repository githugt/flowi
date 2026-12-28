// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/serve/recording"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func startRecorder(t *testing.T, b *vmtest.Backend) (*vm.Recorder, *uiQueue) {
	t.Helper()
	q, w := newUIQueue()
	r := vm.NewRecorder(b, w)
	t.Cleanup(func() {
		closed := make(chan struct{})
		go func() { r.Close(); close(closed) }()
		for {
			select {
			case f := <-q.posted:
				f()
			case <-closed:
				return
			}
		}
	})
	return r, q
}

// until acts as the UI goroutine until cond holds.
func until(t *testing.T, q *uiQueue, what string, cond func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !cond() {
		select {
		case f := <-q.posted:
			f()
		case <-deadline:
			t.Fatalf("gave up waiting for %s", what)
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func shopUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1}`)
	}))
	t.Cleanup(up.Close)
	return up
}

func get(t *testing.T, addr, path string, host string) int {
	t.Helper()
	return getWith(t, addr, path, host, "")
}

// getWith is get with an Authorization header, when auth is not blank.
func getWith(t *testing.T, addr, path, host, auth string) int {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if host != "" {
		req.Host = host
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck // the body is not used
	return res.StatusCode
}

func TestRecorder_Start_Given_a_form_that_cannot_work_Then_it_says_so_and_stays_idle(t *testing.T) {
	r, _ := startRecorder(t, &vmtest.Backend{})
	for name, form := range map[string]vm.RecorderForm{
		"no real API":        {Collection: "c1"},
		"not an http API":    {Upstream: "ftp://api.example.com", Collection: "c1"},
		"no collection":      {Upstream: "https://api.example.com"},
		"a public address":   {Upstream: "https://api.example.com", Collection: "c1", Addr: "0.0.0.0:8787"},
		"not host and port":  {Upstream: "https://api.example.com", Collection: "c1", Addr: "8787"},
		"a query in the API": {Upstream: "https://api.example.com/?x=1", Collection: "c1"},
	} {
		r.Start(form)
		if r.State() != vm.RecorderIdle || r.Err() == "" {
			t.Errorf("%s: state %v, err %q; want idle with a message", name, r.State(), r.Err())
		}
	}
}

func TestRecorder_Given_a_recording_Then_calls_are_held_and_keeping_writes_the_chosen_requests(t *testing.T) {
	b := &vmtest.Backend{KnownEndpointList: []string{"GET /pets"}}
	r, q := startRecorder(t, b)
	up := shopUpstream(t)

	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1", Folder: "recorded", Examples: true, BaseURL: "{{env.base_url}}"})
	if r.State() != vm.RecorderStarting {
		t.Fatalf("state %v, want starting", r.State())
	}
	until(t, q, "the recorder to listen", func() bool { return r.State() == vm.RecorderRecording })
	if r.Addr() == "" || r.Session() == nil {
		t.Fatalf("addr %q session %v", r.Addr(), r.Session())
	}

	if got := get(t, r.Addr(), "/pets/1", ""); got != 200 {
		t.Fatalf("the call was answered %d, want the upstream's 200", got)
	}
	get(t, r.Addr(), "/pets", "")
	until(t, q, "the calls to be held", func() bool { return r.Session().Counts().Calls == 2 })
	reqs := r.Session().Requests()
	if len(reqs) != 2 || reqs[0].Name != "Get a pet" || !reqs[1].Known {
		t.Fatalf("requests = %+v, want Get a pet (new) and List pets (known)", reqs)
	}

	r.Stop()
	until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })
	if r.Addr() != "" {
		t.Errorf("addr %q after stop, want none", r.Addr())
	}

	r.Keep(vm.KeepChoice{Keys: []string{reqs[0].Key}, Flow: "pets-session"})
	until(t, q, "keep to finish", func() bool { return r.State() == vm.RecorderIdle })
	if r.Err() != "" || r.Kept() == nil || r.Kept().Requests != 1 || r.Session() != nil {
		t.Fatalf("err %q kept %+v session %v", r.Err(), r.Kept(), r.Session())
	}
	res := b.KeptRecordings[0]
	if len(res.Requests) != 1 || res.Requests[0].Name != "Get a pet" || len(res.Flows) != 1 || len(res.Examples) != 1 {
		t.Errorf("kept %d requests, %d flows, %d examples; want 1, 1, 1", len(res.Requests), len(res.Flows), len(res.Examples))
	}
	if got := res.Requests[0].Versions[0].URL; !strings.HasPrefix(got, "{{env.base_url}}/pets") {
		t.Errorf("url = %q, want it on {{env.base_url}}", got)
	}
}

func TestRecorder_Given_a_call_with_a_foreign_host_name_Then_it_is_refused(t *testing.T) {
	// A web page could reach 127.0.0.1 through a name DNS points there; the recorder answers localhost names only.
	r, q := startRecorder(t, &vmtest.Backend{})
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "the recorder to listen", func() bool { return r.State() == vm.RecorderRecording })
	if got := get(t, r.Addr(), "/pets", "evil.example.com"); got != http.StatusForbidden {
		t.Errorf("status %d, want 403", got)
	}
	if r.Session().Counts().Calls != 0 {
		t.Error("a refused call must not be held")
	}
}

func TestRecorder_Keep_Given_the_backend_fails_Then_the_review_is_still_there(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startRecorder(t, b)
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })
	get(t, r.Addr(), "/pets", "")
	until(t, q, "held", func() bool { return r.Session().Counts().Calls == 1 })
	r.Stop()
	until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })

	b.KeepErr = context.DeadlineExceeded
	r.Keep(vm.KeepChoice{})
	until(t, q, "keep to end", func() bool { return r.State() == vm.RecorderReview && r.Err() != "" })
	if r.Session() == nil {
		t.Error("a failed keep must leave the session for another try")
	}
	r.Discard()
	if r.State() != vm.RecorderIdle || r.Session() != nil {
		t.Errorf("after discard: state %v, session %v", r.State(), r.Session())
	}
}

func TestRecorder_SetRules_Given_a_bad_rule_Then_nothing_changes(t *testing.T) {
	r, _ := startRecorder(t, &vmtest.Backend{})
	msg := r.SetRules([]recording.Rule{{Kind: recording.KindPath, Op: recording.OpStarts, Value: "health"}})
	if msg == "" || len(r.Rules()) != 2 {
		t.Errorf("message %q, rules %+v; want a message and the two built-ins", msg, r.Rules())
	}
	if msg := r.SetRules(append(r.Rules(), recording.Rule{ID: "h", Kind: recording.KindPath, Op: recording.OpStarts, Value: "/health"})); msg != "" || len(r.Rules()) != 3 {
		t.Errorf("message %q, rules %d", msg, len(r.Rules()))
	}
}

// Before: Stop waited for every connection to finish, so a call that never ended left the recorder "Stopping…" for good.
func TestRecorder_Stop_Given_a_call_that_does_not_finish_Then_it_is_cut_after_a_short_grace_and_the_review_comes(t *testing.T) {
	r, q := startRecorder(t, &vmtest.Backend{})
	release := make(chan struct{})
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { <-release; w.WriteHeader(http.StatusOK) }))
	t.Cleanup(up.Close)
	t.Cleanup(func() { close(release) })
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })
	go func() {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+r.Addr()+"/slow", nil)
		if res, err := http.DefaultClient.Do(req); err == nil {
			_ = res.Body.Close()
		}
	}()
	time.Sleep(100 * time.Millisecond) // the call is in flight

	r.Stop()
	// The call never finished, so nothing was held and it is back at the start; what matters is that Stop ends.
	until(t, q, "the end of Stopping", func() bool { return r.State() != vm.RecorderRecording && r.State() != vm.RecorderStopping })
}

// Before: stopping a recording that caught nothing left an empty review that only Discard (or a restart) got out of.
func TestRecorder_Stop_Given_no_calls_Then_it_goes_back_to_the_start_with_nothing_to_review(t *testing.T) {
	r, q := startRecorder(t, &vmtest.Backend{})
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })

	r.Stop()
	until(t, q, "idle", func() bool { return r.State() == vm.RecorderIdle })
	if r.Session() != nil {
		t.Error("an empty session must not be kept")
	}
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening again", func() bool { return r.State() == vm.RecorderRecording })
}

// Before: Stop led only to Keep or Discard; someone who stopped too soon had to keep what they had and record again
// into a second session.
func TestRecorder_Resume_Given_a_review_Then_it_records_on_into_the_same_calls_at_the_same_address(t *testing.T) {
	r, q := startRecorder(t, &vmtest.Backend{})
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1", Folder: "recorded"})
	until(t, q, "the recorder to listen", func() bool { return r.State() == vm.RecorderRecording })
	addr := r.Addr()
	get(t, addr, "/pets", "")
	until(t, q, "the call to be held", func() bool { return r.Session().Counts().Calls == 1 })
	r.Stop()
	until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })
	held := r.Session()

	r.Resume()
	until(t, q, "recording again", func() bool { return r.State() == vm.RecorderRecording })
	get(t, r.Addr(), "/pets/1", "")
	until(t, q, "the second call to be held", func() bool { return r.Session().Counts().Calls == 2 })

	if r.Addr() != addr || r.Session() != held {
		t.Errorf("addr %q session %p, want %q and the session held before (%p)", r.Addr(), r.Session(), addr, held)
	}
	if n := len(r.Session().Requests()); n != 2 {
		t.Errorf("%d requests, want the first call's and the second's", n)
	}
}

// Before: the requests a recording kept read {{secret.authorization}} and nothing held it, so none of them could be sent.
func TestRecorder_Keep_Given_an_environment_Then_the_credentials_the_calls_carried_are_stored_in_it(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startRecorder(t, b)
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })
	getWith(t, r.Addr(), "/pets/1", "", "Bearer fake-token")
	until(t, q, "held", func() bool { return r.Session().Counts().Calls == 1 })
	r.Stop()
	until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })

	r.Keep(vm.KeepChoice{Environment: "local"})
	until(t, q, "keep to finish", func() bool { return r.State() == vm.RecorderIdle })
	ks := r.KeptSecretsOf()
	if ks == nil || ks.Environment != "local" || !slices.Equal(ks.Saved, []string{"authorization"}) || ks.Err != "" {
		t.Fatalf("kept secrets = %+v, want authorization in local", ks)
	}
	if !slices.Contains(b.CallLog(), "DeclareSecret local/authorization") {
		t.Errorf("calls = %v", b.CallLog())
	}
}

func TestRecorder_Keep_Given_no_environment_or_one_that_refuses_Then_the_requests_are_kept_and_it_says_so(t *testing.T) {
	b := &vmtest.Backend{}
	r, q := startRecorder(t, b)
	up := shopUpstream(t)
	for _, env := range []string{"", "local"} {
		b.SecretErr = nil
		if env != "" {
			b.SecretErr = errors.New("the vault is locked")
		}
		r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
		until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })
		getWith(t, r.Addr(), "/pets/1", "", "Bearer fake-token")
		until(t, q, "held", func() bool { return r.Session().Counts().Calls == 1 })
		r.Stop()
		until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })
		r.Keep(vm.KeepChoice{Environment: env})
		until(t, q, "keep to finish", func() bool { return r.State() == vm.RecorderIdle })
		ks := r.KeptSecretsOf()
		switch {
		case env == "" && ks != nil:
			t.Errorf("no environment was chosen, yet %+v", ks)
		case env != "" && (ks == nil || len(ks.Saved) != 0 || ks.Err == ""):
			t.Errorf("a refusing vault: %+v, want nothing saved and the reason", ks)
		}
		if r.Kept() == nil || r.Kept().Requests != 1 {
			t.Errorf("kept %+v, want the request written either way", r.Kept())
		}
	}
}

// Before: a request the collection had was dropped without a word when a recording was kept, and nothing could be done
// about it from the review.
func TestRecorder_Keep_Given_a_request_the_collection_has_Then_the_chosen_action_reaches_the_backend_and_can_be_undone(t *testing.T) {
	b := &vmtest.Backend{
		SavedEndpointList: map[string]recording.SavedRef{"GET /pets/{{id}}": {Path: "pets/get-pets-id", Name: "Get a pet", Label: "1"}},
		PathList:          []string{"pets/get-pets-id"},
	}
	r, q := startRecorder(t, b)
	up := shopUpstream(t)
	r.Start(vm.RecorderForm{Addr: "127.0.0.1:0", Upstream: up.URL, Collection: "c1"})
	until(t, q, "listening", func() bool { return r.State() == vm.RecorderRecording })
	get(t, r.Addr(), "/pets/1", "")
	until(t, q, "held", func() bool { return r.Session().Counts().Calls == 1 })
	req := r.Session().Requests()[0]
	if req.Saved == nil || req.Base || req.Action != recording.ActionExample {
		t.Fatalf("request = %+v, want a member of the saved one, an example by default", req)
	}
	over := recording.ActionOverwrite
	r.Session().Update([]string{req.Key}, recording.Patch{Action: &over})
	r.Stop()
	until(t, q, "review", func() bool { return r.State() == vm.RecorderReview })

	r.Keep(vm.KeepChoice{})
	until(t, q, "keep to finish", func() bool { return r.State() == vm.RecorderIdle })
	if len(b.KeptChanges) != 1 || len(b.KeptChanges[0]) != 1 || b.KeptChanges[0][0].Action != "overwrite" || b.KeptChanges[0][0].Base != "pets/get-pets-id" {
		t.Fatalf("changes = %+v, want an overwrite of the saved request", b.KeptChanges)
	}
	if len(b.KeptRecordings[0].Requests) != 0 || len(r.Kept().Overwritten) != 1 {
		t.Errorf("new requests %d, overwritten %d", len(b.KeptRecordings[0].Requests), len(r.Kept().Overwritten))
	}

	r.Undo()
	until(t, q, "undo", func() bool { return len(r.Kept().Overwritten) == 0 })
	if len(b.UndoneRecordings) != 1 || r.Notice() == "" {
		t.Errorf("undone %d, notice %q", len(b.UndoneRecordings), r.Notice())
	}
}
