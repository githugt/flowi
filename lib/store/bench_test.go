// SPDX-License-Identifier: Apache-2.0

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// benchWorkspace writes a collection of requests and flows to a temporary directory, as a team's repository would hold.
func benchWorkspace(b testing.TB, requests, flows int) (string, *Store) {
	b.Helper()
	s := newStore()
	dir := b.TempDir()
	manifest := model.Manifest{Format: 1, Meta: model.Meta{ID: "01JD0000000000000000000001", Name: "big"}}
	if err := s.Init(dir, manifest); err != nil {
		b.Fatal(err)
	}
	c := model.Collection{Root: dir, Manifest: manifest}
	var changes []FileChange
	for i := range requests {
		r := model.Request{Meta: model.Meta{ID: model.ID(fmt.Sprintf("01JD%022d", i+10)), Name: fmt.Sprintf("r%d", i)}, Path: fmt.Sprintf("group%d/r%d", i%20, i),
			File: filepath.Join(dir, "requests", fmt.Sprintf("group%d", i%20), fmt.Sprintf("r%d.req.yaml", i))}
		r.Versions = []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base_url}}/items/{{id}}",
			Headers: []model.KeyValue{{Key: "Accept", Value: "application/json"}, {Key: "X-Trace", Value: "{{trace}}"}},
			Body:    model.Body{JSON: `{"name": "{{name}}", "qty": 3, "tags": ["a", "b"]}`},
			Extract: []model.Extraction{{Name: "token", From: "body", Path: "$.token"}}}}
		data, err := s.EncodeRequest(r)
		if err != nil {
			b.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(r.File), 0o755); err != nil {
			b.Fatal(err)
		}
		changes = append(changes, FileChange{File: r.File, New: data})
		c.Requests = append(c.Requests, r)
	}
	for i := range flows {
		f := model.Flow{Meta: model.Meta{ID: model.ID(fmt.Sprintf("01JE%022d", i+10)), Name: fmt.Sprintf("f%d", i)}, Path: fmt.Sprintf("f%d", i),
			File: filepath.Join(dir, "flows", fmt.Sprintf("f%d.arazzo.yaml", i))}
		for n := range 6 {
			r := c.Requests[(i*6+n)%requests]
			f.Nodes = append(f.Nodes, model.Node{ID: fmt.Sprintf("n%d", n), Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID}}})
		}
		c.Flows = append(c.Flows, f)
	}
	for _, f := range c.Flows {
		data, err := s.EncodeFlow(c, f)
		if err != nil {
			b.Fatal(err)
		}
		changes = append(changes, FileChange{File: f.File, New: data})
	}
	if err := Apply(changes); err != nil {
		b.Fatal(err)
	}
	return dir, s
}

// BenchmarkLoad is opening a workspace of 500 requests and 100 flows, which the app does at start and on each reload.
func BenchmarkLoad(b *testing.B) {
	dir, _ := benchWorkspace(b, 500, 100)
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		s := newStore()
		c, diags, err := s.Load(dir)
		if err != nil || len(c.Requests) != 500 || len(c.Flows) != 100 {
			b.Fatalf("loaded %d requests %d flows: %v, %d diagnostics", len(c.Requests), len(c.Flows), err, len(diags))
		}
	}
}
