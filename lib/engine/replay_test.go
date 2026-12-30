// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

// tape stands in for a replay's transport: it notes what it was asked and answers from nothing but itself.
type tape struct {
	mu    sync.Mutex
	asked []string
	body  string // answered with 200; "" fails the call as a tape does for one it has not recorded
}

func (p *tape) RoundTrip(r *http.Request) (*http.Response, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked = append(p.asked, r.Method+" "+r.URL.String())
	if p.body == "" {
		return nil, errors.New("not recorded")
	}
	rec := httptest.NewRecorder()
	rec.Header().Set("Content-Type", "application/json")
	_, _ = rec.WriteString(p.body)
	return rec.Result(), nil
}

// replaySend sends r the way a replay does.
func replaySend(f *fixture, r model.Request, p *tape) (SendResult, []Event) {
	d := f.deps()
	d.Transport, d.Offline = p, true
	s := StartSend(context.Background(), d, f.input(r))
	var events []Event
	for ev := range s.Events() {
		events = append(events, ev)
	}
	return s.Wait(), events
}

// Before: a replay could only stand in for HTTP, and nothing in the engine stopped any other request from connecting.
func TestSend_Given_a_replay_When_the_request_is_not_plain_HTTP_Then_it_fails_without_reaching_anything(t *testing.T) {
	tests := []struct {
		name    string
		version model.RequestVersion
	}{
		{"message", asyncVersion(model.Async{Receive: &model.AsyncReceive{Count: 1}})},
		{"GraphQL subscription", subscription(model.GraphQL{}, nil)},
		{"gRPC", grpcVersion(model.GRPC{})},
		{"database", datasetVersion(model.Dataset{})},
		{"data file", model.RequestVersion{File: &model.DataFile{Format: "csv", Path: "data/people.csv", Query: "SELECT * FROM people"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFixture(t)
			messages, calls, queries := &scripted{}, &scriptedGRPC{}, &scriptedDataset{}
			f.transports = transport.Registry{"mqtt": messages, model.ProtocolGraphQLWS: messages}
			f.grpc, f.dataset = calls, queries
			p := &tape{body: `{}`}

			// Act
			res, _ := replaySend(f, f.addRequest("other/kind", tt.version), p)

			// Assert
			if res.Status != StatusError || !hasCode(res.Diags, diag.CodeReplayNotPlayed) {
				t.Fatalf("status %s diags %v", res.Status, res.Diags)
			}
			if messages.got.Server != "" || calls.got.Method != "" || queries.got.Statement != "" || len(p.asked) != 0 {
				t.Fatalf("something was run: %+v %+v %+v %v", messages.got, calls.got, queries.got, p.asked)
			}
		})
	}
}

// Before: n/a (a GraphQL query is an HTTP request, so a replay keeps answering it).
func TestSend_Given_a_replay_When_the_request_is_a_GraphQL_query_Then_the_tape_answers_it(t *testing.T) {
	f := newFixture(t)
	p := &tape{body: `{"data":{"ok":true}}`}
	v := nativeGraphQL(model.GraphQL{Query: "query Q { ok }"}, nil)

	res, _ := replaySend(f, f.addRequest("gql/ok", v), p)

	if res.Status != StatusPassed || len(p.asked) != 1 || f.hits.Load() != 0 {
		t.Fatalf("status %s diags %v tape %v server hits %d", res.Status, res.Diags, p.asked, f.hits.Load())
	}
}

// Before: a replay fetched the OAuth token from the real token endpoint.
func TestSend_Given_a_replay_When_the_request_needs_an_oauth_token_Then_the_token_endpoint_is_asked_of_the_tape(t *testing.T) {
	var reached atomic.Int32
	idp := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	defer idp.Close()
	f := newFixture(t)
	p := &tape{}
	r := f.addRequest("echo", withAuth(get("/echo/auth"), "oauth2", "grant", "client_credentials", "token_url", idp.URL+"/token", "client_id", "ci", "client_secret", "not-a-real-secret"))

	res, _ := replaySend(f, r, p)

	if res.Status != StatusError || reached.Load() != 0 || !slices.Contains(p.asked, "POST "+idp.URL+"/token") {
		t.Fatalf("status %s diags %v real hits %d tape %v", res.Status, res.Diags, reached.Load(), p.asked)
	}
}

// Before: a replay asked the person to sign in at the address the bundle named, and waited for them.
func TestSend_Given_a_replay_When_the_request_needs_a_person_to_sign_in_Then_it_fails_without_asking(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("echo", withAuth(get("/echo/auth"), "oauth2", "grant", "authorization_code", "auth_url", "https://idp.invalid/authorize", "token_url", "https://idp.invalid/token", "client_id", "web"))

	res, events := replaySend(f, r, &tape{})

	asked := slices.ContainsFunc(events, func(e Event) bool { _, ok := e.(AuthPrompted); return ok })
	if res.Status != StatusError || asked || f.hits.Load() != 0 {
		t.Fatalf("status %s diags %v asked %v hits %d", res.Status, res.Diags, asked, f.hits.Load())
	}
}

// Before: a replay asked the real tracing backend for a trace of a call that was never made.
func TestSend_Given_a_replay_When_the_request_checks_a_trace_Then_the_backend_is_not_asked(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }}
	f := newFixture(t)
	f.lookup.user = model.Settings{"trace.url": tracing.serve(t), "trace.timeout": "300ms", "trace.poll_interval": "1ms"}
	v := get("/echo/orders")
	v.Trace = []model.TraceCheck{{NoErrors: true}}

	res, _ := replaySend(f, f.addRequest("orders/create", v), &tape{body: `{}`})

	if len(tracing.ids) != 0 || res.Status == StatusPassed {
		t.Fatalf("status %s asked the backend for %v", res.Status, tracing.ids)
	}
}
