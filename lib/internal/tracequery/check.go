// SPDX-License-Identifier: Apache-2.0

package tracequery

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/model"
)

// Result is what the trace said about one condition of a trace: entry.
type Result struct {
	// Line is the condition as it is shown with the request's other checks.
	Line   string
	Passed bool
	// Note says what was seen when it did not pass.
	Note string
}

// Evaluate checks a trace against the entries, one Result per condition.
func Evaluate(t Trace, checks []model.TraceCheck) []Result {
	var out []Result
	for _, c := range checks {
		out = append(out, evaluateOne(t, c)...)
	}
	return out
}

func evaluateOne(t Trace, c model.TraceCheck) []Result {
	if strings.TrimSpace(c.Span) == "" {
		return []Result{noErrors(t.Spans, "trace: no span has error status")}
	}
	label := fmt.Sprintf("trace: span %q", c.Span)
	matched := spansNamed(t, c.Span)
	var out []Result
	switch {
	case c.Exists != nil && !*c.Exists || c.Count != nil && *c.Count == 0:
		out = append(out, absent(label, matched))
	case c.Count != nil:
		out = append(out, count(label, matched, *c.Count))
	default:
		out = append(out, exists(label, matched))
	}
	if limit, _ := c.MaxDurationValue(); limit > 0 { // validated before the run
		out = append(out, duration(label, matched, limit))
	}
	for _, kv := range c.Attributes {
		out = append(out, attribute(label, matched, kv))
	}
	if c.NoErrors {
		out = append(out, noErrors(matched, label+" has no error status"))
	}
	return out
}

func spansNamed(t Trace, pattern string) []Span {
	match := nameMatcher(pattern)
	var out []Span
	for _, s := range t.Spans {
		if match(s.Name) {
			out = append(out, s)
		}
	}
	return out
}

// nameMatcher is an exact match, or with * a match of any run of characters.
func nameMatcher(pattern string) func(string) bool {
	if !strings.Contains(pattern, "*") {
		return func(name string) bool { return name == pattern }
	}
	parts := strings.Split(pattern, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	re := regexp.MustCompile("^" + strings.Join(parts, ".*") + "$") // every part is quoted: it always compiles
	return re.MatchString
}

func exists(label string, matched []Span) Result {
	r := Result{Line: label + " exists", Passed: len(matched) > 0}
	if !r.Passed {
		r.Note = "no span has that name"
	}
	return r
}

func absent(label string, matched []Span) Result {
	r := Result{Line: label + " does not exist", Passed: len(matched) == 0}
	if !r.Passed {
		r.Note = fmt.Sprintf("found %d", len(matched))
	}
	return r
}

func count(label string, matched []Span, want int) Result {
	r := Result{Line: fmt.Sprintf("%s count == %d", label, want), Passed: len(matched) == want}
	if !r.Passed {
		r.Note = fmt.Sprintf("found %d", len(matched))
	}
	return r
}

func duration(label string, matched []Span, limit time.Duration) Result {
	r := Result{Line: fmt.Sprintf("%s duration <= %s", label, limit), Passed: true}
	if len(matched) == 0 {
		r.Passed, r.Note = false, "no span has that name"
		return r
	}
	var slowest time.Duration
	for _, s := range matched {
		slowest = max(slowest, s.Duration)
	}
	if slowest > limit {
		r.Passed, r.Note = false, "slowest took "+slowest.String()
	}
	return r
}

func attribute(label string, matched []Span, kv model.KeyValue) Result {
	r := Result{Line: fmt.Sprintf("%s attribute %s == %q", label, kv.Key, kv.Value), Passed: true}
	if len(matched) == 0 {
		r.Passed, r.Note = false, "no span has that name"
		return r
	}
	var seen []string
	for _, s := range matched {
		got, ok := s.Attrs[kv.Key]
		if ok && got == kv.Value {
			continue
		}
		r.Passed = false
		if !ok {
			got = "(not set)"
		}
		seen = append(seen, got)
	}
	if !r.Passed {
		r.Note = "saw " + strings.Join(dedupe(seen), ", ")
	}
	return r
}

func noErrors(spans []Span, line string) Result {
	r := Result{Line: line, Passed: true}
	var names []string
	for _, s := range spans {
		if s.Error {
			names = append(names, s.Name)
		}
	}
	if len(names) > 0 {
		r.Passed, r.Note = false, "error status on "+strings.Join(dedupe(names), ", ")
	}
	return r
}

func dedupe(in []string) []string {
	var out []string
	for _, s := range in {
		if !contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// Options say how long to wait for a trace to reach the backend.
type Options struct {
	// Timeout is how long to keep looking; Interval is the wait before the second look, doubled for each next one up to
	// MaxInterval (zero: two seconds).
	Timeout, Interval, MaxInterval time.Duration
}

// Outcome is what Await found out.
type Outcome struct {
	Results []Result
	// Polls is how many times the backend was asked.
	Polls int
	// Spans is how many spans the last answer held.
	Spans int
}

// ErrTimeout means the trace never reached the backend, or the backend never answered, within the window.
var ErrTimeout = errors.New("the trace did not reach the tracing backend in time")

// Await looks for the trace and judges the checks on it, again and again with growing waits, until they all pass or
// the window ends. A trace is exported in pieces (each service sends its own, after its own delay), so a check that
// fails now may pass a moment later; the last judgement is what is returned when the window ends. The error is
// ErrTimeout (wrapped with the last backend error, if any) when the backend never held a span of the trace, and
// ErrRefused when the backend turned the request away.
func Await(ctx context.Context, b Backend, traceID string, checks []model.TraceCheck, o Options) (Outcome, error) {
	if o.MaxInterval <= 0 {
		o.MaxInterval = 2 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	var out Outcome
	var lastErr error
	wait := o.Interval
	for {
		out.Polls++
		t, err := b.Fetch(ctx, traceID)
		switch {
		case err == nil:
			out.Spans = len(t.Spans)
			out.Results = Evaluate(t, checks)
			if allPassed(out.Results) {
				return out, nil
			}
			lastErr = nil
		case errors.Is(err, ErrRefused):
			return out, err
		case errors.Is(err, ErrNotFound):
			lastErr = nil
		case ctx.Err() == nil:
			lastErr = err // a backend that is down for a moment is waited for
		}
		if !sleep(ctx, wait) {
			break
		}
		wait = min(wait*2, o.MaxInterval)
	}
	if out.Spans > 0 {
		return out, nil // the trace is there but a check does not hold: that is a verdict, not a timeout
	}
	if lastErr != nil {
		return out, fmt.Errorf("%w (%w)", ErrTimeout, lastErr)
	}
	return out, ErrTimeout
}

func allPassed(rs []Result) bool {
	for _, r := range rs {
		if !r.Passed {
			return false
		}
	}
	return true
}

// sleep waits d (at least a millisecond) and says false when ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(max(d, time.Millisecond))
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
