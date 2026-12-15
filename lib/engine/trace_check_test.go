// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// fakeTracing stands in for Tempo or Jaeger. It answers any trace id with the spans of body, after missing 404s, and
// remembers the ids it was asked for and the Authorization header it got.
type fakeTracing struct {
	mu      sync.Mutex
	ids     []string
	auth    string
	missing int
	body    func(traceID string) string
}

func (f *fakeTracing) serve(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		id := strings.TrimPrefix(r.URL.Path, "/api/traces/")
		f.ids = append(f.ids, id)
		f.auth = r.Header.Get("Authorization")
		if f.missing > 0 {
			f.missing--
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(f.body(id)))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

const tempoOrderTrace = `{"batches":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"orders"}}]},
 "scopeSpans":[{"spans":[
  {"name":"POST /orders","startTimeUnixNano":"0","endTimeUnixNano":"80000000","attributes":[{"key":"http.status_code","value":{"intValue":"201"}}],"status":{}},
  {"name":"INSERT orders","startTimeUnixNano":"0","endTimeUnixNano":"20000000","attributes":[],"status":{}}]}]}]}`

func tracedRequest(t *testing.T, tracing *fakeTracing, user model.Settings, checks ...model.TraceCheck) (SendResult, *fixture) {
	t.Helper()
	f := newFixture(t)
	url := tracing.serve(t)
	settings := model.Settings{"trace.url": url, "trace.timeout": "300ms", "trace.poll_interval": "1ms"}
	for k, v := range user {
		settings[k] = v
	}
	f.lookup.user = settings
	v := get("/echo/orders")
	v.Trace = checks
	r := f.addRequest("orders/create", v)
	res, _ := f.send(f.input(r))
	return res, f
}

func two() *int { n := 2; return &n }

func TestSend_Trace_Given_checks_that_hold_Then_the_request_passes_and_reads_the_trace_it_sent(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }}

	res, f := tracedRequest(t, tracing, nil,
		model.TraceCheck{Span: "POST /orders", MaxDuration: "100ms", Attributes: []model.KeyValue{{Key: "http.status_code", Value: "201"}}},
		model.TraceCheck{Span: "*", Count: two()},
		model.TraceCheck{NoErrors: true})

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v checks %+v", res.Status, res.Diags, res.Checks)
	}
	sent := f.lastEcho()["Traceparent"]
	parts := strings.Split(sent, "-")
	if len(parts) != 4 || len(tracing.ids) == 0 || tracing.ids[0] != parts[1] {
		t.Fatalf("sent traceparent %q, the backend was asked for %v", sent, tracing.ids)
	}
	if len(res.Checks) < 5 {
		t.Fatalf("each condition shows with the other checks: %+v", res.Checks)
	}
}

func TestSend_Trace_Given_a_check_that_fails_Then_the_request_fails_and_names_the_trace(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }}

	res, _ := tracedRequest(t, tracing, nil, model.TraceCheck{Span: "POST /orders", MaxDuration: "10ms"})

	if res.Status != StatusFailed || !hasCode(res.Diags, diag.CodeTraceFailed) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	d := res.Diags[0]
	if !strings.Contains(d.Args["check"], "duration <= 10ms") || !strings.Contains(d.Args["message"], "slowest took 80ms") || !strings.Contains(d.Args["message"], "trace "+tracing.ids[0]) {
		t.Fatalf("args %v", d.Args)
	}
}

func TestSend_Trace_Given_the_trace_arrives_late_Then_it_waits_for_it(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }, missing: 3}

	res, _ := tracedRequest(t, tracing, nil, model.TraceCheck{Span: "POST /orders"})

	if res.Status != StatusPassed || len(tracing.ids) != 4 {
		t.Fatalf("status %s diags %v polls %d", res.Status, res.Diags, len(tracing.ids))
	}
}

