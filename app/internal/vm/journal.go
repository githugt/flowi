// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The journal is what the Home page lists: the requests that were sent and the flows that were run, newest first, each
// with how it ended and, when it went wrong, why.

// What a journal entry is of.
const (
	JournalRequest = "request"
	JournalFlow    = "flow"
)

// How a journal entry ended, for its colour.
const (
	JournalOK   = "ok"
	JournalWarn = "warn"
	JournalFail = "fail"
)

const (
	maxJournal       = 100             // entries kept, newest first
	journalFlowRuns  = 30              // saved runs read per flow
	slowResponse     = 3 * time.Second // a response that went well but took this long is marked slow
	journalReasonLen = 160             // the length of a reason line
)

// JournalEntry is one send or one flow run.
type JournalEntry struct {
	ID    string
	Kind  string // JournalRequest or JournalFlow
	At    time.Time
	Verb  string // GET, MQTT …, or FLOW
	Title string
	Where string // "Demo shop / orders", or for a flow "Demo shop · 5 steps"
	// Status is the answer in a word or two: "200", "422", "passed", "slow 4.2 s". Level colours it.
	Status string
	Level  string // JournalOK, JournalWarn or JournalFail
	Reason string // why it went wrong, one line; "" when it did not
	Node   string // the tree row of the request or flow
	Run    string // the run to open, for a flow run
	// Address is what a send asked for, "GET https://…", with anything that looks like a credential cut out; "" for a flow.
	Address string
	Took    time.Duration // how long the send or the run took, 0 when not known
	// Steps is how each step of a flow run went, in order: "ok", "bad", or "no" for one that did not run.
	Steps []string
}

// Journal lists what was sent and run. sent is this session's responses (a copy taken on the UI goroutine), which
// know how their checks went; the responses saved on disk and the saved runs of the flows add what came before.
// drafts are the ids of the Scratch collection, whose entries say "Drafts". It reads files, so call it off the UI goroutine.
//
// A response saved by a step of a flow is part of that run's entry and gets none of its own. A request or flow that
// no longer exists is left out: there is nothing to open.
func Journal(b JournalBackend, cols []model.Collection, drafts map[model.ID]bool, sent []Exchange, now time.Time) []JournalEntry {
	out, runs := journalRuns(b, cols, drafts, now)
	seen := map[string]bool{} // record ids already listed
	for _, ex := range sent {
		c, r, ok := findSent(cols, ex.Target)
		if !ok {
			continue
		}
		id := "x" + strconv.Itoa(ex.ID) // a send that made no record
		if rec := ex.Result.Record; rec != nil && rec.ID != "" {
			if seen[rec.ID] {
				continue
			}
			seen[rec.ID], id = true, rec.ID
		}
		if ex.Result.RunID != "" {
			runs[ex.Result.RunID] = true // what a hook of this send saved belongs to it
		}
		out = append(out, requestEntry(c, r, drafts[c.Manifest.ID], journalSend{
			id: id, at: ex.At, rec: ex.Result.Record, status: ex.Result.Status, checks: ex.Result.Checks, diags: ex.Result.Diags,
		}))
	}
	for _, c := range cols {
		recs, err := b.StoredRecords(c.Manifest.ID)
		if err != nil {
			continue // stored responses are a cache: one that cannot be read is not worth a message here
		}
		for _, rec := range recs {
			// A pinned example is in the list too: it has no time and was not sent from here.
			if rec.At.IsZero() || rec.ID != "" && seen[rec.ID] || rec.RunID != "" && runs[rec.RunID] {
				continue
			}
			seen[rec.ID] = true
			_, r, ok := findRequest(cols, flowi.RequestTarget{Collection: c.Manifest.ID, Request: rec.RequestID})
			if !ok {
				continue
			}
			out = append(out, requestEntry(c, r, drafts[c.Manifest.ID], journalSend{id: firstNonEmpty(rec.ID, string(rec.RequestID)+"@"+strconv.FormatInt(rec.At.UnixNano(), 10)), at: rec.At, rec: &rec}))
		}
	}
	slices.SortStableFunc(out, func(a, b JournalEntry) int { return b.At.Compare(a.At) })
	return out[:min(len(out), maxJournal)]
}

