// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The kinds of behaviour a probe checks.
const (
	probeIdempotent  = "idempotent"  // the same call twice does the same thing
	probeConditional = "conditional" // an unchanged resource answers 304 to its validator
	probeRace        = "race"        // N calls at the same instant: exactly as many win as should
	probeRateLimit   = "rate_limit"  // the API limits, says when to come back, and lets the caller in then
	probePagination  = "pagination"  // walking with two page sizes gives the same items
)

// A probe's verdict. Inconclusive is not a failure: the probe could not tell (no limit was reached, say).
const (
	verdictPass         = "pass"
	verdictFail         = "fail"
	verdictInconclusive = "inconclusive"
)

const (
	maxRaceTimes     = 50
	defaultRaceTimes = 5
	maxRateCalls     = 1000
	defaultRateCalls = 100
	defaultMaxWait   = 60 * time.Second
)

func probeSpec() Spec {
	return Spec{
		Type: "probe", Group: "Check", Summary: "Check how an API behaves, not what one answer holds: repeated calls, validators, races, rate limits, paging. Gives a verdict and the evidence.",
		Params: []Param{
			{Name: "kind", Kind: ParamEnum, Required: true, Enum: []string{probeIdempotent, probeConditional, probeRace, probeRateLimit, probePagination}, Doc: "idempotent: the same call twice answers the same. conditional: the validator (ETag) of an answer gets 304. race: N calls at once, exactly `succeeds` of them win. rate_limit: calls until the API limits, then waits as told and checks it lets the caller in. pagination: walks with two page sizes and compares the items."},
			{Name: "request", Kind: ParamString, Required: true, Doc: "The path of the request to probe."},
			{Name: "with", Kind: ParamMap, Doc: "Values the request is sent with, rendered once: an idempotency key given here is the same on every call."},
			{Name: "ignore", Kind: ParamAny, Doc: "idempotent: paths left out of the comparison of the answers (a timestamp), like compare."},
			{Name: "repeat", Kind: ParamInt, Min: 2, Max: 10, Doc: "idempotent: how many times to send it (default 2)."},
			{Name: "validator", Kind: ParamEnum, Enum: []string{"etag", "last-modified"}, Default: "etag", Doc: "conditional: which validator the API gives and is sent back."},
			{Name: "times", Kind: ParamInt, Min: 2, Max: maxRaceTimes, Doc: "race: how many calls are released together (default 5)."},
			{Name: "succeeds", Kind: ParamInt, Min: 0, Max: maxRaceTimes, Doc: "race: how many may answer with a 2xx status (default 1: a coupon is redeemed once)."},
			{Name: "max_calls", Kind: ParamInt, Min: 1, Max: maxRateCalls, Doc: "rate_limit: stop looking for the limit after this many calls (default 100). The calls are real: point it at a place that can take them."},
			{Name: "max_wait", Kind: ParamText, Doc: `rate_limit: the longest Retry-After it will wait for (default "60s"); a longer one is inconclusive.`},
			{Name: "items", Kind: ParamText, Doc: "pagination: where a page's list is, as for paginate."},
			{Name: "next", Kind: ParamText, Doc: "pagination: where the next cursor is, as for paginate."},
			{Name: "style", Kind: ParamEnum, Enum: []string{pageCursor, pageOffset, pagePage}, Default: pageCursor, Doc: "pagination: how the API pages."},
			{Name: "param", Kind: ParamString, Doc: "pagination: the name of the position the request reads."},
			{Name: "size", Kind: ParamInt, Min: 1, Doc: "pagination: the first page size; the second is twice it (default 5)."},
			{Name: "size_param", Kind: ParamString, Doc: "pagination: the name of the page size the request reads (default limit)."},
			{Name: "unique", Kind: ParamText, Doc: "pagination: what identifies an item, as for paginate. Required: it is how the two walks are compared."},
			{Name: "max_pages", Kind: ParamInt, Min: 1, Max: maxPagesLimit, Doc: "pagination: the page limit of each walk."},
			{Name: "on_fail", Kind: ParamEnum, Enum: []string{"error", "warn"}, Default: "error"},
		},
		Run: runProbe,
	}
}

