// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// idp is a service that signs people in: a login, a refresh, and an endpoint that wants the latest token.
type idp struct {
	srv       *httptest.Server
	mu        sync.Mutex
	current   string
	logins    atomic.Int32
	refreshes atomic.Int32
	calls     atomic.Int32
	rejectAll atomic.Bool
}

func newIDP(t *testing.T) *idp {
	t.Helper()
	p := &idp{}
	mux := http.NewServeMux()
	issue := func(w http.ResponseWriter, n int32) {
		p.mu.Lock()
		p.current = fmt.Sprintf("t-%d", n)
		p.mu.Unlock()
		writeJSON(w, map[string]any{"token": p.current, "refresh": fmt.Sprintf("r-%d", n), "expires_in": 3600})
	}
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, _ *http.Request) { issue(w, p.logins.Add(1)+10*p.refreshes.Load()) })
	mux.HandleFunc("POST /auth/refresh", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		issue(w, 100+p.refreshes.Add(1))
	})
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		p.calls.Add(1)
		p.mu.Lock()
		want := "Bearer " + p.current
		p.mu.Unlock()
		if p.rejectAll.Load() || r.Header.Get("Authorization") != want {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("GET /api/cookie", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		want := p.current
		p.mu.Unlock()
		if c, err := r.Cookie("session"); err != nil || c.Value != want || r.Header.Get("Authorization") != "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})
	p.srv = httptest.NewServer(mux)
	t.Cleanup(p.srv.Close)
	return p
}

// signInFlow adds the flow that logs in (and, when refresh is set, the one that refreshes) and returns the auth block that
// uses them. The flow returns the token and the refresh token.
func (f *fixture) signInFlow(p *idp, refresh bool, expires string) model.Auth {
	f.update(func(c *model.Collection) {
		c.Environments[0].Vars = append(c.Environments[0].Vars, model.EnvVar{Name: "idp_url", Value: p.srv.URL})
	})
	login := f.addRequest("auth/login", model.RequestVersion{Method: "POST", URL: "{{env.idp_url}}/auth/login"})
	fl := f.addFlow("auth/sign-in", requestNode("login", login))
	outs := []model.Output{{Name: "token", Value: "{{nodes.login.body.token}}"}, {Name: "refresh", Value: "{{nodes.login.body.refresh}}"}, {Name: "expires_in", Value: "{{nodes.login.body.expires_in}}"}}
	params := []model.KeyValue{{Key: "flow", Value: "auth/sign-in"}, {Key: "value", Value: "Bearer {{outputs.token}}"}, {Key: "expires", Value: expires}}
	f.update(func(c *model.Collection) {
		for i := range c.Flows {
			if c.Flows[i].ID == fl.ID {
				c.Flows[i].Outputs = outs
			}
		}
	})
	if refresh {
		rr := f.addRequest("auth/refresh", model.RequestVersion{Method: "POST", URL: "{{env.idp_url}}/auth/refresh?token={{with.tok}}"})
		rf := f.addFlow("auth/refresh-flow", requestNode("refresh", rr, model.KeyValue{Key: "tok", Value: "{{inputs.refresh}}"}))
		f.update(func(c *model.Collection) {
			for i := range c.Flows {
				if c.Flows[i].ID == rf.ID {
					c.Flows[i].Inputs = []model.Input{{Name: "refresh"}}
					c.Flows[i].Outputs = []model.Output{{Name: "token", Value: "{{nodes.refresh.body.token}}"}, {Name: "refresh", Value: "{{nodes.refresh.body.refresh}}"}}
				}
			}
		})
		params = append(params, model.KeyValue{Key: "refresh", Value: "auth/refresh-flow"})
	}
	return model.Auth{Type: model.AuthFlow, Params: params}
}

func (f *fixture) meRequest(auth model.Auth, name string) model.Request {
	return f.addRequest(name, model.RequestVersion{Method: "GET", URL: "{{env.idp_url}}/api/me", Auth: &auth})
}

func sendOn(t *testing.T, d Deps, in SendInput) SendResult {
	t.Helper()
	s := StartSend(context.Background(), d, in)
	for range s.Events() {
	}
	return s.Wait()
}

// Before: signing in meant a login request pasted before every call, or a token typed in by hand when it ran out. The flow
// runs once, and the next sends reuse what it returned.
func TestFlowAuth_Given_a_flow_that_signs_in_When_two_requests_are_sent_Then_the_flow_runs_once_and_both_carry_its_token(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	a, b := f.meRequest(auth, "a"), f.meRequest(auth, "b")
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()

	ra := sendOn(t, d, f.input(a))
	rb := sendOn(t, d, f.input(b))

	if ra.Status != StatusPassed || rb.Status != StatusPassed || p.logins.Load() != 1 {
		t.Fatalf("statuses %v %v, logins %d, diags %v", ra.Status, rb.Status, p.logins.Load(), ra.Diags)
	}
}

// Before: n/a. When the server refuses the token (it was revoked, it ran out earlier than said), the flow runs again and
// the request goes out once more, and the send says so.
func TestFlowAuth_Given_the_server_refuses_a_kept_token_Then_the_flow_runs_again_and_the_request_is_sent_once_more(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	me := f.meRequest(auth, "me")
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()
	sendOn(t, d, f.input(me))
	p.mu.Lock()
	p.current = "revoked"
	p.mu.Unlock()

	res := sendOn(t, d, f.input(me))

	if res.Status != StatusPassed || p.logins.Load() != 2 || !hasCode(res.Diags, diag.CodeAuthFlowRetried) {
		t.Fatalf("status %v, logins %d, diags %v", res.Status, p.logins.Load(), res.Diags)
	}
}

// Before: n/a. A server that refuses a sign-in that was just made is not helped by signing in again: the flow runs once and
// the refusal is the answer, so a wrong password does not hammer the login.
func TestFlowAuth_Given_a_sign_in_just_made_is_refused_Then_the_flow_does_not_run_again(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	p.rejectAll.Store(true)
	auth := f.signInFlow(p, false, "")
	me := f.meRequest(auth, "me")
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()

	res := sendOn(t, d, f.input(me))

	if p.logins.Load() != 1 || p.calls.Load() != 1 || hasCode(res.Diags, diag.CodeAuthFlowRetried) {
		t.Fatalf("logins %d, calls %d, diags %v", p.logins.Load(), p.calls.Load(), res.Diags)
	}
}

// Before: n/a. A result that runs out (expires) is not used: the flow runs for the next send, through the refresh flow when
// there is one, which reads what the last sign-in returned.
func TestFlowAuth_Given_the_result_has_expired_Then_the_refresh_flow_renews_it_from_the_last_sign_in(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, true, "{{outputs.expires_in}}")
	me := f.meRequest(auth, "me")
	var clock atomic.Int64
	start := time.Now()
	d := f.deps()
	d.Clock = func() time.Time { return start.Add(time.Duration(clock.Load())) }
	d.FlowAuth = NewFlowAuthCache()
	sendOn(t, d, f.input(me))

	clock.Store(int64(30 * time.Minute))
	within := sendOn(t, d, f.input(me)) // still good: no run
	clock.Store(int64(2 * time.Hour))
	after := sendOn(t, d, f.input(me))

	if within.Status != StatusPassed || after.Status != StatusPassed || p.logins.Load() != 1 || p.refreshes.Load() != 1 {
		t.Fatalf("statuses %v %v, logins %d, refreshes %d, diags %v", within.Status, after.Status, p.logins.Load(), p.refreshes.Load(), after.Diags)
	}
}

