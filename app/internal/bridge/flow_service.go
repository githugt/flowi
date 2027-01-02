// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"

	"github.com/githugt/flowi/app/internal/canvas"
	"github.com/githugt/flowi/app/internal/card"
	"github.com/githugt/flowi/app/internal/vm"
)

// Card is what a canvas unit shows.
type Card struct {
	Title    string     `json:"title"`
	Tip      string     `json:"tip"` // the tooltip of the title: the step's id and its description, which a name hides
	Subtitle string     `json:"subtitle"`
	Hooks    []HookTick `json:"hooks"`              // a request step: the hooks that run around it, and how each went
	Face     card.Card  `json:"face"`               // what the card shows: badge, sub-line, summary rows, ports
	Color    string     `json:"color,omitempty"`    // the colour the person gave the step
	Skipped  bool       `json:"skipped"`            // this run leaves the step out
	SkipNote string     `json:"skipNote,omitempty"` // "login is skipped, so this has no value", on a step that reads from one
	Break    bool       `json:"break"`              // a debug session pauses before this step
	Paused   bool       `json:"paused"`             // a debug session is waiting before this step now
	// ArrowStyle is how the arrows that leave the step are drawn: "curved", or "" for the default, square.
	ArrowStyle string `json:"arrowStyle,omitempty"`
	// Note is the line of text the person put above the step. It is not a step.
	Note string `json:"note,omitempty"`
}

// FlowView is an open flow as the canvas shows it.
type FlowView struct {
	// Path and Collection name the flow as `flowi run <path> --collection <name>` does: the saved file's path (without
	// flows/ and .arazzo.yaml) and the collection's name.
	Path       string     `json:"path"`
	Collection string     `json:"collection"`
	Rev        int        `json:"rev"`       // bumped by every change to the flow
	Selected   string     `json:"selected"`  // the selected step id, "" for none
	Selection  []string   `json:"selection"` // every selected step, the primary last
	Chips      []ChipView `json:"chips"`
	// Facts is the line under the name: "Five steps, usually 1.9 s" (the time is from the past runs, left out with none).
	Facts     string     `json:"facts"`
	Form      Form       `json:"form"`
	Start     card.Card  `json:"start"`   // the flow's inputs, drawn as the first card
	Inputs    []IOView   `json:"inputs"`  // what the Start card's rows open
	Outputs   []IOView   `json:"outputs"` // what the End card's rows open
	End       *card.Card `json:"end"`     // its outputs, drawn as the last card; nil without outputs
	Run       RunView    `json:"run"`
	Skips     SkipView   `json:"skips"`
	Debug     DebugView  `json:"debug"`
	Vars      VarsView   `json:"vars"`
	Node      string     `json:"node"` // the workspace tree node it was opened from
	Name      string     `json:"name"`
	Dirty     bool       `json:"dirty"`
	OnDisk    bool       `json:"onDisk"`
	NeedsDrop bool       `json:"needsDrop"`
	CanUndo   bool       `json:"canUndo"`
	// UndoLabel and RedoLabel say what the buttons would do: "Undo: delete 3 steps".
	UndoLabel string          `json:"undoLabel"`
	RedoLabel string          `json:"redoLabel"`
	CanRedo   bool            `json:"canRedo"`
	Error     string          `json:"error,omitempty"`
	Diagram   canvas.Diagram  `json:"diagram"`
	Cards     map[string]Card `json:"cards"` // by unit id
	Data      []DataEdge      `json:"data"`  // values that pass between units
}

// FlowCatalogs are the lists every flow offers alike: the step types and what the step popup offers. They never
// change while the app runs, so the window asks once ("Catalogs") and keeps them.
//
// Before: every FlowView carried both, and a view goes out on every edit.
type FlowCatalogs struct {
	Palette []PaletteEntry `json:"palette"`
	Steps   []StepChoice   `json:"steps"` // what the step popup offers
}