// journalRuns are the entries of the saved flow runs, and the ids of every run read (part runs and checks included),
// whose saved responses are not sends of their own.
func journalRuns(b JournalBackend, cols []model.Collection, drafts map[model.ID]bool, now time.Time) ([]JournalEntry, map[string]bool) {
	var out []JournalEntry
	ids := map[string]bool{}
	for _, f := range FlowOptionsOf(cols) {
		target := flowi.FlowTarget{Collection: f.CollectionID, Flow: f.ID}
		for _, r := range b.FlowRuns(target, journalFlowRuns) {
			ids[r.ID] = true
			if !r.Counted() {
				continue
			}
			where := f.Collection
			if drafts[f.CollectionID] {
				where = draftsPlace
			}
			if n := len(r.Nodes); n > 0 {
				where += " · " + plural(n, "step")
			}
			where = inEnvironment(where, r.Env)
			e := JournalEntry{ID: "run:" + string(f.ID) + ":" + r.ID, Kind: JournalFlow, At: r.Started, Verb: "FLOW", Title: f.Path, Where: where,
				Node: "f:" + string(f.CollectionID) + ":" + string(f.ID), Run: r.ID, Took: r.Duration, Steps: stepMarks(r.Nodes)}
			e.Status = settledStatus(r.Status, r.Started, now)
			switch {
			case LastRun{Status: e.Status}.Bad():
				e.Level, e.Reason = JournalFail, runReason(b, target, r)
			case e.Status == "passed":
				e.Level = JournalOK
			default:
				e.Level = JournalWarn
			}
			if e.Status == StatusUnfinished {
				e.Status = "did not finish"
			}
			out = append(out, e)
		}
	}
	return out, ids
}

func stepMarks(nodes []flowi.RunNodeSummary) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		switch n.Status {
		case "passed":
			out[i] = "ok"
		case "failed", "error":
			out[i] = "bad"
		default:
			out[i] = "no"
		}
	}
	return out
}

// runReason names the first step of a run that failed, and what it answered.
func runReason(b JournalBackend, target flowi.FlowTarget, r flowi.RunSummary) string {
	i := slices.IndexFunc(r.Nodes, func(n flowi.RunNodeSummary) bool { return n.Status == "failed" || n.Status == "error" })
	if i < 0 {
		return ""
	}
	failed := r.Nodes[i]
	reason := firstNonEmpty(failed.Name, failed.ID) + " failed"
	if steps, err := b.FlowRunSteps(target, r.ID); err == nil {
		for _, s := range steps.Steps {
			if s.ID == failed.ID && s.Code > 0 {
				reason += " with " + strconv.Itoa(s.Code)
			}
		}
	}
	return reasonLine(reason)
}

// draftsPlace is where an entry of a draft collection says it is.
const draftsPlace = "Drafts"

// journalSend is one send as the journal reads it, from this session or from a saved response.
type journalSend struct {
	id     string
	at     time.Time
	rec    *engine.Record // nil for a send that never made a request
	status engine.Status  // how the send ended with its checks; "" for a saved response, which does not say
	checks []engine.CheckEval
	diags  diag.List
}

