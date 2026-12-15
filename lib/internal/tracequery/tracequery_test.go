// SPDX-License-Identifier: Apache-2.0

package tracequery

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
)

const traceID = "0af7651916cd43dd8448eb211c80319c"

// tempoJSON is what Tempo answers for GET /api/traces/{id}: OTLP JSON, with 64-bit numbers as strings.
const tempoJSON = `{"batches":[
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"orders"}}]},
  "scopeSpans":[{"spans":[
    {"name":"POST /orders","startTimeUnixNano":"1000000000","endTimeUnixNano":"1120000000",
     "attributes":[{"key":"http.status_code","value":{"intValue":"201"}},{"key":"http.method","value":{"stringValue":"POST"}}],"status":{"code":"STATUS_CODE_OK"}}]}]},
 {"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"db"}}]},
  "instrumentationLibrarySpans":[{"spans":[
    {"name":"SELECT orders","startTimeUnixNano":1000000000,"endTimeUnixNano":1030000000,"attributes":[{"key":"db.system","value":{"stringValue":"postgresql"}}],"status":{}},
    {"name":"SELECT stock","startTimeUnixNano":"1000000000","endTimeUnixNano":"1090000000","attributes":[],"status":{"code":2,"message":"deadlock"}}]}]}]}`

const jaegerJSON = `{"data":[{"traceID":"` + traceID + `","spans":[
  {"spanID":"a","operationName":"POST /orders","duration":120000,"processID":"p1","tags":[{"key":"http.status_code","type":"int64","value":201}]},
  {"spanID":"b","operationName":"SELECT stock","duration":90000,"processID":"p2","tags":[{"key":"error","type":"bool","value":true}]}],
 "processes":{"p1":{"serviceName":"orders","tags":[]},"p2":{"serviceName":"db","tags":[{"key":"db.system","type":"string","value":"postgresql"}]}}}]}`