// Before: n/a. Requests that need the sign-in together share one run of the flow.
func TestFlowAuth_Given_many_sends_at_once_Then_the_flow_runs_once(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	me := f.meRequest(auth, "me")
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()
	in := f.input(me)

	var wg sync.WaitGroup
	statuses := make([]Status, 6)
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = sendOn(t, d, in).Status
		}()
	}
	wg.Wait()

	for i, s := range statuses {
		if s != StatusPassed {
			t.Errorf("send %d: %v", i, s)
		}
	}
	if p.logins.Load() != 1 {
		t.Fatalf("the flow ran %d times", p.logins.Load())
	}
}

// Before: n/a. A flow that signs in must not use the authentication it signs in for: it would wait for itself.
func TestFlowAuth_Given_the_sign_in_flow_uses_its_own_authentication_Then_the_send_fails_and_does_not_hang(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	f.update(func(c *model.Collection) { // the login request itself names the flow authentication
		for i := range c.Requests {
			if c.Requests[i].Path == "auth/login" {
				c.Requests[i].Versions[0].Auth = &auth
			}
		}
	})
	me := f.meRequest(auth, "me")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	s := StartSend(ctx, f.deps(), f.input(me))
	for range s.Events() {
	}
	res := s.Wait()

	if res.Status == StatusPassed || ctx.Err() != nil || !strings.Contains(fmt.Sprint(res.Diags), "did not pass") {
		t.Fatalf("status %v, diags %v, ctx %v", res.Status, res.Diags, ctx.Err())
	}
}

