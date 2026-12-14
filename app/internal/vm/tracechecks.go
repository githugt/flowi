// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// TraceAttr is one attribute a span must carry.
type TraceAttr struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// TraceRow is one `trace:` entry as the editor shows it: every field is text the person types, so a half-written entry
// survives the round trip. Exists is "" (the span must be there, unless Count says otherwise), "yes" or "no".
type TraceRow struct {
	Span        string      `json:"span"`
	Exists      string      `json:"exists"`
	Count       string      `json:"count"`
	MaxDuration string      `json:"maxDuration"`
	Attributes  []TraceAttr `json:"attributes"`
	NoErrors    bool        `json:"noErrors"`
	// Problem says what is wrong with the row ("" for a row that can run); it is filled in when rows are read.
	Problem string `json:"problem"`
}

// TraceRowsOf turns the checks of a version into editor rows.
func TraceRowsOf(checks []model.TraceCheck) []TraceRow {
	rows := make([]TraceRow, 0, len(checks))
	for _, c := range checks {
		r := TraceRow{Span: c.Span, MaxDuration: c.MaxDuration, NoErrors: c.NoErrors, Attributes: []TraceAttr{}}
		switch {
		case c.Exists == nil:
		case *c.Exists:
			r.Exists = "yes"
		default:
			r.Exists = "no"
		}
		if c.Count != nil {
			r.Count = strconv.Itoa(*c.Count)
		}
		for _, kv := range c.Attributes {
			r.Attributes = append(r.Attributes, TraceAttr{Name: kv.Key, Value: kv.Value})
		}
		if err := c.Validate(); err != nil {
			r.Problem = err.Error()
		}
		rows = append(rows, r)
	}
	return rows
}

// TraceChecksOf turns editor rows into checks, and says what is wrong with each row that cannot be one (the problem of
// row i is problems[i], "" for a good one). A row with a count that is not a number keeps the count out and says so.
func TraceChecksOf(rows []TraceRow) (checks []model.TraceCheck, problems []string) {
	checks = make([]model.TraceCheck, 0, len(rows))
	problems = make([]string, len(rows))
	for i, r := range rows {
		c := model.TraceCheck{Span: strings.TrimSpace(r.Span), MaxDuration: strings.TrimSpace(r.MaxDuration), NoErrors: r.NoErrors}
		switch r.Exists {
		case "yes":
			t := true
			c.Exists = &t
		case "no":
			f := false
			c.Exists = &f
		}
		if txt := strings.TrimSpace(r.Count); txt != "" {
			n, err := strconv.Atoi(txt)
			if err != nil || n < 0 {
				problems[i] = fmt.Sprintf("count %q is not a whole number of 0 or more", txt)
			} else {
				c.Count = &n
			}
		}
		for _, a := range r.Attributes {
			if strings.TrimSpace(a.Name) == "" && a.Value == "" {
				continue
			}
			c.Attributes = append(c.Attributes, model.KeyValue{Key: strings.TrimSpace(a.Name), Value: a.Value})
		}
		if problems[i] == "" {
			if err := c.Validate(); err != nil {
				problems[i] = err.Error()
			}
		}
		checks = append(checks, c)
	}
	return checks, problems
}

// TraceSetupNote says where the trace checks read from: "" when trace.url is set, else a sentence that points to Settings.
func TraceSetupNote(b Backend) string {
	if PersonalString(b, "trace.url") != "" {
		return ""
	}
	return "No tracing backend is set, so these checks cannot run and the request will end in an error. Set trace.url (and trace.backend) in Settings."
}

// IsTraceCheckLine says whether a check line of a result came from a `trace:` entry.
func IsTraceCheckLine(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), "trace:") }
