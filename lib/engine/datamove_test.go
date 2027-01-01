// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// tableDouble stands in for a database: it records every statement with its parameters and answers selects with rows.
type tableDouble struct {
	mu   sync.Mutex
	ran  []string
	rows [][]any
}

func (d *tableDouble) Run(_ context.Context, q dataset.Query) (dataset.Result, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.ran = append(d.ran, q.Statement+" "+strings.Join(q.Params, ","))
	if strings.HasPrefix(q.Statement, "SELECT") {
		return dataset.Result{Columns: []string{"id"}, Rows: d.rows}, nil
	}
	return dataset.Result{}, nil
}

func TestDataMove_Given_a_paged_API_When_each_item_is_inserted_Then_every_page_lands_in_the_table(t *testing.T) {
	// Before: copying a list from an API into a table took a hand-written loop over pages and a script for the insert.
	f := newFixture(t)
	table := &tableDouble{}
	f.dataset = table
	f.addRequest("things/list", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/paged?cursor={{with.cursor}}", Expect: "200"})
	insert := f.addRequest("things/insert", datasetVersion(model.Dataset{Query: "INSERT INTO things (id) VALUES ($1)", Params: []string{"{{with.id}}"}}))
	walk := flowNode("walk", "paginate", "request", "things/list", "items", "{{page.body.data}}", "next", "{{page.body.next}}")
	store := model.Node{ID: "store", Type: "batch", Needs: []string{"walk"}, Params: []model.Field{{Key: "over", Value: "{{nodes.walk.items}}"}}, Body: []model.Node{
		requestNode("put", insert, model.KeyValue{Key: "id", Value: "{{item.id}}"}),
	}}
	fl := f.addFlow("copy-things", walk, store)

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusPassed {
		t.Fatalf("status %s: %+v", res.Status, res.Diags)
	}
	want := []string{}
	for id := 1; id <= pagedItems; id++ {
		want = append(want, "INSERT INTO things (id) VALUES ($1) "+string(rune('0'+id)))
	}
	if !slices.Equal(table.ran, want) {
		t.Fatalf("statements %v", table.ran)
	}
}

func TestDataMove_Given_table_rows_When_each_is_posted_with_its_removal_registered_Then_the_ledger_has_one_entry_per_row_and_a_failed_run_removes_them(t *testing.T) {
	// Before: rows pushed to an API from a table left their copies behind when the run failed halfway.
	f := newFixture(t)
	f.dataset = &tableDouble{rows: [][]any{{int64(1)}, {int64(2)}, {int64(3)}}}
	sel := f.addRequest("things/select", datasetVersion(model.Dataset{Query: "SELECT id FROM things"}))
	pushReq := f.addRequest("things/push", model.RequestVersion{Method: "POST", URL: "{{env.base_url}}/echo/made/{{with.id}}", Expect: "200"})
	f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/echo/gone/{{with.id}}"})
	read := requestNode("read", sel)
	push := model.Node{ID: "push", Type: "batch", Needs: []string{"read"}, Params: []model.Field{{Key: "over", Value: "{{nodes.read.body.rows}}"}}, Body: []model.Node{
		requestNode("send", pushReq, model.KeyValue{Key: "id", Value: "{{item.id}}"}),
		{ID: "undo", Type: "cleanup", Needs: []string{"send"}, Params: []model.Field{{Key: "request", Value: "things/remove"}, {Key: "with", Value: []model.Field{{Key: "id", Value: "{{item.id}}"}}}, {Key: "remove_when", Value: "failed"}}},
	}}
	boom := model.Node{ID: "boom", Type: "assert", Needs: []string{"push"}, Params: []model.Field{{Key: "check", Value: "1 == 2"}}}
	fl := f.addFlow("push-things", read, push, boom)

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusFailed || len(res.Report.Resources) != 3 {
		t.Fatalf("status %s resources %+v", res.Status, res.Report.Resources)
	}
	for _, r := range res.Report.Resources {
		if r.State != report.ResourceCleaned {
			t.Errorf("resource %+v", r)
		}
	}
	posted, removed := 0, 0
	for _, p := range removedIDs(f) {
		switch {
		case strings.HasPrefix(p, "/echo/made/"):
			posted++
		case strings.HasPrefix(p, "/echo/gone/"):
			removed++
		}
	}
	if posted != 3 || removed != 3 {
		t.Fatalf("posted %d removed %d (%v)", posted, removed, removedIDs(f))
	}
}