func requestEntry(c model.Collection, r model.Request, draft bool, s journalSend) JournalEntry {
	e := JournalEntry{ID: "send:" + s.id, Kind: JournalRequest, At: s.at, Verb: verbOf(r), Level: JournalOK,
		Node: "r:" + string(c.Manifest.ID) + ":" + string(r.ID)}
	e.Title = firstNonEmpty(r.Name, path.Base(r.Path))
	e.Where = c.Manifest.Name
	if dir := path.Dir(r.Path); dir != "." {
		e.Where += " / " + strings.ReplaceAll(dir, "/", " / ")
	}
	if draft {
		e.Where = draftsPlace
	}
	bad := false
	if rec := s.rec; rec != nil {
		e.Where = inEnvironment(e.Where, rec.Env)
		if rec.Kind == "" && rec.Request.Method != "" {
			e.Verb = rec.Request.Method
		}
		// A try-out request has no name of its own: the address sent names it.
		if draft && unnamed(r) && rec.Request.URL != "" {
			e.Title = addressName(rec.Request.URL)
		}
		if rec.Request.URL != "" {
			e.Address = singleLine(e.Verb + " " + maskAddress(rec.Request.URL))
		}
		e.Took = rec.Timings.Total
		e.Status, bad = responseStatus(*rec)
		if e.Status == "no status" {
			e.Status = "no answer"
		}
	} else {
		e.Status, bad = "not sent", true
	}
	// The send's own verdict wins where there is one: checks can expect a 404, and can fail a 200.
	switch s.status {
	case engine.StatusFailed, engine.StatusError:
		bad = true
	case engine.StatusPassed:
		if len(s.checks) > 0 {
			bad = false
		}
	}
	switch {
	case s.status == engine.StatusCancelled:
		e.Level, e.Status = JournalWarn, "cancelled"
	case bad:
		e.Level, e.Reason = JournalFail, sendReason(s)
	case s.rec != nil && s.rec.Kind == "" && s.rec.Timings.Total >= slowResponse:
		e.Level, e.Status = JournalWarn, "slow "+TookText(s.rec.Timings.Total)
	}
	return e
}

// sendReason says why a send went wrong: what the server rejected, else the check that failed, else the problem the
// send reported.
func sendReason(s journalSend) string {
	if s.rec != nil {
		if d := Diagnose(*s.rec, s.diags); d != nil {
			if len(d.Fields) > 0 {
				return reasonLine(d.Fields[0].Field + ": " + d.Fields[0].Message)
			}
			return reasonLine(d.Title)
		}
	}
	for _, c := range s.checks {
		if c.Verdict == "failed" || c.Verdict == "error" {
			text := "check failed: " + c.Line
			if c.Note != "" {
				text += " (" + c.Note + ")"
			}
			return reasonLine(text)
		}
	}
	for _, d := range s.diags {
		if d.Severity == diag.SeverityError {
			msg, _ := diag.English().Message(d)
			return reasonLine(msg)
		}
	}
	if s.rec != nil {
		return reasonLine(firstNonEmpty(s.rec.GRPCMessage, lastError(*s.rec)))
	}
	return ""
}

// reasonLine fits a reason on one line, with anything that looks like a credential cut out.
func reasonLine(s string) string { return clip(maskCredentials(singleLine(s)), journalReasonLen) }

func findRequest(cols []model.Collection, t flowi.RequestTarget) (model.Collection, model.Request, bool) {
	for _, c := range cols {
		if c.Manifest.ID != t.Collection {
			continue
		}
		for _, r := range c.Requests {
			if r.ID == t.Request {
				return c, r, true
			}
		}
	}
	return model.Collection{}, model.Request{}, false
}

// findSent is the request a send of this session was of, wherever it is now: saving a draft, or moving a request, takes
// it to another collection with the same id.
func findSent(cols []model.Collection, t flowi.RequestTarget) (model.Collection, model.Request, bool) {
	if c, r, ok := findRequest(cols, t); ok {
		return c, r, true
	}
	for _, c := range cols {
		if moved, r, ok := findRequest(cols, flowi.RequestTarget{Collection: c.Manifest.ID, Request: t.Request}); ok {
			return moved, r, true
		}
	}
	return model.Collection{}, model.Request{}, false
}

// JournalDay is the heading an entry made at `at` stands under, as seen at now: "Today", "Yesterday", the weekday for
// the rest of the last week, then the date.
func JournalDay(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, t.Location()) }
	switch days := int(day(now).Sub(day(at)).Round(24*time.Hour) / (24 * time.Hour)); {
	case days <= 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days < 7:
		return at.Weekday().String()
	case at.Year() == now.Year():
		return at.Format("2 January")
	}
	return at.Format("2 January 2006")
}

// JournalBackend is what Journal uses of the workspace.
type JournalBackend interface {
	ResponsesBackend
	SavedRunsBackend
}

// inEnvironment adds to where the environment it was sent or run in.
//
// Before: Home showed the selected environment over every entry, whichever one each had been sent in.
func inEnvironment(where, env string) string {
	if env == "" {
		return where
	}
	return where + " · " + env
}