func TestSend_Trace_Given_the_trace_never_arrives_Then_the_request_errors_with_the_window(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return "" }, missing: 1 << 20}

	res, _ := tracedRequest(t, tracing, model.Settings{"trace.timeout": "40ms"}, model.TraceCheck{Span: "POST /orders"})

	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeTraceBackend) || !strings.Contains(res.Diags[0].Args["detail"], "within 40ms") {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Trace_Given_no_backend_is_set_Then_it_says_so_instead_of_passing(t *testing.T) {
	f := newFixture(t)
	v := get("/echo/orders")
	v.Trace = []model.TraceCheck{{Span: "POST /orders"}}
	r := f.addRequest("orders/create", v)

	res, _ := f.send(f.input(r))

	// Before: an assertion with nothing to read would have been skipped silently and the request would have passed.
	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeTraceBackend) || !strings.Contains(res.Diags[0].Args["detail"], "trace.url") {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Trace_Given_a_jaeger_backend_Then_the_jaeger_api_is_read(t *testing.T) {
	jaeger := `{"data":[{"spans":[{"operationName":"POST /orders","duration":80000,"processID":"p1","tags":[]}],"processes":{"p1":{"serviceName":"orders","tags":[]}}}]}`
	tracing := &fakeTracing{body: func(string) string { return jaeger }}

	res, _ := tracedRequest(t, tracing, model.Settings{"trace.backend": "jaeger"}, model.TraceCheck{Span: "POST /orders", MaxDuration: "100ms"})

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Trace_Given_a_secret_header_Then_it_comes_from_the_vault_and_is_masked(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }}

	res, _ := tracedRequest(t, tracing, model.Settings{"trace.headers": []any{"Authorization=Bearer {{secret.password}}"}}, model.TraceCheck{Span: "POST /orders"})

	if res.Status != StatusPassed || tracing.auth != "Bearer "+secretV {
		t.Fatalf("status %s diags %v auth %q", res.Status, res.Diags, tracing.auth)
	}
}

// Before: there was no trace backend, so no setting could send a secret anywhere; a personal trace.url on a host
// nobody trusted would now receive the vault secret in its headers, so the secret-host check applies to it.
func TestSend_Trace_Given_a_secret_header_and_an_untrusted_backend_Then_it_is_refused(t *testing.T) {
	f := newFixture(t)
	f.lookup.user = model.Settings{"trace.url": "https://tempo.evil.example", "trace.headers": []any{"Authorization=Bearer {{secret.password}}"}}
	v := get("/echo/orders")
	v.Trace = []model.TraceCheck{{Span: "POST /orders"}}
	r := f.addRequest("orders/create", v)

	res, _ := f.send(f.input(r))

	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeSecretHost) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestSend_Trace_Given_the_request_sets_its_own_traceparent_Then_that_trace_is_read(t *testing.T) {
	tracing := &fakeTracing{body: func(string) string { return tempoOrderTrace }}
	f := newFixture(t)
	f.lookup.user = model.Settings{"trace.url": tracing.serve(t), "trace.timeout": "300ms", "trace.poll_interval": "1ms"}
	v := get("/echo/orders")
	v.Headers = []model.KeyValue{{Key: "traceparent", Value: "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"}}
	v.Trace = []model.TraceCheck{{Span: "POST /orders"}}
	r := f.addRequest("orders/create", v)

	res, _ := f.send(f.input(r))

	if res.Status != StatusPassed || tracing.ids[0] != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatalf("status %s diags %v ids %v", res.Status, res.Diags, tracing.ids)
	}
}

func TestSend_Trace_Given_no_trace_checks_Then_no_traceparent_is_added(t *testing.T) {
	f := newFixture(t)
	r := f.addRequest("plain", get("/echo/plain"))

	_, _ = f.send(f.input(r))

	if got := f.lastEcho()["Traceparent"]; got != "" {
		t.Fatalf("traceparent %q", got)
	}
}
