// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/tracequery"
)

// Defaults for a trace: check when the settings leave the window out.
const (
	defaultTraceTimeout = 10 * time.Second
	defaultTracePoll    = 250 * time.Millisecond
)

// startTrace gives a request that has trace: checks a traceparent of its own, so the trace the checks read holds this
// request and nothing else (the run's shared trace id would also hold every other step). A traceparent the request
// sets itself is kept and its trace id is the one read. It runs before addTraceparent, which leaves a request that
// already has the header alone.
func (x *execution) startTrace(h http.Header) {
	if len(x.version.Trace) == 0 {
		return
	}
	if existing := h.Get(traceparentName); existing != "" {
		x.traceID = traceIDOf(existing)
		return
	}
	var ids [24]byte
	if _, err := rand.Read(ids[:]); err != nil {
		return // checkTrace says there is no trace id to read
	}
	trace, span := hex.EncodeToString(ids[:16]), hex.EncodeToString(ids[16:])
	if allZero(trace) || allZero(span) {
		return
	}
	h.Set(traceparentName, "00-"+trace+"-"+span+"-01")
	x.traceID = trace
}

func allZero(s string) bool { return strings.Trim(s, "0") == "" }

// traceIDOf is the trace id of a W3C traceparent value (version-traceid-spanid-flags), "" when it is not one.
func traceIDOf(value string) string {
	parts := strings.Split(strings.TrimSpace(value), "-")
	if len(parts) < 4 || len(parts[1]) != 32 || allZero(parts[1]) {
		return ""
	}
	if _, err := hex.DecodeString(parts[1]); err != nil {
		return ""
	}
	return strings.ToLower(parts[1])
}

// checkTrace judges the version's trace: entries on the trace the response belongs to: it reads the trace from the
// tracing backend, waiting for it to arrive, and reports each condition with the other checks.
func (x *execution) checkTrace(ctx context.Context) {
	if len(x.version.Trace) == 0 || ctx.Err() != nil {
		return
	}
	for _, tc := range x.version.Trace {
		if err := tc.Validate(); err != nil {
			x.fail(StatusError, diag.List{diag.New(diag.CodeTraceInvalid, diag.Location{File: x.c.request.File}, map[string]string{"detail": err.Error()})})
			return
		}
	}
	backend, ok := x.traceBackend()
	if !ok {
		return
	}
	opts := tracequery.Options{Timeout: x.cfg.extra.traceTimeout, Interval: x.cfg.extra.tracePoll}
	if opts.Timeout <= 0 {
		opts.Timeout = defaultTraceTimeout
	}
	if opts.Interval <= 0 {
		opts.Interval = defaultTracePoll
	}
	out, err := tracequery.Await(ctx, backend, x.traceID, x.version.Trace, opts)
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		x.traceNotChecked(traceAwaitDetail(err, x.traceID, opts.Timeout))
		return
	}
	x.recordTraceResults(out.Results)
}

// traceAwaitDetail words why a trace could not be read.
func traceAwaitDetail(err error, traceID string, window time.Duration) string {
	if errors.Is(err, tracequery.ErrTimeout) {
		detail := "trace " + traceID + " did not reach the tracing backend within " + window.String() + " (trace.timeout)"
		if rest := strings.TrimPrefix(err.Error(), tracequery.ErrTimeout.Error()); strings.TrimSpace(rest) != "" {
			detail += ": the last answer was " + strings.Trim(strings.TrimSpace(rest), "()")
		}
		return detail
	}
	return err.Error()
}

// traceBackend is the tracing backend the settings name, after the secrets its headers carry have been checked against
// the host they would go to.
func (x *execution) traceBackend() (tracequery.Backend, bool) {
	if x.r.deps.Offline {
		x.traceNotChecked("a replay does not ask the tracing backend")
		return nil, false
	}
	cfg := x.cfg.extra
	if strings.TrimSpace(cfg.traceURL) == "" {
		x.traceNotChecked("trace.url is not set, so there is nowhere to read the trace from")
		return nil, false
	}
	if x.traceID == "" {
		x.traceNotChecked("the traceparent header of the request is not a W3C trace context, so its trace id is unknown")
		return nil, false
	}
	header, texts, err := x.renderHeaderSetting(cfg.traceHeaders)
	if err != nil {
		x.traceNotChecked("trace.headers: " + err.Error())
		return nil, false
	}
	if !x.checkSecretDestination(cfg.traceURL, texts...) {
		return nil, false
	}
	b, err := tracequery.New(tracequery.Config{Kind: cfg.traceBackend, URL: cfg.traceURL, Header: header})
	if err != nil {
		x.traceNotChecked(err.Error())
		return nil, false
	}
	return b, true
}

// traceNotChecked reports that the trace checks could not run, and marks each of them so.
func (x *execution) traceNotChecked(detail string) {
	for _, r := range tracequery.Evaluate(tracequery.Trace{}, x.version.Trace) {
		x.recordCheck(CheckEval{Line: r.Line, Verdict: CheckError, Note: x.r.secrets.String(detail)})
	}
	x.fail(StatusError, diag.List{diag.New(diag.CodeTraceBackend, diag.Location{File: x.c.request.File}, map[string]string{
		"request": x.c.request.Label(), "detail": x.r.secrets.String(detail)})})
}

// recordTraceResults shows each condition with the request's other checks and fails the request for those that did not
// hold.
func (x *execution) recordTraceResults(results []tracequery.Result) {
	for _, r := range results {
		if r.Passed {
			x.recordCheck(CheckEval{Line: r.Line, Verdict: CheckPassed})
			continue
		}
		x.recordCheck(CheckEval{Line: r.Line, Verdict: CheckFailed, Note: r.Note})
		message := ""
		if r.Note != "" {
			message = " — " + r.Note
		}
		x.fail(StatusFailed, diag.List{diag.New(diag.CodeTraceFailed, diag.Location{File: x.c.request.File}, map[string]string{
			"request": x.c.request.Label(), "check": r.Line, "message": message + " (trace " + x.traceID + ")"})})
	}
}
