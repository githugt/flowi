// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// benchAPI answers /small with a few bytes and /big with about 320 KB of JSON, so a benchmark can tell the cost of
// the send itself from the cost of a big response.
func benchAPI(b *testing.B) *httptest.Server {
	b.Helper()
	var big strings.Builder
	big.WriteString(`{"items":[`)
	for i := range 2000 {
		if i > 0 {
			big.WriteByte(',')
		}
		fmt.Fprintf(&big, `{"id":%d,"name":"item %d","email":"user%d@example.test","tags":["a","b","c"],"price":%d.5}`, i, i, i, i)
	}
	big.WriteString(`]}`)
	mux := http.NewServeMux()
	mux.HandleFunc("/small", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"id":7}`))
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(big.String()))
	})
	srv := httptest.NewServer(mux)
	b.Cleanup(srv.Close)
	return srv
}

func benchSend(b *testing.B, path string, pooled bool) {
	f := newFixture(b)
	api := benchAPI(b)
	r := f.addRequest("bench", model.RequestVersion{Method: "GET", URL: api.URL + path,
		Extract: []model.Extraction{{Name: "id", From: "body", Path: "$.id"}}})
	in := f.input(r)
	d := f.deps()
	if pooled {
		d.SendPool = &httpx.Pool{}
		b.Cleanup(d.SendPool.Close)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s := StartSend(context.Background(), d, in)
		for range s.Events() { // drained as the app does
		}
		if res := s.Wait(); res.Record == nil || res.Err != nil {
			b.Fatalf("send %s: %v", res.Status, res.Err)
		}
	}
}

func BenchmarkSend_small(b *testing.B) { benchSend(b, "/small", false) }
func BenchmarkSend_big(b *testing.B)   { benchSend(b, "/big", false) }

// BenchmarkSend_small_pooled is the same send over the workspace's shared transports: the connection is kept.
func BenchmarkSend_small_pooled(b *testing.B) { benchSend(b, "/small", true) }

// BenchmarkRunFlow_batch runs 100 sends, 8 at a time, with an assert and a log after each.
func BenchmarkRunFlow_batch(b *testing.B) {
	f := newFixture(b)
	api := benchAPI(b)
	r := f.addRequest("bench", model.RequestVersion{Method: "GET", URL: api.URL + "/small",
		Extract: []model.Extraction{{Name: "id", From: "body", Path: "$.id"}}})
	body := []model.Node{
		{ID: "call", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID}}},
		assertNode("ok", "nodes.call.status == 200"),
		flowNode("note", "log", "value", "{{nodes.call.id}} {{index}}"),
	}
	fl := f.addFlow("bench", batchOf("many", timesParams(100, 8), body...))
	d := f.deps()
	in := f.runInput(fl)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		run := StartRun(context.Background(), d, in)
		for range run.Events() {
		}
		if res := run.Wait(); res.Status != StatusPassed {
			b.Fatalf("run %s", res.Status)
		}
	}
}

func benchRecord() *Record {
	items := make([]any, 2000)
	for i := range items {
		items[i] = map[string]any{"id": fmt.Sprint(i), "name": "item", "email": "u@example.test", "tags": []any{"a", "b"}, "price": 9.5}
	}
	return &Record{Status: 200, Body: Body{ContentType: "application/json", JSON: map[string]any{"items": items}}}
}

// BenchmarkSaveRecord is writing one big response to the data directory.
func BenchmarkSaveRecord(b *testing.B) {
	rec, dir := benchRecord(), b.TempDir()
	b.ReportAllocs()
	for range b.N {
		if _, err := saveRecord(rec, dir, "last", vault.Masker{}); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSaveRecord_marshalIndent is what saveRecord did before: MarshalIndent and a copy to add the newline.
func BenchmarkSaveRecord_marshalIndent(b *testing.B) {
	rec, dir := benchRecord(), b.TempDir()
	b.ReportAllocs()
	for range b.N {
		data, err := json.MarshalIndent(rec.Masked(vault.Masker{}), "", "  ")
		if err != nil {
			b.Fatal(err)
		}
		if err := writeFileAtomic(filepath.Join(dir, "last.json"), append(data, '\n'), dataFileMode); err != nil {
			b.Fatal(err)
		}
	}
}

// bigResponse is a received 320 KB JSON body.
func bigResponse(b *testing.B) *httpx.Response {
	api := benchAPI(b)
	res, err := http.Get(api.URL + "/big") //nolint:noctx // a benchmark fixture on a local server
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		b.Fatal(err)
	}
	return &httpx.Response{Status: 200, Header: http.Header{"Content-Type": {"application/json"}}, Body: raw, Size: int64(len(raw))}
}

// BenchmarkResponseBody_big is recording a received 320 KB JSON body and reading its tree once: the copies and the
// parse after the transport. The body is parsed on first read, so this is the whole cost when something reads it.
func BenchmarkResponseBody_big(b *testing.B) {
	resp := bigResponse(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(resp.Body)))
	b.ResetTimer()
	for range b.N {
		if got := responseBody(resp); got.Parsed() == nil {
			b.Fatal("not parsed")
		}
	}
}

// BenchmarkResponseBody_bigUnread is the same body when nothing reads it: what a send costs that only shows the text.
func BenchmarkResponseBody_bigUnread(b *testing.B) {
	resp := bigResponse(b)
	b.ReportAllocs()
	b.SetBytes(int64(len(resp.Body)))
	b.ResetTimer()
	for range b.N {
		if got := responseBody(resp); got.Text == "" {
			b.Fatal("no text")
		}
	}
}
