// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// The review is what "Check for changes" and "Update from spec" show of a newer description before anything is written:
// every change it makes to the API sorted breaking, safe, then info, what each one reaches in the collection, and what
// updating would do to the files. Go works all of it out (flowi.Specs.Sync does the comparing); the screen lists it.

// SpecReachView is one place in the collection a change reaches.
type SpecReachView struct {
	Kind   string `json:"kind"`   // "request", "flow" or "hook": which is reached
	Name   string `json:"name"`   // the request, "flow · step fetch", or "request · hook name"
	Detail string `json:"detail"` // how the change reaches it, in a sentence
	// Certain is false when what is written cannot say: a value is a {{template}}, so only a run knows.
	Certain bool `json:"certain"`
}

// SpecChangeItemView is one change between the kept description and the newer one.
type SpecChangeItemView struct {
	Severity  string          `json:"severity"`  // "breaking", "safe" or "info"
	Operation string          `json:"operation"` // "GET /pets/{id}"
	Method    string          `json:"method"`    // "GET", "" for a change of the whole description
	Path      string          `json:"path"`      // "/pets/{id}"
	Text      string          `json:"text"`      // a sentence for a person
	Reach     []SpecReachView `json:"reach"`
}

// SpecSummaryRowView is one line of "If you update".
type SpecSummaryRowView struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// SpecReviewView is the review of a newer description. Compared is false for the kept copy: there is nothing to compare
// it with, and the list of changes is empty.
type SpecReviewView struct {
	Compared bool `json:"compared"`
	// Heading is what the review is of: the description's name with its versions, "petstore 1.0 → 1.1", or the name
	// alone when either version is unknown.
	Heading  string               `json:"heading"`
	Breaking int                  `json:"breaking"`
	Safe     int                  `json:"safe"`
	Info     int                  `json:"info"`
	Changes  []SpecChangeItemView `json:"changes"` // grouped by operation, the operations with a breaking change first, breaking before safe before info
	Summary  []SpecSummaryRowView `json:"summary"` // "If you update"
	Action   string               `json:"action"`  // the label of the button that writes it: "Update 12 requests"
	Done     string               `json:"done"`    // what was written, as a sentence for once it has been
}

// severityRank orders the severities: a break first.
func severityRank(severity string) int {
	switch severity {
	case flowi.SpecBreaking:
		return 0
	case flowi.SpecSafe:
		return 1
	}
	return 2
}

// reviewOf is the review of a sync: the plan's files say what updating writes.
func reviewOf(name, source string, s flowi.SpecSync) SpecReviewView {
	v := SpecReviewView{Compared: true, Heading: s.Title(), Breaking: s.Breaking, Safe: s.Safe, Info: s.Info, Changes: []SpecChangeItemView{}}
	reach := reachOf(s)
	for _, i := range changeOrder(s.Changes) {
		c := s.Changes[i]
		method, route, _ := strings.Cut(c.Operation, " ")
		if route == "" {
			method, route = "", method // a change of the whole description names no method
		}
		v.Changes = append(v.Changes, SpecChangeItemView{Severity: c.Severity, Operation: c.Operation, Method: method, Path: route, Text: c.Text, Reach: reach[i]})
	}
	changes := requestChangesOf(s.Plan)
	v.Summary = []SpecSummaryRowView{
		{Label: "Description", Text: name + " is replaced by " + sourceName(source)},
		{Label: "Requests", Text: changes.text()},
		{Label: "Files", Text: filesText(s.Plan)},
		{Label: "Reaches", Text: reachText(s)},
	}
	updated := "Updated"
	if s.Title() != s.Name {
		updated += " " + s.Title() // "Updated petstore 1.0 → 1.1 from petstore-1.1.yaml."
	}
	v.Action, v.Done = changes.action(), updated+" from "+sourceName(source)+". "+changes.done()
	return v
}

// keptCopyReview is the review of importing the kept copy again: nothing to compare, only what the files do.
func keptCopyReview(name string, plan flowi.ImportPlan) SpecReviewView {
	changes := requestChangesOf(plan)
	return SpecReviewView{Heading: name, Changes: []SpecChangeItemView{}, Summary: []SpecSummaryRowView{
		{Label: "Description", Text: name + " is imported again from the copy Flowi keeps"},
		{Label: "Requests", Text: changes.text()},
		{Label: "Files", Text: filesText(plan)},
	}, Action: changes.action(), Done: "Updated from the kept copy. " + changes.done()}
}