// Catalogs are the step types and the step popup's choices.
func (s *FlowService) Catalogs() FlowCatalogs {
	return FlowCatalogs{Palette: paletteOf(), Steps: stepsOf()}
}

// DataEdge is a value one unit's step makes and another unit's step reads;
// the canvas draws it apart from the run order.
type DataEdge struct {
	From  string `json:"from"` // unit ids
	To    string `json:"to"`
	Label string `json:"label"`
}

type openFlow struct {
	doc *vm.FlowDoc
	// fileless: the document has no flow file (a request's hooks, adopted under a row of its own), so a reload of the
	// workspace has nothing to look it up by and must leave it alone.
	fileless bool
	run      *vm.FlowRun
	history  *vm.RunHistory
	selected string   // the step the inspector shows
	also     []string // other selected steps (shift-click)
	// drift is the last drift check, kept so the person can accept what it found without running the flow again;
	// driftFail is the kinds that fail it, driftEnv the environment it ran in and accepted the requests accepted since.
	drift     *flowi.DriftReport
	driftFail []schemainfer.DriftKind
	driftEnv  string
	accepted  map[string]bool
}

// FlowService is the set of flow documents open in the window.
type FlowService struct {
	app  *App
	docs map[string]*openFlow // by tree node id; used on the actor only
}

// Open opens the flow of a tree node, or returns the one already open.
// Every change to it publishes the "flow" event with the new FlowView.
func (s *FlowService) Open(node string) (FlowView, error) {
	var view FlowView
	var err error
	s.app.actor.Do(func() { view, err = s.open(node) })
	return view, err
}

func (s *FlowService) open(node string) (FlowView, error) {
	if o, ok := s.docs[node]; ok {
		return s.view(node, o), nil
	}
	n := s.app.workspace.Node(node)
	if n.Kind != vm.NodeFlow {
		return FlowView{}, fmt.Errorf("%q is not a flow", node)
	}
	c, ok := s.app.workspace.Collection(n.Collection)
	if !ok {
		return FlowView{}, fmt.Errorf("collection of %q is not loaded", node)
	}
	for _, f := range c.Flows {
		if f.ID != n.Flow {
			continue
		}
		doc := vm.NewFlowDoc(s.app.backend, s.app.worker, c, f)
		doc.UseGraphView()
		o := &openFlow{doc: doc, run: vm.NewFlowRun(s.app.backend, s.app.worker, doc), history: vm.NewRunHistory(s.app.backend, s.app.worker, doc)}
		// Before: a closed tab's late events (a run, an autosave) still reached the page and created the flow again.
		open := func() bool { return s.docs[node] == o }
		doc.OnChange(func() {
			if open() {
				s.app.emit("flow", s.view(node, o))
			}
		})
		o.run.OnPrompt(s.app.promptPerson)
		o.run.LogTo(s.app.log, node)
		o.run.IgnoreWith(s.app.problems.IgnoredFor)
		o.run.OnWarnings(s.app.problems.SetFlowRun)
		o.run.OnStatusSettled(func() {
			if open() {
				s.app.emit("flowrun", FlowRunEvent{Node: node, Run: runViewOf(o)})
			}
		})
		// The hook ticks on the cards are part of the flow view, so a run's change publishes both.
		wasRunning := false
		o.run.OnChange(func() {
			if !open() {
				return
			}
			if now := o.run.Running(); now != wasRunning {
				// A run began or ended: the Schedules rows show it, and read the report it saved when it ends.
				wasRunning = now
				s.app.schedules.runChanged(now)
			}
			s.app.emit("flowrun", FlowRunEvent{Node: node, Run: runViewOf(o)})
			s.app.emit("flow", s.view(node, o))
		})
		// The note that a flow passes again is for a run that arrives while the flow is open, not for the list as first read.
		read, latest := false, time.Time{}
		o.history.OnChange(func() {
			if !open() {
				return
			}
			s.app.emit("flowhistory", historyEvent(node, o.history))
			s.app.emit("flow", s.view(node, o)) // its facts line reads the runs
			// A later start than any seen: deleting the newest run brings no older one back as news.
			// Only a run of the flow itself is news. Before: a row of a data run brought the old "Back to green" up again.
			newest := latest
			if started := vm.NewestCounted(o.history.Runs()); started.After(latest) {
				newest = started
			}
			if note := vm.BackToGreen(o.history.Runs()); read && newest.After(latest) && note != "" {
				s.app.emit("notice", Notice{Level: "info", Text: note})
			}
			read, latest = true, newest
		})
		s.docs[node] = o
		doc.RestoreKept(func(bool) {}) // edits kept at the last quit come back as unsaved changes
		return s.view(node, o), nil
	}
	return FlowView{}, fmt.Errorf("flow of %q not found", node)
}