// fakeBackend serves body at /api/traces/<traceID> after missing polls 404s, counting every call.
func fakeBackend(t *testing.T, body string, missing int32, polls *atomic.Int32) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := polls.Add(1)
		if r.URL.Path != "/api/traces/"+traceID || n <= missing {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"data":null,"errors":[{"code":404,"msg":"trace not found"}]}`))
			return
		}
		if r.Header.Get("Authorization") != "Bearer fake-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func backend(t *testing.T, kind, url string) Backend {
	t.Helper()
	b, err := New(Config{Kind: kind, URL: url, Header: http.Header{"Authorization": {"Bearer fake-token"}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestFetch_should_read_a_tempo_trace_in_otlp_json(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 0, &polls)

	got, err := backend(t, KindTempo, srv.URL).Fetch(context.Background(), traceID)

	if err != nil || len(got.Spans) != 3 {
		t.Fatalf("got %+v, %v", got, err)
	}
	post := got.Spans[0]
	if post.Name != "POST /orders" || post.Duration != 120*time.Millisecond || post.Service != "orders" || post.Attrs["http.status_code"] != "201" || post.Error {
		t.Fatalf("post span %+v", post)
	}
	if got.Spans[1].Attrs["db.system"] != "postgresql" || got.Spans[1].Attrs["service.name"] != "db" || !got.Spans[2].Error {
		t.Fatalf("db spans %+v", got.Spans[1:])
	}
}

func TestFetch_should_read_a_jaeger_trace(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, jaegerJSON, 0, &polls)

	got, err := backend(t, KindJaeger, srv.URL).Fetch(context.Background(), traceID)

	if err != nil || len(got.Spans) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got.Spans[0].Duration != 120*time.Millisecond || got.Spans[0].Attrs["http.status_code"] != "201" || got.Spans[0].Service != "orders" {
		t.Fatalf("span %+v", got.Spans[0])
	}
	if !got.Spans[1].Error || got.Spans[1].Attrs["db.system"] != "postgresql" {
		t.Fatalf("span %+v", got.Spans[1])
	}
}

func TestFetch_should_say_not_found_and_refused(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 0, &polls)
	denied, _ := New(Config{Kind: KindTempo, URL: srv.URL})

	_, missing := backend(t, KindTempo, srv.URL).Fetch(context.Background(), "ffffffffffffffffffffffffffffffff")
	_, refused := denied.Fetch(context.Background(), traceID)

	if !errors.Is(missing, ErrNotFound) || !errors.Is(refused, ErrRefused) {
		t.Fatalf("%v / %v", missing, refused)
	}
}

func TestNew_should_refuse_a_bad_address_or_backend(t *testing.T) {
	_, badURL := New(Config{Kind: KindTempo, URL: "tempo:3200"})
	_, badKind := New(Config{Kind: "zipkin", URL: "http://x"})

	if badURL == nil || badKind == nil {
		t.Fatalf("%v / %v", badURL, badKind)
	}
}

func intp(n int) *int    { return &n }
func boolp(b bool) *bool { return &b }

func TestEvaluate_should_judge_every_condition_of_a_trace(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 0, &polls)
	tr, _ := backend(t, KindTempo, srv.URL).Fetch(context.Background(), traceID)
	tests := []struct {
		name  string
		check model.TraceCheck
		want  []bool
		note  string
	}{
		{"exists", model.TraceCheck{Span: "POST /orders"}, []bool{true}, ""},
		{"missing", model.TraceCheck{Span: "GET /nope"}, []bool{false}, "no span has that name"},
		{"wildcard_count", model.TraceCheck{Span: "SELECT *", Count: intp(2)}, []bool{true}, ""},
		{"wrong_count", model.TraceCheck{Span: "SELECT *", Count: intp(1)}, []bool{false}, "found 2"},
		{"absent_ok", model.TraceCheck{Span: "cache.get", Exists: boolp(false)}, []bool{true}, ""},
		{"absent_fails", model.TraceCheck{Span: "POST /orders", Exists: boolp(false)}, []bool{false}, "found 1"},
		{"fast_enough", model.TraceCheck{Span: "SELECT orders", MaxDuration: "50ms"}, []bool{true, true}, ""},
		{"too_slow", model.TraceCheck{Span: "POST /orders", MaxDuration: "100ms"}, []bool{true, false}, "slowest took 120ms"},
		{"attribute_equal", model.TraceCheck{Span: "POST /orders", Attributes: []model.KeyValue{{Key: "http.status_code", Value: "201"}}}, []bool{true, true}, ""},
		{"attribute_differs", model.TraceCheck{Span: "POST /orders", Attributes: []model.KeyValue{{Key: "http.status_code", Value: "200"}}}, []bool{true, false}, "saw 201"},
		{"resource_attribute", model.TraceCheck{Span: "SELECT *", Attributes: []model.KeyValue{{Key: "service.name", Value: "db"}}}, []bool{true, true}, ""},
		{"attribute_not_set", model.TraceCheck{Span: "POST /orders", Attributes: []model.KeyValue{{Key: "nope", Value: "x"}}}, []bool{true, false}, "(not set)"},
		{"no_errors_on_a_span", model.TraceCheck{Span: "POST /orders", NoErrors: true}, []bool{true, true}, ""},
		{"error_on_a_span", model.TraceCheck{Span: "SELECT stock", NoErrors: true}, []bool{true, false}, "error status on SELECT stock"},
		{"no_errors_anywhere", model.TraceCheck{NoErrors: true}, []bool{false}, "error status on SELECT stock"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Evaluate(tr, []model.TraceCheck{tt.check})

			if len(got) != len(tt.want) {
				t.Fatalf("got %+v", got)
			}
			notes := ""
			for i, r := range got {
				if r.Passed != tt.want[i] {
					t.Errorf("%s: passed %v, want %v (%s)", r.Line, r.Passed, tt.want[i], r.Note)
				}
				notes += r.Note + ";"
			}
			if tt.note != "" && !strings.Contains(notes, tt.note) {
				t.Errorf("notes %q lack %q", notes, tt.note)
			}
		})
	}
}

func quick() Options {
	return Options{Timeout: 2 * time.Second, Interval: time.Millisecond, MaxInterval: 2 * time.Millisecond}
}

func TestAwait_should_wait_for_a_trace_that_arrives_late(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 3, &polls)

	out, err := Await(context.Background(), backend(t, KindTempo, srv.URL), traceID, []model.TraceCheck{{Span: "POST /orders"}}, quick())

	// Before: a client that looked once saw "trace not found" for a trace that was only a few exports behind.
	if err != nil || out.Polls != 4 || !allPassed(out.Results) {
		t.Fatalf("polls %d, %+v, %v", out.Polls, out, err)
	}
}

func TestAwait_should_time_out_when_the_trace_never_comes(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 1<<20, &polls)
	short := Options{Timeout: 30 * time.Millisecond, Interval: time.Millisecond, MaxInterval: 5 * time.Millisecond}

	out, err := Await(context.Background(), backend(t, KindTempo, srv.URL), traceID, []model.TraceCheck{{Span: "x"}}, short)

	if !errors.Is(err, ErrTimeout) || out.Polls < 2 {
		t.Fatalf("polls %d, %v", out.Polls, err)
	}
}

func TestAwait_should_return_the_last_verdict_when_the_trace_is_there_but_a_check_fails(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 0, &polls)
	short := Options{Timeout: 30 * time.Millisecond, Interval: time.Millisecond, MaxInterval: 5 * time.Millisecond}

	out, err := Await(context.Background(), backend(t, KindTempo, srv.URL), traceID, []model.TraceCheck{{Span: "POST /orders", MaxDuration: "1ms"}}, short)

	if err != nil || allPassed(out.Results) || out.Spans != 3 {
		t.Fatalf("%+v, %v", out, err)
	}
}

func TestAwait_should_stop_at_once_when_the_backend_refuses(t *testing.T) {
	var polls atomic.Int32
	srv := fakeBackend(t, tempoJSON, 0, &polls)
	denied, _ := New(Config{Kind: KindTempo, URL: srv.URL})

	out, err := Await(context.Background(), denied, traceID, []model.TraceCheck{{Span: "x"}}, quick())

	if !errors.Is(err, ErrRefused) || out.Polls != 1 {
		t.Fatalf("polls %d, %v", out.Polls, err)
	}
}

func TestAwait_should_keep_trying_while_the_backend_is_down_and_name_the_error(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	short := Options{Timeout: 30 * time.Millisecond, Interval: time.Millisecond, MaxInterval: 5 * time.Millisecond}
	b, _ := New(Config{Kind: KindTempo, URL: srv.URL})

	out, err := Await(context.Background(), b, traceID, []model.TraceCheck{{Span: "x"}}, short)

	if !errors.Is(err, ErrTimeout) || !strings.Contains(err.Error(), "502") || out.Polls < 2 {
		t.Fatalf("polls %d, %v", out.Polls, err)
	}
}