// changeOrder lists the indexes of changes in the order the review shows them: an operation with a breaking change
// before one with only safe changes, before one with only information; the changes of an operation breaking first;
// otherwise as the library listed them.
func changeOrder(changes []flowi.SpecChange) []int {
	worst := map[string]int{} // an operation's worst severity
	first := map[string]int{} // where an operation first appears
	for i, c := range changes {
		r := severityRank(c.Severity)
		if w, ok := worst[c.Operation]; !ok || r < w {
			worst[c.Operation] = r
		}
		if _, ok := first[c.Operation]; !ok {
			first[c.Operation] = i
		}
	}
	order := make([]int, len(changes))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		ca, cb := changes[a], changes[b]
		return cmp.Or(cmp.Compare(worst[ca.Operation], worst[cb.Operation]), cmp.Compare(first[ca.Operation], first[cb.Operation]),
			cmp.Compare(severityRank(ca.Severity), severityRank(cb.Severity)))
	})
	return order
}

// reachOf says where each change reaches, by the change's index.
func reachOf(s flowi.SpecSync) map[int][]SpecReachView {
	versions := map[string]map[string]bool{} // what a hit names without its version, to the versions that name it
	for _, h := range s.Hits {
		k := reachKey(h)
		if versions[k] == nil {
			versions[k] = map[string]bool{}
		}
		versions[k][h.Version] = true
	}
	out := map[int][]SpecReachView{}
	for _, h := range s.Hits {
		name := reachName(h)
		if len(versions[reachKey(h)]) > 1 && h.Version != "" {
			name += " (version " + h.Version + ")" // two versions of a request are reached: say which
		}
		out[h.Change] = append(out[h.Change], SpecReachView{Kind: reachKind(h), Name: name, Detail: h.Via, Certain: h.Certain})
	}
	return out
}

func reachKey(h flowi.SpecHit) string {
	return fmt.Sprintf("%d\x00%s", h.Change, reachName(h))
}

func reachKind(h flowi.SpecHit) string {
	switch {
	case h.Flow != "":
		return "flow"
	case h.Hook != "":
		return "hook"
	}
	return "request"
}

func reachName(h flowi.SpecHit) string {
	switch {
	case h.Flow != "":
		return h.Flow + " · step " + h.Node
	case h.Hook != "":
		return h.Request + " · hook " + h.Hook
	}
	return h.Request
}

func reachText(s flowi.SpecSync) string {
	if s.Breaking == 0 {
		return "No breaking change, so nothing is broken in your requests or flows"
	}
	if len(s.Requests)+len(s.Flows) == 0 {
		return "No request or flow of the collection is reached by a breaking change"
	}
	return countOf(len(s.Requests), "request", "requests") + " and " + countOf(len(s.Flows), "flow", "flows") + " through breaking changes"
}

// filesText says how many files an update adds, rewrites and removes; the files are listed beside it.
func filesText(plan flowi.ImportPlan) string {
	var added, changed, removed int
	for _, f := range plan.Files {
		switch {
		case f.Same:
		case f.Remove:
			removed++
		case f.Exists:
			changed++
		default:
			added++
		}
	}
	var parts []string
	for _, p := range []struct {
		n    int
		word string
	}{{added, "added"}, {changed, "rewritten"}, {removed, "removed"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	if len(parts) == 0 {
		return "No file changes."
	}
	return strings.Join(parts, ", ")
}

// sourceName is what the newer description is called: the end of its path or address; "" is the kept copy.
func sourceName(source string) string {
	if source == "" {
		return "the kept copy"
	}
	if u, err := url.Parse(source); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
		return cmp.Or(path.Base(u.Path), u.Host)
	}
	return filepath.Base(source)
}

// requestChanges counts what an update does to the requests of the collection.
type requestChanges struct{ refreshed, added, removed int }

func requestChangesOf(plan flowi.ImportPlan) requestChanges {
	var c requestChanges
	for _, f := range plan.Files {
		switch {
		case f.Kind != flowi.PlannedRequest || f.Same:
		case f.Remove:
			c.removed++
		case f.Exists:
			c.refreshed++
		default:
			c.added++
		}
	}
	return c
}

// counts says the non-zero counts: "11 refreshed, 1 added".
func (c requestChanges) counts() string {
	var parts []string
	for _, p := range []struct {
		n    int
		word string
	}{{c.refreshed, "refreshed"}, {c.added, "added"}, {c.removed, "removed"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	return strings.Join(parts, ", ")
}

func (c requestChanges) text() string {
	if c.counts() == "" {
		return "No request changes."
	}
	return c.counts() + ". Your edits are kept."
}

// action is the button that writes the update: it says how many requests it writes.
func (c requestChanges) action() string {
	if n := c.refreshed + c.added; n > 0 {
		return "Update " + countOf(n, "request", "requests")
	}
	return "Update"
}

func (c requestChanges) done() string {
	if c.counts() == "" {
		return "No request needed to change."
	}
	return c.counts() + "."
}