// adopt makes a document that has no file of its own (a request's hooks)
// editable under row, with the flow editor's commands.
func (s *FlowService) adopt(row string, doc *vm.FlowDoc) {
	doc.UseGraphView()
	o := &openFlow{doc: doc, fileless: true, run: vm.NewFlowRun(s.app.backend, s.app.worker, doc), history: vm.NewRunHistory(s.app.backend, s.app.worker, doc)}
	doc.OnChange(func() { s.app.emit("flow", s.view(row, o)) })
	s.docs[row] = o
}

// Close forgets the open flow of a tree node, discarding unsaved edits. A run that is still going stops first: it
// sends real requests, and with the tab gone the user could no longer cancel it.
func (s *FlowService) Close(node string) {
	s.app.actor.Do(func() {
		if o, ok := s.docs[node]; ok {
			o.run.Cancel()
		}
		delete(s.docs, node)
	})
}

// cancelRuns stops every run that is still going; the app calls it before it quits.
func (s *FlowService) cancelRuns() {
	s.app.actor.Do(func() {
		for _, o := range s.docs {
			o.run.Cancel()
		}
	})
}

// Running lists the nodes whose flow is running, so the window can ask before it closes them.
func (s *FlowService) Running() []string {
	var nodes []string
	s.app.actor.Do(func() {
		for node, o := range s.docs {
			if o.run.Running() {
				nodes = append(nodes, node)
			}
		}
	})
	slices.Sort(nodes)
	return nodes
}

// SetPosition records where the user dropped a unit.
func (s *FlowService) SetPosition(node, unit string, x, y int64) {
	s.with(node, func(d *vm.FlowDoc) { d.SetPosition(unit, model.Point{X: x, Y: y}) })
}

// Undo undoes the last structural edit.
func (s *FlowService) Undo(node string) { s.with(node, (*vm.FlowDoc).Undo) }

// Redo redoes what Undo undid.
func (s *FlowService) Redo(node string) { s.with(node, (*vm.FlowDoc).Redo) }

// Save writes the flow and its layout.
func (s *FlowService) Save(node string) { s.with(node, func(d *vm.FlowDoc) { d.Save(false) }) }

// Delete removes steps by node id.
func (s *FlowService) Delete(node string, ids []string) {
	s.with(node, func(d *vm.FlowDoc) { d.Delete(ids...) })
}

// Insert adds a step of type typ into the list at listPath, at index, and
// returns its id.
func (s *FlowService) Insert(node, typ, listPath string, index int) string {
	var id string
	s.with(node, func(d *vm.FlowDoc) { id = d.Insert(model.NodeType(typ), listPath, index, nil) })
	return id
}

func (s *FlowService) with(node string, f func(*vm.FlowDoc)) {
	s.app.actor.Do(func() {
		if o, ok := s.docs[node]; ok {
			f(o.doc)
		}
	})
}

