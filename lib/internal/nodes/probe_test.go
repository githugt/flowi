// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func probeNode(kind string, params ...any) model.Node {
	n := node("probe", append([]any{"kind", kind, "request", "orders/get"}, params...)...)
	n.ID = "check"
	return n
}

// answers makes the fake answer each call with the next of the given outputs; the last repeats.
func answers(rt *fakeRuntime, outs ...map[string]any) {
	var mu sync.Mutex
	i := 0
	rt.requestFor = func(RequestCall) Outcome {
		mu.Lock()
		defer mu.Unlock()
		o := outs[min(i, len(outs)-1)]
		i++
		return Outcome{Outputs: o}
	}
}

func reply(status int, body any, headers ...string) map[string]any {
	h := map[string]any{}
	for i := 0; i < len(headers); i += 2 {
		h[headers[i]] = headers[i+1]
	}
	return map[string]any{"status": status, "body": body, "headers": h}
}

func evidenceOf(o Outcome) string {
	list, _ := o.Outputs["evidence"].([]any)
	parts := make([]string, len(list))
	for i, e := range list {
		parts[i], _ = e.(string)
	}
	return strings.Join(parts, " | ")
}

func TestProbe_Given_idempotent_and_the_same_answer_twice_Then_it_passes(t *testing.T) {
	// Before: n/a. "Same key twice, same result?" was checked by hand with two requests and a compare.
	s, _, rt := flowState()
	answers(rt, reply(201, map[string]any{"id": 7, "at": "t1"}), reply(201, map[string]any{"id": 7, "at": "t2"}))

	out := runOutcome(t, probeNode("idempotent", "ignore", []any{"$.at"}), s)

	if out.Outputs["verdict"] != verdictPass || len(out.Diags) != 0 || out.Outputs["calls"] != int64(2) {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_idempotent_and_a_second_order_made_Then_it_fails_with_both_answers_as_evidence(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(201, map[string]any{"id": 7}), reply(201, map[string]any{"id": 8}))

	out := runOutcome(t, probeNode("idempotent"), s)

	if out.Outputs["verdict"] != verdictFail || len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeRunProbeFailed || !strings.Contains(evidenceOf(out), "$.id") {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_idempotent_and_a_different_status_Then_it_fails_naming_both_statuses(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(201, nil), reply(409, nil))

	out := runOutcome(t, probeNode("idempotent"), s)

	if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), "409 where call 1 answered 201") {
		t.Fatalf("evidence %s", evidenceOf(out))
	}
}

func TestProbe_Given_on_fail_warn_Then_a_failed_probe_warns_and_the_step_passes(t *testing.T) {
	s, rec, rt := flowState()
	answers(rt, reply(201, 1), reply(201, 2))

	out := runOutcome(t, probeNode("idempotent", "on_fail", "warn"), s)

	if len(out.Diags) != 0 || len(rec.warns) != 1 || out.Outputs["verdict"] != verdictFail {
		t.Fatalf("outcome %+v warns %v", out, rec.warns)
	}
}

func TestProbe_Given_conditional_and_a_304_for_the_etag_Then_it_passes_and_sends_If_None_Match(t *testing.T) {
	// Before: n/a. Checking ETag handling took two requests, a header copied by hand and an assert.
	s, _, rt := flowState()
	answers(rt, reply(200, map[string]any{"a": 1}, "Etag", `"v1"`), reply(304, nil))

	out := runOutcome(t, probeNode("conditional"), s)

	if out.Outputs["verdict"] != verdictPass || rt.requests[1].Headers["If-None-Match"] != `"v1"` {
		t.Fatalf("outcome %+v headers %v", out, rt.requests[1].Headers)
	}
}

func TestProbe_Given_conditional_Then_a_missing_etag_a_200_and_a_304_with_a_body_each_fail(t *testing.T) {
	cases := map[string]struct {
		answers []map[string]any
		want    string
	}{
		"no etag":        {[]map[string]any{reply(200, 1)}, "no ETag header"},
		"answers 200":    {[]map[string]any{reply(200, 1, "ETag", `"v1"`), reply(200, 1)}, "got 200, not 304"},
		"304 with body":  {[]map[string]any{reply(200, 1, "ETag", `"v1"`), reply(304, "oops")}, "which a 304 must not have"},
		"lower-case key": {[]map[string]any{reply(200, 1, "etag", `"v1"`), reply(304, nil)}, ""},
	}
	for name, c := range cases {
		s, _, rt := flowState()
		answers(rt, c.answers...)

		out := runOutcome(t, probeNode("conditional"), s)

		if c.want == "" {
			if out.Outputs["verdict"] != verdictPass {
				t.Errorf("%s: %s", name, evidenceOf(out))
			}
			continue
		}
		if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), c.want) {
			t.Errorf("%s: verdict %v evidence %s", name, out.Outputs["verdict"], evidenceOf(out))
		}
	}
}

