// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func paginateNode(params ...any) model.Node {
	n := node("paginate", append([]any{"request", "orders/list", "items", "{{page.body.data}}"}, params...)...)
	n.ID = "walk"
	return n
}

// pages makes the fake answer one body per call, in order; the last one repeats. It returns what each call was sent.
func pages(rt *fakeRuntime, bodies ...map[string]any) *[]map[string]any {
	var sent []map[string]any
	rt.requestFor = func(c RequestCall) Outcome {
		i := min(len(sent), len(bodies)-1)
		sent = append(sent, c.With)
		return Outcome{Outputs: map[string]any{"status": 200, "body": bodies[i]}}
	}
	return &sent
}

func list(ids ...int) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = map[string]any{"id": id}
	}
	return out
}

func TestPaginate_Given_a_cursor_API_When_walked_Then_every_page_is_read_and_the_cursor_is_sent_back(t *testing.T) {
	// Before: n/a. Walking a paged API took a run_till with variables for the cursor and a list to append to.
	s, _, rt := flowState()
	sent := pages(rt,
		map[string]any{"data": list(1, 2), "next": "c2"},
		map[string]any{"data": list(3, 4), "next": "c3"},
		map[string]any{"data": list(5), "next": nil})

	out := runOutcome(t, paginateNode("next", "{{page.body.next}}"), s)

	if len(out.Diags) != 0 || out.Outputs["count"] != 5 || out.Outputs["pages"] != 3 || out.Outputs["stopped"] != stopEnd {
		t.Fatalf("outcome %+v", out)
	}
	if len(*sent) != 3 || (*sent)[0]["cursor"] != "" || (*sent)[1]["cursor"] != "c2" || (*sent)[2]["cursor"] != "c3" {
		t.Errorf("each page must be asked with the cursor before it: %v", *sent)
	}
}

func TestPaginate_Given_the_offset_style_When_walked_Then_the_offset_moves_by_what_came_back_and_a_short_page_ends_it(t *testing.T) {
	s, _, rt := flowState()
	sent := pages(rt, map[string]any{"data": list(1, 2)}, map[string]any{"data": list(3, 4)}, map[string]any{"data": list(5)})

	out := runOutcome(t, paginateNode("style", "offset", "size", int64(2)), s)

	if out.Outputs["count"] != 5 || out.Outputs["stopped"] != stopEnd {
		t.Fatalf("outcome %+v", out)
	}
	if got := []any{(*sent)[0]["offset"], (*sent)[1]["offset"], (*sent)[2]["offset"]}; got[0] != 0 || got[1] != 2 || got[2] != 4 || (*sent)[0]["limit"] != 2 {
		t.Errorf("offsets %v, first request %v", got, (*sent)[0])
	}
}

func TestPaginate_Given_the_page_style_When_walked_Then_pages_count_from_one_under_the_name_given(t *testing.T) {
	s, _, rt := flowState()
	sent := pages(rt, map[string]any{"data": list(1, 2)}, map[string]any{"data": list(3)})

	out := runOutcome(t, paginateNode("style", "page", "param", "p", "size", int64(2), "size_param", "per_page"), s)

	if out.Outputs["pages"] != 2 || (*sent)[0]["p"] != 1 || (*sent)[1]["p"] != 2 || (*sent)[0]["per_page"] != 2 {
		t.Fatalf("outcome %+v sent %v", out, *sent)
	}
}

func TestPaginate_Given_an_API_that_ignores_the_cursor_Then_the_walk_stops_at_the_repeat_instead_of_going_round(t *testing.T) {
	// Before: n/a. A loop with a cursor variable never ended when the server sent the same cursor again.
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": list(1), "next": "same"})

	out := runOutcome(t, paginateNode("next", "{{page.body.next}}"), s)

	if len(out.Diags) != 0 || out.Outputs["stopped"] != stopRepeat || out.Outputs["pages"] != 2 {
		t.Fatalf("outcome %+v", out)
	}
}

func TestPaginate_Given_limits_Then_it_stops_at_them_without_failing(t *testing.T) {
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": list(1, 2, 3), "next": "x"}, map[string]any{"data": list(4, 5, 6), "next": "y"}, map[string]any{"data": list(7, 8, 9), "next": "z"})

	byPages := runOutcome(t, paginateNode("next", "{{page.body.next}}", "max_pages", int64(2)), s)
	byItems := runOutcome(t, paginateNode("next", "{{page.body.next}}", "max_items", int64(4)), s)

	if byPages.Outputs["stopped"] != stopMaxPages || byPages.Outputs["count"] != 6 || len(byPages.Diags) != 0 {
		t.Errorf("by pages %+v", byPages)
	}
	if byItems.Outputs["stopped"] != stopMaxItems || byItems.Outputs["count"] != 4 {
		t.Errorf("by items %+v", byItems)
	}
}

