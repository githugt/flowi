// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// Problem is one row of the Problems panel.
type Problem struct {
	Severity string // error | warning | note
	Code     string
	Message  string // with its hint
	Brief    string // the message alone
	Hint     string // what to do about it; "" when the code has none
	File     string
	Where    string // file name with line and column
	Node     string // tree node to open on click; "" when the file has no screen
	// Ignore says how the problem can be ignored: nil for a problem that cannot (an error, or one that belongs to no
	// file of a collection, such as what a send reported).
	Ignore *IgnoreTarget
}

// IgnoreTarget is what a problem can be ignored by: in its file, in its whole collection, or for its host.
type IgnoreTarget struct {
	Collection string // the collection's id
	Name       string // and its name
	File       string // relative to the collection, written with /
	Kind       string // what the file is: request, flow, description or file
	Host       string // the host the problem is about; "" when it is not about one
}

// Problems is the Problems panel: workspace validation, refreshed after
// loads and saves.
type Problems struct {
	b        ProblemsBackend
	w        *Worker
	ws       *Workspace
	items    []Problem            // validation problems
	run      map[runKey][]Problem // what each request's last send and each flow's last run reported
	runDiags map[runKey]diag.List // the same, as the engine reported it, to take one out when it is ignored
	onChange []func()

	refreshing     bool // a validation is running
	refreshPending bool // another was asked for meanwhile; one more run covers every such ask
	ignored        map[model.ID][]flowi.IgnoreRule
}

// NewProblems returns the panel's view-model; it refreshes whenever ws
// changes.
func NewProblems(b ProblemsBackend, w *Worker, ws *Workspace) *Problems {
	p := &Problems{b: b, w: w, ws: ws, run: map[runKey][]Problem{}, runDiags: map[runKey]diag.List{}}
	ws.OnChange(p.Refresh)
	ws.OnFileChanged(func(string) { p.InvalidateIgnored() }) // the ignore file may be what changed
	return p
}

// OnChange registers f to run after a refresh.
func (p *Problems) OnChange(f func()) { p.onChange = append(p.onChange, f) }

// Refresh validates the workspace in the background.
//
// Before: every change started its own full validation, so a burst of them ran many at once, each finishing in any
// order. Now at most one runs and one more waits; the waiting one starts when the running one is done, so the last
// answer always comes from the newest workspace.
func (p *Problems) Refresh() {
	if p.refreshing {
		p.refreshPending = true
		return
	}
	p.refreshing = true
	type result struct {
		l  diag.List
		ok bool
	}
	validate := func() (r result) {
		defer func() {
			if v := recover(); v != nil { // Run drops a panicking call without telling done: keep the panel from stalling
				slog.Error("validation panicked", "panic", v)
				r = result{}
			}
		}()
		return result{l: p.b.Validate(), ok: true}
	}
	Run(p.w, validate, func(r result) {
		p.refreshing = false
		if r.ok {
			p.items = make([]Problem, len(r.l))
			for i, d := range r.l {
				p.items[i] = p.problemOf(d)
			}
			for _, f := range p.onChange {
				f()
			}
		}
		if p.refreshPending {
			p.refreshPending = false
			p.Refresh()
		}
	})
}

// InvalidateIgnored forgets the ignore rules read so far; call it when a collection's ignore file may have changed.
func (p *Problems) InvalidateIgnored() { p.ignored = nil }

// ignoredRules returns the collection's ignore rules, reading the file once until InvalidateIgnored.
//
// Before: the file was read on the UI goroutine after every send.
func (p *Problems) ignoredRules(c model.ID) []flowi.IgnoreRule {
	if rules, ok := p.ignored[c]; ok {
		return rules
	}
	rules, err := p.b.IgnoredProblems(c)
	if err != nil {
		return nil // not cached: the next ask tries again
	}
	if p.ignored == nil {
		p.ignored = map[model.ID][]flowi.IgnoreRule{}
	}
	p.ignored[c] = rules
	return rules
}

func (p *Problems) problemOf(d diag.Diagnostic) Problem {
	brief, hint := diag.English().Message(d)
	msg := brief
	if hint != "" {
		msg += " (" + hint + ")"
	}
	where := p.placeOf(d.File)
	if d.Pos.Line > 0 {
		where += fmt.Sprintf(":%d:%d", d.Pos.Line, d.Pos.Column)
	}
	sev := "warning"
	switch d.Severity {
	case diag.SeverityError:
		sev = "error"
	case diag.SeverityNote:
		sev = "note" // Before: a note was drawn as a warning
	case diag.SeverityWarning:
	}
	return Problem{Severity: sev, Code: string(d.Code), Message: msg, Brief: brief, Hint: hint, File: d.File, Where: where, Node: p.nodeFor(d.File), Ignore: p.ignoreOf(d)}
}