func TestProbe_Given_conditional_with_last_modified_Then_if_modified_since_is_sent(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(200, 1, "Last-Modified", "Wed, 01 Jan 2025 00:00:00 GMT"), reply(304, nil))

	out := runOutcome(t, probeNode("conditional", "validator", "last-modified"), s)

	if out.Outputs["verdict"] != verdictPass || rt.requests[1].Headers["If-Modified-Since"] != "Wed, 01 Jan 2025 00:00:00 GMT" {
		t.Fatalf("outcome %+v", out)
	}
}

func TestProbe_Given_a_race_and_one_winner_Then_it_passes_and_counts_each_status(t *testing.T) {
	// Before: n/a. A double-spend or double-redeem race could only be seen by luck, one call at a time.
	s, _, rt := flowState()
	var mu sync.Mutex
	won := false
	rt.requestFor = func(RequestCall) Outcome {
		mu.Lock()
		defer mu.Unlock()
		if !won {
			won = true
			return Outcome{Outputs: reply(200, nil)}
		}
		return Outcome{Outputs: reply(409, nil)}
	}

	out := runOutcome(t, probeNode("race", "times", int64(8)), s)

	st, _ := out.Outputs["statuses"].(map[string]any)
	if out.Outputs["verdict"] != verdictPass || out.Outputs["wins"] != int64(1) || st["409"] != int64(7) || out.Outputs["calls"] != int64(8) {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_a_race_and_every_call_wins_Then_it_fails_saying_how_many_should_have(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(200, nil))

	out := runOutcome(t, probeNode("race", "times", int64(4)), s)

	if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), "4 of 4 simultaneous calls succeeded, 1 should have") {
		t.Fatalf("evidence %s", evidenceOf(out))
	}
}

func TestProbe_Given_a_race_with_succeeds_zero_Then_a_server_that_lets_none_win_passes(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(403, nil))

	out := runOutcome(t, probeNode("race", "times", int64(3), "succeeds", int64(0)), s)

	if out.Outputs["verdict"] != verdictPass {
		t.Fatalf("evidence %s", evidenceOf(out))
	}
}

func TestProbe_Given_a_rate_limit_with_Retry_After_Then_it_waits_that_long_and_passes_when_let_in(t *testing.T) {
	// Before: n/a. A 429 test needed a loop, a stop condition and a delay written by hand.
	s, _, rt := flowState()
	answers(rt, reply(200, nil), reply(200, nil), reply(429, nil, "Retry-After", "3"), reply(200, nil))

	out := runOutcome(t, probeNode("rate_limit"), s)

	if out.Outputs["verdict"] != verdictPass || out.Outputs["limited_after"] != int64(2) || out.Outputs["retry_after"] != "3s" || len(rt.sleeps) != 1 || rt.sleeps[0] != 3*time.Second {
		t.Fatalf("outcome %+v sleeps %v evidence %s", out, rt.sleeps, evidenceOf(out))
	}
}

func TestProbe_Given_a_429_that_does_not_say_when_to_come_back_Then_it_fails(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(429, nil))

	out := runOutcome(t, probeNode("rate_limit"), s)

	if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), "no usable Retry-After") || len(rt.sleeps) != 0 {
		t.Fatalf("evidence %s", evidenceOf(out))
	}
}

func TestProbe_Given_still_429_after_the_wait_Then_it_fails(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(429, nil, "Retry-After", "1"))

	out := runOutcome(t, probeNode("rate_limit"), s)

	if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), "still 429 after waiting") {
		t.Fatalf("evidence %s", evidenceOf(out))
	}
}

func TestProbe_Given_a_Retry_After_over_max_wait_or_no_limit_at_all_Then_it_is_inconclusive_and_does_not_fail(t *testing.T) {
	s, _, rt := flowState()
	answers(rt, reply(429, nil, "Retry-After", "600"))
	long := runOutcome(t, probeNode("rate_limit", "max_wait", "30s"), s)
	if long.Outputs["verdict"] != verdictInconclusive || len(long.Diags) != 0 || len(rt.sleeps) != 0 {
		t.Errorf("long wait: %+v", long)
	}

	s2, _, rt2 := flowState()
	answers(rt2, reply(200, nil))
	none := runOutcome(t, probeNode("rate_limit", "max_calls", int64(5)), s2)
	if none.Outputs["verdict"] != verdictInconclusive || len(none.Diags) != 0 || none.Outputs["calls"] != int64(5) {
		t.Errorf("no limit: %+v", none)
	}
}