func TestPaginate_Given_a_unique_key_When_the_API_repeats_items_Then_they_are_dropped_and_counted(t *testing.T) {
	// Before: n/a. An offset-paged API repeats rows when rows are added during the walk; a table made from it had them twice.
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": list(1, 2)}, map[string]any{"data": list(2, 3)}, map[string]any{"data": list(4)})

	out := runOutcome(t, paginateNode("style", "offset", "size", int64(2), "unique", "{{item.id}}"), s)

	if out.Outputs["count"] != 4 || out.Outputs["duplicates"] != 1 {
		t.Fatalf("outcome %+v", out)
	}
}

func TestPaginate_Given_a_page_of_only_seen_items_Then_the_walk_stops_as_a_repeat(t *testing.T) {
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": list(1, 2)})

	out := runOutcome(t, paginateNode("style", "offset", "size", int64(2), "unique", "{{item.id}}"), s)

	if out.Outputs["stopped"] != stopRepeat || out.Outputs["count"] != 2 || out.Outputs["pages"] != 2 {
		t.Fatalf("outcome %+v", out)
	}
}

func TestPaginate_Given_a_page_that_fails_Then_the_step_fails_with_the_pages_so_far(t *testing.T) {
	s, _, rt := flowState()
	calls := 0
	rt.requestFor = func(RequestCall) Outcome {
		calls++
		if calls == 2 {
			return Outcome{Status: StatusFailed, Diags: diag.List{diag.New(diag.CodeRunExpectFailed, diag.Location{}, map[string]string{"request": "orders/list", "expected": "200", "status": "500"})}}
		}
		return Outcome{Outputs: map[string]any{"body": map[string]any{"data": list(1, 2), "next": "c2"}}}
	}

	out := runOutcome(t, paginateNode("next", "{{page.body.next}}"), s)

	if out.Status != StatusFailed || len(out.Diags) != 1 || out.Outputs["count"] != 2 || out.Outputs["pages"] != 1 {
		t.Fatalf("outcome %+v", out)
	}
}

func TestPaginate_Given_items_that_are_not_a_list_Then_the_step_fails_naming_the_field(t *testing.T) {
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": "oops"})

	out := runOutcome(t, paginateNode("next", "{{page.body.next}}"), s)

	if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeNodeParam || out.Diags[0].Args["field"] != "items" || !strings.Contains(out.Diags[0].Args["detail"], "not a list") {
		t.Fatalf("outcome %+v", out)
	}
}

func TestPaginate_Given_a_cursor_style_with_no_next_or_an_unknown_request_Then_it_fails_before_calling_anything(t *testing.T) {
	s, _, rt := flowState()
	missing := runOutcome(t, paginateNode(), s)
	rt.noRequest = true
	unknown := runOutcome(t, paginateNode("next", "{{page.body.next}}"), s)

	if len(missing.Diags) != 1 || missing.Diags[0].Code != diag.CodeNodeMissingField || missing.Diags[0].Args["field"] != "next" {
		t.Errorf("missing next %+v", missing)
	}
	if len(unknown.Diags) != 1 || unknown.Diags[0].Code != diag.CodeRunStepRequestUnknown || len(rt.requests) != 0 {
		t.Errorf("unknown request %+v, calls %d", unknown, len(rt.requests))
	}
}

func TestPaginate_Given_into_Then_the_items_are_written_one_per_line_masked(t *testing.T) {
	s, _, rt := flowState()
	pages(rt, map[string]any{"data": []any{map[string]any{"id": 1, "note": "token hunter2"}}})

	out := runOutcome(t, paginateNode("style", "offset", "size", int64(5), "into", "orders"), s)

	got := string(rt.written["saved/orders.ndjson"])
	if out.Outputs["file"] != "saved/orders.ndjson" || strings.Contains(got, "hunter2") || !strings.Contains(got, `"id":1`) || strings.Count(got, "\n") != 1 {
		t.Fatalf("outcome %+v written %q", out, got)
	}
}
