// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"strings"
)

// PageItem is one line of the Health tab: a thing, and why it is listed.
type PageItem struct {
	// Kind is file, flow, contract or drift for a problem, and flow or request for what is not exercised.
	Kind    string   `json:"kind"`
	Subject string   `json:"subject"` // the file, flow or request
	Node    string   `json:"node"`    // the tree row that opens it, "" for a file
	Why     string   `json:"why"`
	Notes   []string `json:"notes"` // the detail: what a reader reads wrongly, which fields moved
}

// healthItemsOf lists what needs attention, worst first, and apart from it what nothing has put to the test.
//
// The problems are a file that cannot be read, a flow whose last run did not pass, a request something reads that no
// longer fits its contract, and a request whose responses moved in the last drift check. Not exercised are the
// flows that never ran and the requests no flow calls (when there are flows at all), with the statuses a document
// lists that no run returned and the response fields no flow reads: true of a collection, and not wrong, so they are
// counted and listed apart and never raise the alarm.
//
// Before: the page measured only requests imported from a document, and listed "no flow calls it" with the failures.
func healthItemsOf(hasFlows bool, st PageState, endpoints []PageEndpoint) (problems, quiet []PageItem) {
	for _, f := range st.Broken {
		problems = append(problems, PageItem{Kind: "file", Subject: f, Why: "Flowi cannot read this file."})
	}
	for _, f := range st.Flows {
		if f.Status != "" && f.Status != "passed" {
			problems = append(problems, PageItem{Kind: "flow", Subject: f.Name, Node: f.Node, Why: lastRunText(f)})
		}
	}
	for _, e := range endpoints {
		if e.Impact.Broken > 0 {
			problems = append(problems, PageItem{Kind: "contract", Subject: e.Path, Node: e.Node, Notes: e.Impact.Notes,
				Why: fmt.Sprintf("%s of its response no longer fit its contract.", countOf(e.Impact.Broken, "reader", "readers"))})
		}
	}
	for _, e := range endpoints {
		if e.Drift.Moved() > 0 {
			problems = append(problems, PageItem{Kind: "drift", Subject: e.Path, Node: e.Node, Notes: e.Drift.Notes,
				Why: fmt.Sprintf("Its response moved in the last check: %s.", driftWords(e.Drift))})
		}
	}
	for _, f := range st.Flows {
		if f.Status == "" {
			quiet = append(quiet, PageItem{Kind: "flow", Subject: f.Name, Node: f.Node, Why: "Never ran."})
		}
	}
	for _, e := range endpoints {
		if why := exercisedGaps(hasFlows, e); len(why) > 0 {
			quiet = append(quiet, PageItem{Kind: "request", Subject: e.Path, Node: e.Node, Why: strings.Join(why, " · ")})
		}
	}
	return problems, quiet
}

// exercisedGaps says in what ways nothing has put a request to the test.
func exercisedGaps(hasFlows bool, e PageEndpoint) []string {
	var gaps []string
	if hasFlows && len(e.Used) == 0 {
		gaps = append(gaps, "no flow calls it")
	}
	unseen := 0
	for _, s := range e.Statuses {
		if !s.Seen {
			unseen++
		}
	}
	if unseen > 0 {
		gaps = append(gaps, fmt.Sprintf("%d of %d documented statuses never returned", unseen, len(e.Statuses)))
	}
	if e.Unread > 0 {
		gaps = append(gaps, countOf(e.Unread, "response field", "response fields")+" no flow reads")
	}
	return gaps
}

// lastRunText says how a flow's newest run ended, where and when.
func lastRunText(f PageFlow) string {
	text := "Last run " + f.Status
	if f.Env != "" {
		text += " in " + f.Env
	}
	if f.Ran != "" {
		text += ", " + f.Ran
	}
	return text + "."
}

// driftWords counts what moved, by kind, leaving out the kinds that did not.
func driftWords(d PageDrift) string {
	var parts []string
	for _, k := range []struct {
		n    int
		what string
	}{{d.New, "new"}, {d.Missing, "missing"}, {d.Changed, "changed"}} {
		if k.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", k.n, k.what))
		}
	}
	return strings.Join(parts, ", ")
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