// verdictOf is what a probe found: pass or fail with a line of evidence for each thing it looked at.
type verdictOf struct {
	verdict  string
	evidence []string
	extra    map[string]any
}

func (v *verdictOf) note(format string, args ...any) {
	v.evidence = append(v.evidence, fmt.Sprintf(format, args...))
}

// fail records why it failed; the first failure is the one the message shows.
func (v *verdictOf) fail(format string, args ...any) {
	v.verdict = verdictFail
	v.note(format, args...)
}

func runProbe(ctx context.Context, n model.Node, s *State) Outcome {
	ref, ok := s.Runtime.ResolveRequest(stringParam(n, "request"))
	if !ok {
		return failed(n, diag.CodeRunStepRequestUnknown, map[string]string{"request": stringParam(n, "request")})
	}
	with, out := withValues(n, s)
	if out.Diags.HasErrors() {
		return out
	}
	v := &verdictOf{verdict: verdictPass, extra: map[string]any{}}
	kind := stringParam(n, "kind")
	var calls int
	switch kind {
	case probeIdempotent:
		calls, out = probeIdempotentCall(ctx, n, s, ref, with, v)
	case probeConditional:
		calls, out = probeConditionalCall(ctx, n, s, ref, with, v)
	case probeRace:
		calls, out = probeRaceCall(ctx, n, s, ref, with, v)
	case probeRateLimit:
		calls, out = probeRateLimitCall(ctx, n, s, ref, with, v)
	case probePagination:
		calls, out = probePaginationCall(ctx, n, s, v)
	default:
		return failed(n, diag.CodeNodeParam, map[string]string{"field": "kind", "detail": "must be one of idempotent, conditional, race, rate_limit, pagination"})
	}
	if out.Diags.HasErrors() || out.Status != "" {
		return out
	}
	evidence := make([]any, len(v.evidence))
	for i, line := range v.evidence {
		evidence[i] = line
	}
	outputs := map[string]any{"verdict": v.verdict, "kind": kind, "evidence": evidence, "calls": int64(calls)}
	for k, val := range v.extra {
		outputs[k] = val
	}
	if v.verdict != verdictFail {
		return Outcome{Outputs: outputs}
	}
	d := diag.New(diag.CodeRunProbeFailed, diag.Location{}, map[string]string{"node": n.Label(), "kind": kind, "first": v.evidence[len(v.evidence)-1]})
	if stringParam(n, "on_fail") == "warn" {
		s.Emit.Warn(d)
		return Outcome{Outputs: outputs}
	}
	return Outcome{Outputs: outputs, Diags: diag.List{d}}
}

// callOnce sends the request. A transport or rendering failure ends the probe as that outcome; an answer of any
// status is evidence, not a failure of the probe.
func callOnce(ctx context.Context, s *State, ref model.Ref, with map[string]any, headers map[string]string) (map[string]any, Outcome) {
	got := s.Runtime.Request(ctx, RequestCall{Ref: ref, With: with, Headers: headers})
	if got.Outputs == nil || got.Outputs["status"] == nil {
		if got.Status == "" || got.Status == StatusPassed {
			got.Status = StatusError
		}
		return nil, got
	}
	return got.Outputs, Outcome{}
}

// headerOfOutputs reads a response header whatever its case.
func headerOfOutputs(o map[string]any, name string) string {
	h, _ := o["headers"].(map[string]any)
	for k, v := range h {
		if strings.EqualFold(k, name) {
			return fmt.Sprint(v)
		}
	}
	return ""
}

func probeIdempotentCall(ctx context.Context, n model.Node, s *State, ref model.Ref, with map[string]any, v *verdictOf) (int, Outcome) {
	times := intParam(n, "repeat", 2)
	var ignore []string
	if raw, ok := param(n, "ignore"); ok {
		if list, isList := raw.([]any); isList {
			for _, item := range list {
				ignore = append(ignore, fmt.Sprint(item))
			}
		}
	}
	var first map[string]any
	for i := 0; i < times; i++ {
		got, out := callOnce(ctx, s, ref, with, nil)
		if out.Status != "" || out.Diags.HasErrors() {
			return i, out
		}
		status := statusOfOutputs(got)
		if i == 0 {
			first = got
			v.note("call 1 answered %d", status)
			continue
		}
		if status != statusOfOutputs(first) {
			v.fail("call %d answered %d where call 1 answered %d", i+1, status, statusOfOutputs(first))
			continue
		}
		if diffs := Compare(first["body"], got["body"], ignore); len(diffs) > 0 {
			v.fail("call %d answered %d like call 1 but its body differs: %s", i+1, status, describeDifference(diffs[0], false))
			continue
		}
		v.note("call %d answered %d with the same body", i+1, status)
	}
	return times, Outcome{}
}