// ignoreOf says what d can be ignored by, when it can: a warning in a file of a collection. An error stops a send, so it
// is never offered for ignoring.
func (p *Problems) ignoreOf(d diag.Diagnostic) *IgnoreTarget {
	if d.Severity == diag.SeverityError {
		return nil
	}
	for _, c := range p.ws.Collections() {
		rel, err := filepath.Rel(c.Root, d.File)
		if c.Root == "" || err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		rel = filepath.ToSlash(rel)
		kind := "file"
		switch {
		case slices.ContainsFunc(c.Requests, func(r model.Request) bool { return r.File == d.File }):
			kind = "request"
		case slices.ContainsFunc(c.Flows, func(f model.Flow) bool { return f.File == d.File }):
			kind = "flow"
		case strings.HasPrefix(rel, "descriptions/") || strings.HasPrefix(rel, "protos/"):
			kind = "description"
		}
		return &IgnoreTarget{Collection: string(c.Manifest.ID), Name: c.Manifest.Name, File: rel, Kind: kind, Host: flowi.ProblemHost(d)}
	}
	return nil
}

// placeOf names a file the way a person finds it: the collection, then the path inside it. Before, only the base
// name showed, so two login.req.yaml in different folders looked the same. A file outside every collection keeps
// its base name.
func (p *Problems) placeOf(file string) string {
	for _, c := range p.ws.Collections() {
		rel, err := filepath.Rel(c.Root, file)
		if c.Root == "" || err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		return c.Manifest.Name + " › " + filepath.ToSlash(rel)
	}
	return filepath.Base(file)
}

// nodeFor finds the tree node showing file: a request, a flow or an environment.
func (p *Problems) nodeFor(file string) string {
	for _, c := range p.ws.Collections() {
		for _, r := range c.Requests {
			if r.File == file {
				return "r:" + string(c.Manifest.ID) + ":" + string(r.ID)
			}
		}
		// Before: a validation error in a flow file was a dead row.
		for _, f := range c.Flows {
			if f.File == file {
				return "f:" + string(c.Manifest.ID) + ":" + string(f.ID)
			}
		}
	}
	for _, e := range p.ws.Environment() {
		if e.File == file {
			return "e:" + e.File
		}
	}
	return ""
}

// runKey says what a run problem came from: the last send of a request, or the last run of a flow.
type runKey struct {
	flow       bool
	collection model.ID
	id         model.ID
}

func requestKey(t flowi.RequestTarget) runKey {
	return runKey{collection: t.Collection, id: t.Request}
}

func flowKey(t flowi.FlowTarget) runKey {
	return runKey{flow: true, collection: t.Collection, id: t.Flow}
}

// SetRun records what the last send of request t reported (assertion
// failures, missing variables, …), replacing its earlier report; an empty
// list clears it, as a passing send does. They are listed after the
// validation problems.
//
// A warning is placed in the request's file, so it can be ignored like a problem found in the files: for that request,
// for its host, or for the whole collection. What the collection already chose to ignore is left out.
func (p *Problems) SetRun(t flowi.RequestTarget, l diag.List) { p.setReported(requestKey(t), l) }

// SetFlowRun does the same for the last run of flow t: its warnings (a flaky step, a handled failure, a check that only
// warns) are listed after the validation problems and placed in the flow's file.
func (p *Problems) SetFlowRun(t flowi.FlowTarget, l diag.List) { p.setReported(flowKey(t), l) }

// IgnoredFor returns what a run of flow t asks before it reports a warning: whether the collection chose not to be told
// about it. The rules are read once, when the run starts.
func (p *Problems) IgnoredFor(t flowi.FlowTarget) func(diag.Diagnostic) bool {
	k := flowKey(t)
	root, file, _ := p.place(k)
	rules := p.ignoredRules(t.Collection)
	if root == "" || len(rules) == 0 {
		return func(diag.Diagnostic) bool { return false }
	}
	return func(d diag.Diagnostic) bool {
		d.File = file
		return slices.ContainsFunc(rules, func(r flowi.IgnoreRule) bool { return r.Matches(root, d) })
	}
}

