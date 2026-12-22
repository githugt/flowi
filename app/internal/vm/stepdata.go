// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// valueWidth bounds a value shown beside its name in the Data tab.
const valueWidth = 200

// Headline is how a step's call ended, for the top of the Data tab: the code in big, what it means and, when it went
// wrong, why.
//
// Before: the status was the first of many equal lines of the output, and the reason was further down or only in the
// problems list.
type Headline struct {
	Code   string // "402", "NOT_FOUND", or "" for a step that answers no code
	Text   string // what the code means
	Bad    bool
	Reason string
	Phases []CallPhase
}

// CallPhase is a part of the time a call took.
type CallPhase struct {
	Name string
	Took time.Duration
}

// HeadlineOf describes what step n did in the last run.
func HeadlineOf(n model.Node, d NodeDetail) Headline {
	h := Headline{Bad: IsFailedStatus(d.Status)}
	if h.Bad {
		h.Reason = whyFailed(n, d)
	}
	rec := d.Record
	if rec == nil {
		return h
	}
	switch {
	case rec.GRPCCode != "":
		h.Code, h.Text = rec.GRPCCode, rec.GRPCMessage
	case rec.Status > 0:
		h.Code, h.Text = fmt.Sprint(rec.Status), http.StatusText(rec.Status)
	}
	h.Phases = phasesOf(rec.Timings)
	return h
}

// whyFailed is the first check that failed, else the first problem of the step.
func whyFailed(n model.Node, d NodeDetail) string {
	for _, t := range TestRows(n, d) {
		if !t.Passed {
			return oneLine(plainProblem(t.Name), reasonWidth)
		}
	}
	if len(d.Diags) > 0 {
		return oneLine(plainProblem(d.Diags[0]), reasonWidth)
	}
	return ""
}

// phasesOf splits a call's time into connecting, waiting for the first byte and downloading. It is nil when the call
// did not measure its first byte, since one phase says no more than the total.
func phasesOf(t engine.Timings) []CallPhase {
	if t.TTFB <= 0 || t.Total <= 0 {
		return nil
	}
	connect := t.DNS + t.Connect + t.TLS
	return []CallPhase{{"connect", connect}, {"waiting", max(t.TTFB-connect, 0)}, {"download", max(t.Total-t.TTFB, 0)}}
}

// OutputValue is the value path ("token", "items[0].id") reaches in the step's outputs, on one line. ok is false when
// the run did not make it.
func OutputValue(d NodeDetail, path string) (string, bool) {
	var v any = d.Outputs
	for _, part := range strings.FieldsFunc(path, func(r rune) bool { return r == '.' || r == '[' || r == ']' }) {
		switch at := v.(type) {
		case map[string]any:
			next, ok := at[part]
			if !ok {
				return "", false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(at) {
				return "", false
			}
			v = at[i]
		default:
			return "", false
		}
	}
	if d.Outputs == nil {
		return "", false
	}
	return oneLine(oneLineValue(v), valueWidth), true
}

// StoppedBy is the failed step listed before step in the flow that kept it from running, "" when nothing before it
// failed. nodes are the flow's top-level steps in the order it lists them.
func StoppedBy(nodes []model.Node, step string, detail func(id string) (NodeDetail, bool)) string {
	for _, n := range nodes {
		if n.ID == step {
			break
		}
		if d, ran := detail(n.ID); ran && IsFailedStatus(d.Status) {
			return n.ID
		}
	}
	return ""
}