// Before: n/a. The "Try it" of the form shows what the sign-in would put on a request, masked, and keeps nothing.
func TestTryFlowAuth_Given_a_sign_in_flow_Then_it_reports_what_it_would_send_masked(t *testing.T) {
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "{{outputs.expires_in}}")

	trial := TryFlowAuth(context.Background(), f.deps(), f.coll(), auth, "local")

	if !trial.OK || len(trial.Items) != 1 || trial.Items[0].Name != "Authorization" || strings.Contains(trial.Items[0].Value, "t-1") || trial.Expires.IsZero() {
		b, _ := json.Marshal(trial)
		t.Fatalf("trial %s", b)
	}
}

func TestParseFlowAuth_should_name_what_is_missing_or_wrong(t *testing.T) {
	bad := [][]model.KeyValue{
		{{Key: "value", Value: "x"}},
		{{Key: "flow", Value: "a"}},
		{{Key: "flow", Value: "a"}, {Key: "value", Value: "x"}, {Key: "recover_on", Value: "four hundred"}},
	}
	for _, params := range bad {
		if _, err := parseFlowAuth(model.Auth{Type: model.AuthFlow, Params: params}); err == nil {
			t.Errorf("%v was accepted", params)
		}
	}
	s, err := parseFlowAuth(model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "flow", Value: "a"}, {Key: "cookie", Value: "sid={{outputs.s}}"}, {Key: "recover_on", Value: "401, 419"}}})
	if err != nil || s.header != "Authorization" || len(s.recoverOn) != 2 || s.recoverOn[1] != 419 {
		t.Fatalf("spec %+v, err %v", s, err)
	}
}

func TestFlowAuth_Given_a_cookie_parameter_Then_the_flows_result_goes_in_a_cookie_and_not_in_a_header(t *testing.T) {
	// Arrange
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	params := []model.KeyValue{{Key: "flow", Value: "auth/sign-in"}, {Key: "cookie", Value: "session={{outputs.token}}"}}
	auth.Params = params
	me := f.addRequest("cookie-me", model.RequestVersion{Method: "GET", URL: "{{env.idp_url}}/api/cookie", Auth: &auth})
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()

	// Act
	res := sendOn(t, d, f.input(me))

	// Assert
	if res.Status != StatusPassed || p.logins.Load() != 1 {
		t.Fatalf("status %v, logins %d, diags %v", res.Status, p.logins.Load(), res.Diags)
	}
}

func TestFlowAuth_Given_a_sign_in_flow_that_fails_Then_the_request_is_not_sent_and_the_reason_is_the_signin(t *testing.T) {
	// Arrange
	f := newFixture(t)
	p := newIDP(t)
	auth := f.signInFlow(p, false, "")
	p.srv.Close() // the identity provider is down
	me := f.meRequest(auth, "me")
	d := f.deps()
	d.FlowAuth = NewFlowAuthCache()

	// Act
	res := sendOn(t, d, f.input(me))

	// Assert
	if res.Status == StatusPassed || p.calls.Load() != 0 {
		t.Fatalf("status %v, the API was called %d times although nobody could sign in", res.Status, p.calls.Load())
	}
	if len(res.Diags) == 0 {
		t.Error("a failed sign-in left no diagnostic")
	}
}
