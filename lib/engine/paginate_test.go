// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func pagedFlow(f *fixture, query string, params ...any) model.Flow {
	f.addRequest("things/list", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/paged?" + query, Expect: "200"})
	walk := flowNode("walk", "paginate", append([]any{"request", "things/list", "items", "{{page.body.data}}"}, params...)...)
	return f.addFlow("walk-things", walk, flowNode("done", "log", "value", "done"))
}

func walked(t *testing.T, f *fixture, fl model.Flow) map[string]any {
	t.Helper()
	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))
	if res.Status != StatusPassed {
		t.Fatalf("status %s: %+v", res.Status, res.Diags)
	}
	for _, n := range res.Report.Nodes {
		if n.ID == "walk" {
			return n.Outputs
		}
	}
	t.Fatalf("no walk step in %+v", res.Report.Nodes)
	return nil
}

func TestPaginate_Given_a_cursor_API_When_run_Then_every_item_of_every_page_is_collected(t *testing.T) {
	// Before: n/a. Reading every page of a list took a run_till, two variables and a hand-written stop condition.
	f := newFixture(t)
	fl := pagedFlow(f, "cursor={{with.cursor}}", "next", "{{page.body.next}}")

	out := walked(t, f, fl)

	if out["count"] != 7 || out["pages"] != 3 || out["stopped"] != "end" {
		t.Fatalf("outputs %+v", out)
	}
}

func TestPaginate_Given_the_offset_and_page_styles_When_run_Then_the_same_items_come_back(t *testing.T) {
	f := newFixture(t)
	byOffset := walked(t, f, pagedFlow(f, "offset={{with.offset}}&limit={{with.limit}}", "style", "offset", "size", int64(2)))
	f2 := newFixture(t)
	byPage := walked(t, f2, pagedFlow(f2, "page={{with.page}}&limit={{with.limit}}", "style", "page", "size", int64(2)))

	for name, out := range map[string]map[string]any{"offset": byOffset, "page": byPage} {
		if out["count"] != 7 || out["pages"] != 4 || out["stopped"] != "end" {
			t.Errorf("%s: outputs %+v", name, out)
		}
	}
}

func TestPaginate_Given_max_items_When_run_Then_it_stops_with_the_limit_and_the_run_passes(t *testing.T) {
	f := newFixture(t)

	out := walked(t, f, pagedFlow(f, "cursor={{with.cursor}}", "next", "{{page.body.next}}", "max_items", int64(4)))

	if out["count"] != 4 || out["stopped"] != "max_items" || out["pages"] != 2 {
		t.Fatalf("outputs %+v", out)
	}
}