func probeConditionalCall(ctx context.Context, n model.Node, s *State, ref model.Ref, with map[string]any, v *verdictOf) (int, Outcome) {
	header, sendBack := "ETag", "If-None-Match"
	if stringParam(n, "validator") == "last-modified" {
		header, sendBack = "Last-Modified", "If-Modified-Since"
	}
	first, out := callOnce(ctx, s, ref, with, nil)
	if out.Status != "" || out.Diags.HasErrors() {
		return 0, out
	}
	value := headerOfOutputs(first, header)
	v.note("call 1 answered %d", statusOfOutputs(first))
	if value == "" {
		v.fail("the answer has no %s header to send back", header)
		return 1, Outcome{}
	}
	v.note("call 1 gave %s: %s", header, value)
	second, out := callOnce(ctx, s, ref, with, map[string]string{sendBack: value})
	if out.Status != "" || out.Diags.HasErrors() {
		return 1, out
	}
	status := statusOfOutputs(second)
	switch {
	case status != http.StatusNotModified:
		v.fail("call 2 sent %s %s and got %d, not 304", sendBack, value, status)
	case fmt.Sprint(second["body"]) != "" && second["body"] != nil:
		v.fail("call 2 got 304 but with a body, which a 304 must not have")
	default:
		v.note("call 2 sent %s and got 304 with no body", sendBack)
	}
	return 2, Outcome{}
}

func probeRaceCall(ctx context.Context, n model.Node, s *State, ref model.Ref, with map[string]any, v *verdictOf) (int, Outcome) {
	times := intParam(n, "times", defaultRaceTimes)
	want := intParam(n, "succeeds", 1)
	type answer struct {
		status int
		out    Outcome
	}
	answers := make([]answer, times)
	start := make(chan struct{})
	var ready, done sync.WaitGroup
	for i := 0; i < times; i++ {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			got, out := callOnce(ctx, s, ref, with, nil)
			answers[i] = answer{statusOfOutputs(got), out}
		}()
	}
	ready.Wait()
	close(start) // every call is waiting: they leave together
	done.Wait()
	counts := map[int]int{}
	wins := 0
	for _, a := range answers {
		if a.out.Status != "" || a.out.Diags.HasErrors() {
			return times, a.out
		}
		counts[a.status]++
		if a.status >= 200 && a.status < 300 {
			wins++
		}
	}
	codes := make([]int, 0, len(counts))
	for c := range counts {
		codes = append(codes, c)
	}
	sort.Ints(codes)
	statuses := map[string]any{}
	for _, c := range codes {
		v.note("%d call(s) answered %d", counts[c], c)
		statuses[strconv.Itoa(c)] = int64(counts[c])
	}
	v.extra["statuses"], v.extra["wins"] = statuses, int64(wins)
	if wins != want {
		v.fail("%d of %d simultaneous calls succeeded, %d should have", wins, times, want)
	}
	return times, Outcome{}
}

func probeRateLimitCall(ctx context.Context, n model.Node, s *State, ref model.Ref, with map[string]any, v *verdictOf) (int, Outcome) {
	most := intParam(n, "max_calls", defaultRateCalls)
	maxWait := defaultMaxWait
	if text := stringParam(n, "max_wait"); text != "" {
		d, err := time.ParseDuration(text)
		if err != nil {
			return 0, failed(n, diag.CodeNodeParam, map[string]string{"field": "max_wait", "detail": fmt.Sprintf("%q is not a duration (use 30s)", text)})
		}
		maxWait = d
	}
	for calls := 1; calls <= most; calls++ {
		got, out := callOnce(ctx, s, ref, with, nil)
		if out.Status != "" || out.Diags.HasErrors() {
			return calls - 1, out
		}
		if statusOfOutputs(got) != http.StatusTooManyRequests {
			continue
		}
		v.extra["limited_after"] = int64(calls - 1)
		v.note("limited with 429 after %d call(s)", calls-1)
		return afterLimit(ctx, s, ref, with, got, calls, maxWait, v)
	}
	v.verdict = verdictInconclusive
	v.note("not limited within %d calls: nothing to check", most)
	return most, Outcome{}
}