// view builds the FlowView; call it on the actor.
func (s *FlowService) view(node string, o *openFlow) FlowView {
	d := o.doc
	o.prune()
	diagram := d.Diagram()
	_, rev := d.Snapshot()
	start, end := startEndOf(o)
	return FlowView{
		Rev:  rev,
		Path: d.SavedPath(), Collection: d.CollectionName(),
		Node: node, Name: d.Draft().Name, Dirty: d.Dirty(), OnDisk: d.ChangedOnDisk(), NeedsDrop: d.NeedsDropConfirm(), CanUndo: d.CanUndo(), CanRedo: d.CanRedo(), UndoLabel: d.UndoLabel(), RedoLabel: d.RedoLabel(),
		Facts: factsOf(o, diagram), Error: d.Err(), Diagram: diagram, Cards: s.cardsOf(o, diagram), Data: dataEdgesOf(d, diagram), Selection: o.selection(), Chips: chipsOf(d),
		Selected: o.selected, Form: s.formOf(d, o.run, o.selected),
		Run: runViewOf(o), Skips: skipsOf(o), Debug: debugOf(o), Vars: varsOf(o), Start: start, End: end, Inputs: inputViewsOf(d.Draft()), Outputs: outputViewsOf(d.Draft()),
	}
}

// dataEdgesOf maps the data links of the flow to the units that hold their
// steps. A link inside one unit (two steps of a strip) is not drawn.
func dataEdgesOf(d *vm.FlowDoc, g canvas.Diagram) []DataEdge {
	unitOf := map[string]string{}
	for _, u := range g.Units {
		for _, n := range u.Nodes {
			unitOf[n] = u.ID
		}
	}
	var out []DataEdge
	vias := map[[2]string][]string{} // the values passing between two units, in the order they are read
	for _, l := range analysis.DataLinks(d.Draft()) {
		from, to := unitOf[l.From], unitOf[l.To]
		if from == "" || to == "" || from == to {
			continue
		}
		key := [2]string{from, to}
		if len(vias[key]) == 0 {
			out = append(out, DataEdge{From: from, To: to})
		}
		vias[key] = append(vias[key], l.Via)
	}
	for i, e := range out {
		out[i].Label = dataLabel(vias[[2]string{e.From, e.To}])
	}
	if out == nil {
		return []DataEdge{}
	}
	return out
}

// dataLabel names the values on one arc by their whole paths ("Create_Example.body.id"). Two fit; more are counted.
func dataLabel(vias []string) string {
	const shown = 2
	if len(vias) <= shown {
		return strings.Join(vias, ", ")
	}
	return fmt.Sprintf("%s +%d more", strings.Join(vias[:shown], ", "), len(vias)-shown)
}

func (s *FlowService) cardsOf(o *openFlow, g canvas.Diagram) map[string]Card {
	cards := make(map[string]Card, len(g.Units))
	selected := o.selection()
	skips, debug := skipsOf(o), debugOf(o)
	for _, u := range g.Units {
		n, _ := o.doc.Node(u.Nodes[u.Core]) // the request of a block with attached actions, else the only or first node
		skipped, note := skipMark(skips, u.Nodes)
		cards[u.ID] = Card{Title: unitTitle(u, n, selected), Tip: unitTip(u, n, selected), Subtitle: unitSubtitle(u, n), Hooks: nonNilTicks(s.hookTicksOf(o, n)), Face: faceOf(o.doc, n), Color: n.Color, ArrowStyle: n.ArrowStyle, Note: n.Note, Skipped: skipped, SkipNote: note, Break: slices.ContainsFunc(u.Nodes, func(id string) bool { return slices.Contains(debug.Breaks, id) }), Paused: debug.Paused != "" && slices.Contains(u.Nodes, debug.Paused)}
	}
	return cards
}

// faceOf is what the step's card shows; empty when the document draws no cards.
func faceOf(d *vm.FlowDoc, n model.Node) card.Card {
	face, ok := d.Cards()[n.ID]
	if !ok {
		return card.Card{Rows: []card.Row{}, More: []card.Row{}, Ports: []card.Port{}}
	}
	return face
}

func nonNilTicks(t []HookTick) []HookTick {
	if t == nil {
		return []HookTick{}
	}
	return t
}

