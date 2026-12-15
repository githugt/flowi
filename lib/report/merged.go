// SPDX-License-Identifier: Apache-2.0

package report

import (
	"fmt"
	"html"
	"io"
	"strings"
	"time"
)

// WriteJUnitMerged writes the runs of several flows as one JUnit file: one <testsuite> per run under one
// <testsuites> root whose totals add them up. A CI server shows it as one report with a suite per flow.
func WriteJUnitMerged(w io.Writer, runs []Run) error {
	suites := make([]junitSuite, 0, len(runs))
	for _, r := range runs {
		suites = append(suites, junitSuiteOf(r))
	}
	return writeJUnitDocument(w, "flowi", suites)
}

// WriteHTMLMerged writes the runs of several flows as one self-contained HTML page: a table that says how each flow
// ended, then the full report of each below it. The page is deterministic in the order of runs it is given.
func WriteHTMLMerged(w io.Writer, runs []Run) error {
	p := &printer{w: w}
	counts := map[string]int{}
	var total time.Duration
	for _, r := range runs {
		counts[r.Status]++
		total += r.Duration
	}
	p.line(0, "<!doctype html>")
	p.line(0, `<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">`)
	p.line(0, "<title>Flowi: %d flows</title>", len(runs))
	p.line(0, "<style>%s</style></head><body>", htmlStyle)
	p.line(0, "<h1>Flowi: %d flows, %s</h1>", len(runs), html.EscapeString(summaryOf(counts)))
	p.line(0, "<table><tr><th>Flow</th><th>Status</th><th>Steps</th><th>Duration</th></tr>")
	for i, r := range runs {
		p.line(1, `<tr><td><a href="#run-%d">%s</a></td><td><span class="status %s">%s %s</span></td><td>%d</td><td>%s</td></tr>`,
			i+1, html.EscapeString(runTitle(r)), cssClass(r.Status), statusMark(r.Status, false), html.EscapeString(r.Status), len(r.Leaves()), html.EscapeString(humanDuration(r.Duration)))
	}
	p.line(0, "</table>")
	p.line(0, "<p>Total time of the flows: %s</p>", html.EscapeString(humanDuration(total)))
	for i, r := range runs {
		p.line(0, `<section id="run-%d">`, i+1)
		htmlRun(p, r, 2)
		p.line(0, "</section>")
	}
	p.line(0, "</body></html>")
	return p.err
}

// summaryOf is "3 passed, 1 failed" in a fixed order of statuses.
func summaryOf(counts map[string]int) string {
	var parts []string
	for _, status := range []string{"passed", "failed", "error", "aborted", "cancelled", "skipped"} {
		if n := counts[status]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, status))
			delete(counts, status)
		}
	}
	if n := len(counts); n > 0 {
		other := 0
		for _, c := range counts {
			other += c
		}
		parts = append(parts, fmt.Sprintf("%d other", other))
	}
	return strings.Join(parts, ", ")
}