// afterLimit checks the API says when to come back, that coming back then works.
func afterLimit(ctx context.Context, s *State, ref model.Ref, with map[string]any, limited map[string]any, calls int, maxWait time.Duration, v *verdictOf) (int, Outcome) {
	text := headerOfOutputs(limited, "Retry-After")
	wait, ok := retryAfter(text, s.Runtime.Now())
	if !ok {
		v.fail("the 429 has no usable Retry-After header (%q)", text)
		return calls, Outcome{}
	}
	v.note("Retry-After says %s", wait)
	v.extra["retry_after"] = wait.String()
	if wait > maxWait {
		v.verdict = verdictInconclusive
		v.note("that is over max_wait %s, so it was not waited for", maxWait)
		return calls, Outcome{}
	}
	if err := s.Runtime.Sleep(ctx, wait); err != nil {
		return calls, Outcome{Status: StatusCancelled}
	}
	again, out := callOnce(ctx, s, ref, with, nil)
	if out.Status != "" || out.Diags.HasErrors() {
		return calls, out
	}
	if status := statusOfOutputs(again); status == http.StatusTooManyRequests {
		v.fail("still 429 after waiting the Retry-After of %s", wait)
	} else {
		v.note("after waiting, the call answered %d", status)
	}
	return calls + 1, Outcome{}
}

// retryAfter reads a Retry-After value: whole seconds, or an HTTP date.
func retryAfter(text string, now time.Time) (time.Duration, bool) {
	text = strings.TrimSpace(text)
	if secs, err := strconv.Atoi(text); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	if at, err := http.ParseTime(text); err == nil {
		return max(at.Sub(now), 0), true
	}
	return 0, false
}

func probePaginationCall(ctx context.Context, n model.Node, s *State, v *verdictOf) (int, Outcome) {
	if stringParam(n, "unique") == "" {
		return 0, failed(n, diag.CodeNodeMissingField, map[string]string{"type": "probe", "field": "unique"})
	}
	small := intParam(n, "size", 5)
	ids := make([]map[string]bool, 2)
	calls := 0
	for i, size := range []int{small, small * 2} {
		w, stopped, out := walkPages(ctx, n, s, size)
		if out.Diags.HasErrors() || out.Status != "" {
			return calls, out
		}
		calls += w.pages
		ids[i] = w.seen
		v.note("pages of %d: %d item(s) in %d page(s), stopped at %s, %d repeated", size, len(w.items), w.pages, stopped, w.dups)
		if w.dups > 0 {
			v.fail("pages of %d repeated %d item(s): the API gave the same one on two pages", size, w.dups)
		}
	}
	onlySmall, onlyLarge := onlyIn(ids[0], ids[1]), onlyIn(ids[1], ids[0])
	v.extra["only_small"], v.extra["only_large"] = onlySmall, onlyLarge
	if len(onlySmall) > 0 {
		v.fail("%d item(s) came only with pages of %d, not of %d, e.g. %v", len(onlySmall), small, small*2, onlySmall[0])
	}
	if len(onlyLarge) > 0 {
		v.fail("%d item(s) came only with pages of %d, not of %d, e.g. %v", len(onlyLarge), small*2, small, onlyLarge[0])
	}
	return calls, Outcome{}
}

// onlyIn lists the keys of a that b lacks, shortest first and then in order, so 2 comes before 10.
func onlyIn(a, b map[string]bool) []any {
	var keys []string
	for k := range a {
		if !b[k] {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(x, y string) int { // 2 before 10: ids are mostly numbers
		if len(x) != len(y) {
			return len(x) - len(y)
		}
		return strings.Compare(x, y)
	})
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = k
	}
	return out
}
