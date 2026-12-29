// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func bigJSON(n int) []byte {
	items := make([]map[string]any, n)
	for i := range items {
		items[i] = map[string]any{"id": fmt.Sprintf("ord_%04d", i), "status": []string{"open", "paid", "failed"}[i%3], "note": strings.Repeat("x", 60)}
	}
	data, _ := json.Marshal(map[string]any{"total": n, "items": items})
	return data
}

func TestSummarize_Given_a_large_JSON_payload_Then_the_outline_is_small_and_shows_the_structure(t *testing.T) {
	// Before: a body over 32 KB was cut at that size, so the model saw an unfinished document and no way to the rest.
	data := bigJSON(2000)

	sh := Summarize(data, "application/json")

	out := compactJSON(sh)
	if sh.Kind != "json" || sh.Bytes != len(data) || len(out) > 1200 {
		t.Fatalf("kind %s, %d bytes, outline %d bytes", sh.Kind, sh.Bytes, len(out))
	}
	for _, want := range []string{`"array":2000`, `"total":2000`, `ord_0000`} {
		if !strings.Contains(out, want) {
			t.Errorf("outline lacks %s: %s", want, out)
		}
	}
}

func TestSummarize_Given_text_and_binary_Then_the_first_lines_or_just_the_size_are_given(t *testing.T) {
	text := Summarize([]byte("a\nb\nc\nd\ne\nf\ng\n"), "text/plain")
	bin := Summarize([]byte{0xff, 0xfe, 0x00}, "image/png")

	if text.Kind != "text" || text.Lines != 7 || len(text.Outline.([]string)) != shapeLines {
		t.Errorf("text %+v", text)
	}
	if bin.Kind != "binary" || bin.Outline != nil {
		t.Errorf("binary %+v", bin)
	}
}

func TestBlobs_Given_more_than_the_store_holds_Then_the_least_recently_used_go_first_and_a_gone_handle_says_how_to_recover(t *testing.T) {
	b := NewBlobs()
	b.max, b.each = 100, 60
	first, _ := b.Put("one", "text/plain", []byte(strings.Repeat("a", 50)))
	second, _ := b.Put("two", "text/plain", []byte(strings.Repeat("b", 50)))
	if _, f := b.Get(first); f != nil { // touching the first makes the second the oldest
		t.Fatal(f)
	}

	third, _ := b.Put("three", "text/plain", []byte(strings.Repeat("c", 50)))
	_, gone := b.Get(second)
	_, over := b.Put("huge", "text/plain", make([]byte, 61))

	if gone == nil || gone.Code != CodeExpiredHandle || !strings.Contains(gone.Text(), "again") {
		t.Errorf("a dropped handle: %v", gone)
	}
	if over {
		t.Error("a payload over the size of one was kept")
	}
	if _, f := b.Get(third); f != nil {
		t.Error("the newest was dropped")
	}
}

func readOf(t *testing.T, data []byte, o ReadOptions, budget int) (Slice, *Failure) {
	t.Helper()
	b := NewBlobs()
	h, _ := b.Put("response of auth/login", "application/json", data)
	blob, f := b.Get(h)
	if f != nil {
		t.Fatal(f)
	}
	return blob.Read(o, budget)
}

func TestRead_Given_a_JSON_Pointer_or_a_JSONPath_Then_only_that_slice_comes_back(t *testing.T) {
	data := bigJSON(50)

	byPointer, f1 := readOf(t, data, ReadOptions{Path: "/items/3/id"}, 2000)
	byPath, f2 := readOf(t, data, ReadOptions{Path: "$.items[?@.status=='failed'].id"}, 2000)

	if f1 != nil || byPointer.Value != "ord_0003" {
		t.Errorf("pointer: %v %+v", f1, byPointer)
	}
	ids, _ := byPath.Value.([]any)
	if f2 != nil || len(ids) != 16 || ids[0] != "ord_0002" {
		t.Errorf("path: %v %d ids %+v", f2, len(ids), byPath)
	}
}

func TestRead_Given_an_array_over_the_budget_Then_a_page_comes_back_with_the_offset_of_the_next(t *testing.T) {
	data := bigJSON(300)

	page, f := readOf(t, data, ReadOptions{Path: "/items"}, 1500)

	items, _ := page.Value.([]any)
	if f != nil || len(items) == 0 || len(items) >= 300 || page.Total != 300 || page.NextOffset != len(items) || !strings.Contains(page.Note, "offset") {
		t.Fatalf("%v: %d items, total %d, next %d, note %q", f, len(items), page.Total, page.NextOffset, page.Note)
	}
	if len(compactJSON(page.Value)) > 1500 {
		t.Error("the page is over the budget")
	}
	next, _ := readOf(t, data, ReadOptions{Path: "/items", Offset: page.NextOffset}, 1500)
	if first := next.Value.([]any)[0].(map[string]any)["id"]; first != fmt.Sprintf("ord_%04d", page.NextOffset) {
		t.Errorf("the next page starts at %v", first)
	}
}

func TestRead_Given_an_object_over_the_budget_Then_an_outline_asks_for_a_narrower_path_instead_of_a_cut(t *testing.T) {
	page, f := readOf(t, bigJSON(300), ReadOptions{}, 1000)

	if f != nil || page.Value != nil || page.Outline == nil || !strings.Contains(page.Note, "narrow Path") {
		t.Errorf("%v %+v", f, page)
	}
}

func TestRead_Given_a_path_that_matches_nothing_Then_the_keys_and_the_nearest_one_are_offered(t *testing.T) {
	_, f := readOf(t, bigJSON(5), ReadOptions{Path: "/itemz"}, 1000)

	if f == nil || f.Code != CodeNotFound || len(f.Suggest) == 0 || f.Suggest[0] != "items" {
		t.Errorf("%+v", f)
	}
	_, bad := readOf(t, bigJSON(5), ReadOptions{Path: "items"}, 1000)
	if bad == nil || bad.Code != CodeInvalidArguments {
		t.Errorf("a path with neither / nor $: %+v", bad)
	}
}

func TestRead_Given_text_Then_grep_keeps_matching_lines_with_context_and_paging_walks_the_rest(t *testing.T) {
	var lines []string
	for i := 1; i <= 100; i++ {
		lines = append(lines, fmt.Sprintf("line %d", i))
	}
	lines[49] = "ERROR something broke"
	text := []byte(strings.Join(lines, "\n"))

	hit, _ := readOf(t, text, ReadOptions{Grep: "error", Context: 1}, 500)
	page, _ := readOf(t, text, ReadOptions{Limit: 10, Offset: 20}, 500)

	if !strings.Contains(hit.Text, "50: ERROR something broke") || !strings.Contains(hit.Text, "49: line 49") || strings.Contains(hit.Text, "line 80") {
		t.Errorf("grep: %q", hit.Text)
	}
	if page.Total != 100 || !strings.HasPrefix(page.Text, "line 21") || page.NextOffset != 30 {
		t.Errorf("page: %+v", page)
	}
}

func TestClosest_Given_a_misspelled_name_Then_the_nearest_known_names_come_first(t *testing.T) {
	got := Closest("auth/logn", []string{"auth/logout", "auth/login", "orders/list"}, 2)

	if len(got) != 2 || got[0] != "auth/login" {
		t.Errorf("%v", got)
	}
}
