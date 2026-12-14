// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// "Find anything" also looks through what was kept of past work: the responses the sends saved and the runs of the flows.
// They are read from disk when asked, never put in the workspace index, and a stretch of a body is shown only around the
// word that matched, with anything that looks like a credential cut out (maskCredentials).
//
// Before: Cmd+K found what the workspace is made of, and a response someone remembered ("the one with the 503") or the
// night a flow failed had to be hunted for in each request's and flow's own history.

// The kinds of HistoryHit.
const (
	HistoryResponse = "response" // a response a send saved
	HistoryRun      = "run"      // a saved run of a flow
)

// HistoryQuery is what is asked of the past.
type HistoryQuery struct {
	Words []string // each must be found somewhere in the hit's text, case aside
	// Response limits the saved responses by their status: "404", "4xx", "ok" or "failed". Given, only responses are looked at.
	Response []string
	// Last limits to recent and latest: a status ("failed", "passed", "error", "cancelled", "aborted", "unfinished") or a
	// span ("30m", "24h", "7d", "2w"). Given, only the newest run of each flow and the newest response of each request count.
	Last []string
}

// HistoryHit is a saved response or a run that the query found.
type HistoryHit struct {
	ID    string
	Kind  string
	Title string
	// Detail is the quiet line: "404 · 9 hours ago" is for the window to compose from At, so this holds the rest ("in
	// staging, started by schedule nightly").
	Detail string
	// Status is how it ended in a word the window can show: "404", "passed", "failed", "unfinished".
	Status string
	Bad    bool
	At     time.Time
	// Snippet is a stretch of text around the first word that matched, and SnippetLabel says where it was found.
	Snippet      string
	SnippetLabel string
	Node         string // the tree row of the request or flow
	Run          string // the run to open, for a run
}

// maxHistoryHits bounds each kind, newest first.
const maxHistoryHits = 20

// snippetSide is how much of a body is shown on each side of the match.
const snippetSide = 40

// SearchHistory finds saved responses and runs. It reads files, so call it off the UI goroutine. With no word and no
// token it finds nothing.
func SearchHistory(b HistorySearchBackend, cols []model.Collection, q HistoryQuery, now time.Time) []HistoryHit {
	words := foldedWords(q.Words)
	if len(words) == 0 && len(q.Response) == 0 && len(q.Last) == 0 {
		return nil
	}
	span, status := splitLast(q.Last)
	var out []HistoryHit
	out = append(out, searchResponses(b, cols, words, q.Response, len(q.Last) > 0, span, status, now)...)
	if len(q.Response) == 0 {
		out = append(out, searchRuns(b, cols, words, len(q.Last) > 0, span, status, now)...)
	}
	return out
}