func TestProbe_Given_a_Retry_After_date_Then_it_is_the_time_until_then(t *testing.T) {
	now := time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)

	got, ok := retryAfter(now.Add(90*time.Second).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"), now)
	past, okPast := retryAfter(now.Add(-time.Hour).UTC().Format("Mon, 02 Jan 2006 15:04:05 GMT"), now)
	_, okBad := retryAfter("soon", now)

	if !ok || got != 90*time.Second || !okPast || past != 0 || okBad {
		t.Errorf("got %v %v, past %v %v, bad %v", got, ok, past, okPast, okBad)
	}
}

// pagedBy makes the fake serve ids 1..total by the limit and offset it is sent. A server with a bug at a page edge is
// made by jumpAt: a page of that limit starting at that offset starts one item later.
func pagedBy(rt *fakeRuntime, total int, jumpLimit, jumpOffset int) {
	rt.requestFor = func(c RequestCall) Outcome {
		limit, _ := c.With["limit"].(int)
		offset, _ := c.With["offset"].(int)
		if limit == jumpLimit && offset == jumpOffset {
			offset++
		}
		items := []any{}
		for id := offset + 1; id <= min(offset+limit, total); id++ {
			items = append(items, map[string]any{"id": id})
		}
		return Outcome{Outputs: reply(200, map[string]any{"data": items})}
	}
}

func paginationProbe(extra ...any) model.Node {
	return probeNode("pagination", append([]any{"style", "offset", "items", "{{page.body.data}}", "unique", "{{item.id}}", "size", int64(4)}, extra...)...)
}

func TestProbe_Given_pagination_that_agrees_between_page_sizes_Then_it_passes(t *testing.T) {
	// Before: n/a. A walk that loses or repeats an item at a page edge was found when someone noticed a gap.
	s, _, rt := flowState()
	pagedBy(rt, 10, 0, -1)

	out := runOutcome(t, paginationProbe(), s)

	if out.Outputs["verdict"] != verdictPass || len(out.Diags) != 0 {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_pagination_that_skips_an_item_at_a_page_edge_with_one_page_size_Then_it_fails_naming_the_item(t *testing.T) {
	s, _, rt := flowState()
	pagedBy(rt, 10, 4, 4) // with pages of 4, the page at offset 4 starts one late: item 5 is never sent

	out := runOutcome(t, paginationProbe(), s)

	large, _ := out.Outputs["only_large"].([]any)
	if out.Outputs["verdict"] != verdictFail || len(large) != 1 || large[0] != "5" || !strings.Contains(evidenceOf(out), "only with pages of 8, not of 4, e.g. 5") {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_pagination_that_repeats_an_item_Then_it_fails_with_the_repeat_count(t *testing.T) {
	s, _, rt := flowState()
	rt.requestFor = func(c RequestCall) Outcome { // every page starts one item early, so the last of one page opens the next
		limit, _ := c.With["limit"].(int)
		offset, _ := c.With["offset"].(int)
		items := []any{}
		for id := max(offset, 1); id <= min(offset+limit, 10); id++ {
			items = append(items, map[string]any{"id": id})
		}
		return Outcome{Outputs: reply(200, map[string]any{"data": items})}
	}

	out := runOutcome(t, paginationProbe(), s)

	if out.Outputs["verdict"] != verdictFail || !strings.Contains(evidenceOf(out), "repeated") {
		t.Fatalf("outcome %+v evidence %s", out, evidenceOf(out))
	}
}

func TestProbe_Given_pagination_without_unique_or_a_request_the_collection_lacks_Then_it_fails_before_calling(t *testing.T) {
	s, _, rt := flowState()
	noKey := runOutcome(t, probeNode("pagination", "items", "{{page.body.data}}"), s)
	rt.noRequest = true
	unknown := runOutcome(t, probeNode("race"), s)

	if len(noKey.Diags) != 1 || noKey.Diags[0].Code != diag.CodeNodeMissingField || noKey.Diags[0].Args["field"] != "unique" {
		t.Errorf("no unique: %+v", noKey)
	}
	if len(unknown.Diags) != 1 || unknown.Diags[0].Code != diag.CodeRunStepRequestUnknown || len(rt.requests) != 0 {
		t.Errorf("unknown request: %+v calls %d", unknown, len(rt.requests))
	}
}

func TestProbe_Given_a_call_that_cannot_be_sent_Then_the_probe_ends_with_that_failure_not_a_verdict(t *testing.T) {
	s, _, rt := flowState()
	rt.requestFor = func(RequestCall) Outcome {
		return Outcome{Status: StatusError, Diags: diag.List{diag.New(diag.CodeRunStepRequestUnknown, diag.Location{}, map[string]string{"node": "x", "request": "y"})}}
	}

	out := runOutcome(t, probeNode("idempotent"), s)

	if out.Status != StatusError || len(out.Diags) != 1 || out.Outputs["verdict"] != nil {
		t.Fatalf("outcome %+v", out)
	}
}