func unitTitle(u canvas.Unit, n model.Node, selected []string) string {
	switch {
	case u.Collapsed:
		return fmt.Sprintf("%d actions", len(u.Nodes))
	case u.Kind == canvas.KindStrip:
		return strings.Join(markSelected(u.Nodes, selected), " · ")
	case n.Name != "":
		// Before: the Name the Inspector offers was drawn nowhere, and a large flow read "request-17, set-9, condition-4".
		return n.Name
	}
	return n.ID
}

// unitTip is the tooltip of a card's title. A step with a name keeps its id there: expressions refer to it as
// nodes.<id>. The description follows.
func unitTip(u canvas.Unit, n model.Node, selected []string) string {
	tip := unitTitle(u, n, selected)
	if u.Collapsed || u.Kind == canvas.KindStrip {
		return tip
	}
	if n.Name != "" {
		tip += " (" + n.ID + ")"
	}
	if n.Description != "" {
		tip += "\n" + n.Description
	}
	return tip
}

// markSelected brackets the selected action of a strip: "set · [log] · note".
func markSelected(nodes []string, selected []string) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n
		if slices.Contains(selected, n) {
			out[i] = "[" + n + "]"
		}
	}
	return out
}

func unitSubtitle(u canvas.Unit, n model.Node) string {
	switch {
	case u.Kind == canvas.KindStrip:
		return strings.Join(u.Types, " · ")
	case n.Request != nil, n.Subflow != nil:
		return vm.NodeSummary(n)
	}
	text := vm.NodeSummary(n)
	if u.Concurrent {
		text += " ∥"
	}
	return text
}

// Revert reloads the flow from disk, dropping edits.
func (s *FlowService) Revert(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.Revert(); return nil })
}

// KeepMine lets the next save overwrite a change made to the file outside Flowi.
func (s *FlowService) KeepMine(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.KeepMine(); return nil })
}

// SaveDroppingComments saves although the file's comments are lost.
func (s *FlowService) SaveDroppingComments(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.ConfirmDrop(); return nil })
}

// DeclineDrop gives up a save that would drop comments.
func (s *FlowService) DeclineDrop(node string) {
	_ = s.edit(node, func(o *openFlow) error { o.doc.DeclineDrop(); return nil })
}

// selection is every selected step, the primary (the one the inspector shows) last.
func (o *openFlow) selection() []string {
	out := slices.Clone(o.also)
	if o.selected != "" {
		out = append(out, o.selected)
	}
	return nonNil(out)
}

// prune forgets selected steps that were deleted or renamed away.
func (o *openFlow) prune() {
	o.also = slices.DeleteFunc(o.also, func(id string) bool { _, ok := o.doc.Node(id); return !ok })
	if _, ok := o.doc.Node(o.selected); !ok {
		o.selected = ""
		if n := len(o.also); n > 0 {
			o.selected, o.also = o.also[n-1], o.also[:n-1]
		}
	}
}

// ChipView is one thing to tell about the flow: an error, steps that wait for
// a step after them, steps only Flowi can run, a change on disk, unsaved edits.
type ChipView struct {
	Kind  string   `json:"kind"` // error, needs, warning, disk, unsaved
	Text  string   `json:"text,omitempty"`
	Steps []string `json:"steps,omitempty"`
}

func chipsOf(d *vm.FlowDoc) []ChipView {
	out := []ChipView{}
	for _, c := range vm.FlowChips(d) {
		out = append(out, ChipView{Kind: string(c.Kind), Text: c.Text, Steps: nonNil(c.Steps)})
	}
	return out
}

// factsOf is the line under a flow's name.
func factsOf(o *openFlow, g canvas.Diagram) string {
	steps := 0
	for _, u := range g.Units {
		steps += len(u.Nodes)
	}
	return vm.FlowFacts(steps, vm.RunOverviewOf(o.history.Runs()).Median)
}