func foldedWords(in []string) []string {
	var out []string
	for _, w := range in {
		if w = strings.ToLower(strings.TrimSpace(w)); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// splitLast separates the spans from the statuses of the `last:` terms. A term that is neither is dropped, as a half-typed
// one is: it does not empty the list.
func splitLast(terms []string) (span time.Duration, statuses []string) {
	for _, t := range terms {
		t = strings.ToLower(strings.TrimSpace(t))
		if d, ok := parseSpan(t); ok {
			if span == 0 || d < span {
				span = d
			}
		} else if slices.Contains([]string{"failed", "passed", "error", "cancelled", "aborted", "unfinished", "bad", "ok"}, t) {
			statuses = append(statuses, t)
		}
	}
	return span, statuses
}

// parseSpan reads "30m", "24h", "7d" or "2w".
func parseSpan(t string) (time.Duration, bool) {
	if len(t) < 2 {
		return 0, false
	}
	n, err := strconv.Atoi(t[:len(t)-1])
	if err != nil || n <= 0 {
		return 0, false
	}
	unit, ok := map[byte]time.Duration{'m': time.Minute, 'h': time.Hour, 'd': 24 * time.Hour, 'w': 7 * 24 * time.Hour}[t[len(t)-1]]
	return time.Duration(n) * unit, ok
}

// statusFits says a run's or response's status satisfies a `last:` status word.
func statusFits(word, status string, bad bool) bool {
	switch word {
	case "bad":
		return bad
	case "ok", "passed":
		return status == "passed" || (!bad && status != "unfinished" && status != "running" && status != "cancelled" && status != "aborted" && status != "error" && status != "failed")
	}
	return status == word || (word == "failed" && bad && status != "unfinished" && status != "aborted" && status != "error")
}

func searchRuns(b HistorySearchBackend, cols []model.Collection, words []string, newestOnly bool, span time.Duration, statuses []string, now time.Time) []HistoryHit {
	var out []HistoryHit
	for _, f := range FlowOptionsOf(cols) {
		limit := 20
		if newestOnly {
			limit = 5 // the newest whole run is among the first few: a part run or a check can sit in front of it
		}
		for _, r := range b.FlowRuns(flowi.FlowTarget{Collection: f.CollectionID, Flow: f.ID}, limit) {
			if !r.Counted() {
				continue
			}
			settled := settledStatus(r.Status, r.Started, now)
			last := LastRun{Status: settled}
			take := func() bool {
				if span > 0 && now.Sub(r.Started) > span {
					return false
				}
				if len(statuses) > 0 && !slices.ContainsFunc(statuses, func(s string) bool { return statusFits(s, settled, last.Bad()) }) {
					return false
				}
				return true
			}
			if hit, ok := runHit(f, r, settled, last.Bad(), words); ok && take() {
				out = append(out, hit)
			}
			if newestOnly {
				break // the first whole run is the newest; later ones are history
			}
		}
	}
	return newest(out)
}

func runHit(f FlowOption, r flowi.RunSummary, settled string, bad bool, words []string) (HistoryHit, bool) {
	trigger := TriggerWords(r.Trigger)
	pool := []struct{ label, text string }{
		{"Flow", f.Path}, {"Collection", f.Collection}, {"Status", settled + " " + statusWord(settled)}, {"Environment", r.Env}, {"Started by", trigger}, {"Run", r.ID},
	}
	for _, n := range r.Nodes {
		pool = append(pool, struct{ label, text string }{"Step", n.Name + " " + n.ID + " " + n.Status})
	}
	snippet, label, ok := matchAll(words, pool)
	if !ok {
		return HistoryHit{}, false
	}
	detail := []string{}
	if r.Env != "" {
		detail = append(detail, "in "+r.Env)
	}
	if trigger != "" {
		detail = append(detail, "started by "+trigger)
	}
	if took := RunTookText(r.Duration); took != "" {
		detail = append(detail, took)
	}
	if label != "Step" && label != "Run" {
		snippet, label = "", "" // a match in a name the row shows already needs no second line
	}
	return HistoryHit{ID: "run:" + r.ID, Kind: HistoryRun, Title: f.Path, Detail: strings.Join(detail, ", "), Status: settled, Bad: bad, At: r.Started,
		Snippet: snippet, SnippetLabel: label, Node: "f:" + string(f.CollectionID) + ":" + string(f.ID), Run: r.ID}, true
}

// statusWord is how a status is also said, so "did not finish" finds an unfinished run.
func statusWord(status string) string {
	switch status {
	case "aborted", StatusUnfinished:
		return "did not finish"
	case "error":
		return "ended with an error"
	}
	return ""
}

func searchResponses(b HistorySearchBackend, cols []model.Collection, words, statusTerms []string, newestOnly bool, span time.Duration, statuses []string, now time.Time) []HistoryHit {
	var out []HistoryHit
	for _, c := range cols {
		recs, err := b.StoredRecords(c.Manifest.ID)
		if err != nil {
			continue // stored responses are a cache: one that cannot be read is not worth a message here
		}
		names := map[model.ID]string{}
		for _, r := range c.Requests {
			names[r.ID] = r.Name
		}
		seen := map[model.ID]bool{}
		slices.SortStableFunc(recs, func(a, b engine.Record) int { return b.At.Compare(a.At) })
		for _, rec := range recs {
			if newestOnly && seen[rec.RequestID] {
				continue
			}
			seen[rec.RequestID] = true
			if span > 0 && now.Sub(rec.At) > span {
				continue
			}
			text, bad := responseStatus(rec)
			if len(statuses) > 0 && !slices.ContainsFunc(statuses, func(s string) bool { return statusFits(s, map[bool]string{true: "failed", false: "passed"}[bad], bad) }) {
				continue
			}
			if len(statusTerms) > 0 && !slices.ContainsFunc(statusTerms, func(t string) bool { return statusTermFits(t, rec, text, bad) }) {
				continue
			}
			title := firstNonEmpty(names[rec.RequestID], rec.RequestPath, string(rec.RequestID))
			if hit, ok := responseHit(c, rec, title, text, bad, words); ok {
				out = append(out, hit)
			}
		}
	}
	return newest(out)
}

// responseStatus is how a saved response ended in a word, and whether that is a failure: its status, or for a message
// request its outcome, or for a gRPC call its code.
func responseStatus(rec engine.Record) (string, bool) {
	switch {
	case rec.Status > 0:
		return strconv.Itoa(rec.Status), rec.Status >= 400
	case rec.GRPCCode != "":
		return rec.GRPCCode, rec.GRPCCode != "OK"
	case rec.Outcome != "":
		return rec.Outcome, rec.Outcome != "ok"
	}
	return "no status", true
}

// statusTermFits is a `response:` term: "404" (a prefix), "4xx" (a class), "ok" and "failed", or a gRPC code or outcome.
func statusTermFits(term string, rec engine.Record, text string, bad bool) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	switch {
	case term == "":
		return true
	case term == "ok" || term == "passed":
		return !bad
	case term == "failed" || term == "error" && rec.Status > 0:
		return bad
	case len(term) == 3 && strings.HasSuffix(term, "xx"):
		return rec.Status/100 == int(term[0]-'0')
	}
	return strings.HasPrefix(strings.ToLower(text), term)
}

func responseHit(c model.Collection, rec engine.Record, title, status string, bad bool, words []string) (HistoryHit, bool) {
	body := recordBody(rec)
	var headers []string
	for _, h := range rec.Header {
		headers = append(headers, h.Name)
	}
	pool := []struct{ label, text string }{
		{"Request", title}, {"Request", rec.Request.Method}, {"URL", model.RedactedTarget(rec.Request.URL)}, {"Status", status},
		{"Headers", strings.Join(headers, ", ")}, {"Response", body},
	}
	snippet, label, ok := matchAll(words, pool)
	if !ok {
		return HistoryHit{}, false
	}
	if label != "Response" && label != "Headers" {
		snippet, label = "", ""
	}
	where := c.Manifest.Name
	detail := []string{where}
	if rec.Request.Method != "" {
		detail = append(detail, rec.Request.Method+" "+clip(model.RedactedTarget(rec.Request.URL), 80))
	}
	return HistoryHit{ID: "response:" + rec.ID, Kind: HistoryResponse, Title: title, Detail: strings.Join(detail, " · "), Status: status, Bad: bad, At: rec.At,
		Snippet: snippet, SnippetLabel: label, Node: "r:" + string(rec.CollectionID) + ":" + string(rec.RequestID)}, true
}

// recordBody is the text of a saved response, with credential-like runs cut out; "" for a binary or dropped body.
func recordBody(rec engine.Record) string {
	text := rec.Body.Text
	if text == "" && rec.Body.Parsed() != nil {
		if raw, err := json.Marshal(rec.Body.Parsed()); err == nil {
			text = string(raw)
		}
	}
	for _, m := range rec.Messages {
		text += " " + fmt.Sprint(m)
	}
	return maskCredentials(text)
}

// matchAll says whether every word is found in some piece of the pool, and returns the stretch around the first word
// found in a long text (a body), with the label of the piece it was in.
func matchAll(words []string, pool []struct{ label, text string }) (snippet, label string, ok bool) {
	for i, w := range words {
		found := false
		for _, p := range pool {
			lower := strings.ToLower(p.text)
			at := strings.Index(lower, w)
			if at < 0 {
				continue
			}
			found = true
			// Lower-casing can change a text's length (a few letters of a few alphabets); then the offset is not the text's.
			if len(lower) == len(p.text) && (i == 0 || snippet == "") {
				if p.label == "Response" || p.label == "Step" || p.label == "Headers" || p.label == "Run" {
					snippet, label = around(p.text, at, len(w)), p.label
				}
			}
			break
		}
		if !found {
			return "", "", false
		}
	}
	return snippet, label, true
}

// around is the text from snippetSide before the match to snippetSide after it, on one line, with an ellipsis where it was cut.
func around(text string, at, n int) string {
	from, to := max(0, at-snippetSide), min(len(text), at+n+snippetSide)
	for from > 0 && !isRuneStart(text[from]) {
		from--
	}
	for to < len(text) && !isRuneStart(text[to]) {
		to++
	}
	out := singleLine(text[from:to])
	if from > 0 {
		out = "…" + out
	}
	if to < len(text) {
		out += "…"
	}
	return out
}

func isRuneStart(b byte) bool { return b&0xC0 != 0x80 }

// newest sorts newest first and keeps the first maxHistoryHits.
func newest(hits []HistoryHit) []HistoryHit {
	slices.SortStableFunc(hits, func(a, b HistoryHit) int { return b.At.Compare(a.At) })
	if len(hits) > maxHistoryHits {
		hits = hits[:maxHistoryHits]
	}
	return hits
}

// HistorySearchBackend is what HistorySearch uses of the workspace.
type HistorySearchBackend interface {
	ResponsesBackend
	SavedRunsBackend
}