func (p *Problems) setReported(k runKey, l diag.List) {
	root, file, _ := p.place(k)
	var kept diag.List
	var rules []flowi.IgnoreRule
	if root != "" {
		rules = p.ignoredRules(k.collection)
	}
	for _, d := range l {
		if d.Severity != diag.SeverityError && d.File == "" {
			d.File = file
		}
		if d.File != "" && slices.ContainsFunc(rules, func(r flowi.IgnoreRule) bool { return r.Matches(root, d) }) {
			continue
		}
		kept = append(kept, d)
	}
	p.setRun(k, kept)
}

// setRun lists diags as what the last send or run of k reported; none clears it.
func (p *Problems) setRun(k runKey, diags diag.List) {
	if len(diags) == 0 {
		delete(p.run, k)
		delete(p.runDiags, k)
	} else {
		_, _, node := p.place(k)
		items := make([]Problem, len(diags))
		for i, d := range diags {
			items[i] = p.problemOf(d)
			items[i].Where = lastRunTextOf(k)
			items[i].Node = node
		}
		p.run[k] = items
		p.runDiags[k] = diags
	}
	for _, f := range p.onChange {
		f()
	}
}

// DropRun takes out of what the sends and runs reported the problems a collection has just chosen to ignore.
func (p *Problems) DropRun(collection model.ID, rule flowi.IgnoreRule) {
	p.InvalidateIgnored()                          // the rules just changed
	for k, diags := range maps.Clone(p.runDiags) { // a copy: setRun changes the map
		if k.collection != collection {
			continue
		}
		root, _, _ := p.place(k)
		p.setRun(k, slices.DeleteFunc(slices.Clone(diags), func(d diag.Diagnostic) bool { return d.File != "" && rule.Matches(root, d) }))
	}
}

// place is the root of the collection of k, the file of its request or flow and the tree node that shows it; empty
// when they are not known.
func (p *Problems) place(k runKey) (root, file, node string) {
	for _, c := range p.ws.Collections() {
		if c.Manifest.ID != k.collection {
			continue
		}
		if k.flow {
			for _, f := range c.Flows {
				if f.ID == k.id {
					return c.Root, f.File, "f:" + string(k.collection) + ":" + string(k.id)
				}
			}
		} else {
			for _, r := range c.Requests {
				if r.ID == k.id {
					return c.Root, r.File, "r:" + string(k.collection) + ":" + string(k.id)
				}
			}
		}
		return c.Root, "", ""
	}
	return "", "", ""
}

// ClearRun forgets what the sends and runs reported. The validation problems stay: they
// are the files' own and go when the files are fixed.
func (p *Problems) ClearRun() {
	p.run = map[runKey][]Problem{}
	p.runDiags = map[runKey]diag.List{}
	for _, f := range p.onChange {
		f()
	}
}

// lastSendText and lastRunText are the "where" of a problem reported by a send, and by a flow run.
const (
	lastSendText = "last send"
	lastRunText  = "last run"
)

func lastRunTextOf(k runKey) string {
	if k.flow {
		return lastRunText
	}
	return lastSendText
}

// Items are the problems: validation first (errors first as validate sorts
// them), then what the last sends reported.
func (p *Problems) Items() []Problem {
	out := slices.Clone(p.items)
	targets := make([]runKey, 0, len(p.run))
	for k := range p.run {
		targets = append(targets, k)
	}
	slices.SortFunc(targets, func(a, b runKey) int {
		if a.collection != b.collection {
			return compareIDs(string(a.collection), string(b.collection))
		}
		if a.flow != b.flow {
			if a.flow {
				return 1 // requests first, then flows
			}
			return -1
		}
		return compareIDs(string(a.id), string(b.id))
	})
	for _, k := range targets {
		out = append(out, p.run[k]...)
	}
	return out
}

func compareIDs(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// ForFile lists the problems of one file.
func (p *Problems) ForFile(file string) []Problem {
	var out []Problem
	for _, it := range p.items {
		if it.File == file {
			out = append(out, it)
		}
	}
	return out
}

// Summary counts errors and warnings: "2 errors, 1 warning", with ", 1 note" after them when there are notes.
func (p *Problems) Summary() string {
	var errs, warns, notes int
	for _, it := range p.Items() {
		switch it.Severity {
		case "error":
			errs++
		case "note":
			notes++
		default:
			warns++
		}
	}
	out := plural(errs, "error") + ", " + plural(warns, "warning")
	if notes > 0 {
		out += ", " + plural(notes, "note")
	}
	return out
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// ProblemsBackend is what Problems uses of the workspace.
type ProblemsBackend interface {
	CollectionsBackend
	SpecsBackend
}
