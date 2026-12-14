// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// RouteView is an arrow of a flow that leaves an outcome of the request.
type RouteView struct {
	Flow string `json:"flow"` // the flow's path
	From string `json:"from"` // the step that sends the request
	To   string `json:"to"`   // the step the arrow leads to
}

// OutcomeTryView is what one outcome of the request says about the response on screen.
type OutcomeTryView struct {
	Name    string      `json:"name"`
	Rule    string      `json:"rule"`
	Verdict string      `json:"verdict"` // matches, misses, off, unknown (it needs a send) or error (the rule cannot be read)
	Note    string      `json:"note"`
	Routes  []RouteView `json:"routes"` // where a flow goes on from it; empty when no flow uses it
}

// ExtractTryView is what one extraction of the request takes from the response on screen.
type ExtractTryView struct {
	Name  string `json:"name"`
	Found bool   `json:"found"`
	Value string `json:"value"` // as text, cut for a row; "" when nothing matched
	Note  string `json:"note"`  // why nothing matched
}

// BodyReadView says that something the request does with its answer (an extraction, a check or an outcome rule) reads one
// value of the JSON body: the response tree marks it.
type BodyReadView struct {
	Path string `json:"path"` // the value's place, as a normalized JSON path ($['items'][0]['sku'])
	Kind string `json:"kind"` // extract, check or outcome
	By   string `json:"by"`   // the variable an extraction sets, the check as written, the outcome's name
}

// ResultTryView is what the request's checks, extractions and outcomes would do with the response it shows.
type ResultTryView struct {
	At       string           `json:"at"`     // when that response was received; "" when there is none
	Passed   bool             `json:"passed"` // whether the request would pass with it: the send's verdict, failed by a check that now fails
	Checks   []CheckEvalView  `json:"checks"`
	Extracts []ExtractTryView `json:"extracts"`
	Outcomes []OutcomeTryView `json:"outcomes"`
	// Taken lists the outcomes the response has, in the request's order: the exits a flow would take.
	Taken []string `json:"taken"`
	// Reads are the values of the JSON body that the request's extractions, checks and outcome rules read.
	Reads []BodyReadView `json:"reads"`
}

// TryResult tries the request's checks, extractions and outcome rules (as they are now, edits included) on the
// response the request shows, with no request sent: you see what a rule would do while you write it, and a POST
// that creates data does not create another record. Only HTTP responses are tried; for any other the lists are empty.
func (s *RequestService) TryResult(node string) ResultTryView {
	out := ResultTryView{Checks: []CheckEvalView{}, Extracts: []ExtractTryView{}, Outcomes: []OutcomeTryView{}, Taken: []string{}, Reads: []BodyReadView{}}
	var target flowi.RequestTarget
	s.with(node, func(o *openRequest) { target = o.req.Target() })
	routes := s.routesOf(target.Collection, target.Request) // reads the library: before the UI goroutine
	s.with(node, func(o *openRequest) {
		ex, ok := s.shownExchange(o)
		if !ok || ex.Result.Record == nil || ex.Result.Record.Kind != "" {
			return
		}
		try := engine.TryResult(*ex.Result.Record, ex.Result.Status, ex.Result.Checks, o.req.Current())
		out.At = ex.At.Local().Format(time.TimeOnly)
		out.Passed = try.Status == engine.StatusPassed
		for _, c := range try.Checks {
			out.Checks = append(out.Checks, CheckEvalView{Line: c.Line, Verdict: c.Verdict, Note: c.Note})
		}
		for _, e := range try.Extracts {
			v := ExtractTryView{Name: e.Name, Found: e.Found, Note: e.Note}
			if e.Found {
				v.Value = vm.ExtractedText(e.Value)
			}
			out.Extracts = append(out.Extracts, v)
		}
		for _, r := range try.Reads {
			out.Reads = append(out.Reads, BodyReadView{Path: r.Path, Kind: r.Kind, By: r.By})
		}
		for _, e := range try.Outcomes {
			v := OutcomeTryView{Name: e.Name, Rule: e.Rule, Verdict: e.Verdict, Note: e.Note, Routes: []RouteView{}}
			for _, r := range routes {
				if r.Outcome == e.Name {
					v.Routes = append(v.Routes, RouteView{Flow: r.Flow, From: r.From, To: r.To})
				}
			}
			if e.Verdict == engine.RuleMatches {
				out.Taken = append(out.Taken, e.Name)
			}
			out.Outcomes = append(out.Outcomes, v)
		}
	})
	return out
}

// routesOf lists the arrows the flows of the collection draw from the request's outcomes. It reads the library, so it
// is called off the UI goroutine. Before: TryResult called it on the UI goroutine.
func (s *RequestService) routesOf(collection, request model.ID) []vm.OutcomeRoute {
	if collection == "" {
		return nil
	}
	for _, c := range s.app.backend.Collections() {
		if c.Manifest.ID == collection {
			return vm.OutcomeRoutes(c, request)
		}
	}
	return nil
}

// RouteChoiceView is an arrow "Route it" could add: from the step of a flow that sends the request, on an outcome,
// to a step after it.
type RouteChoiceView struct {
	FlowNode  string `json:"flowNode"`  // the flow's tree node
	FlowLabel string `json:"flowLabel"` // the flow's path
	From      string `json:"from"`      // the step that sends the request (its id)
	FromName  string `json:"fromName"`
	To        string `json:"to"` // the step the arrow would lead to (its id)
	ToName    string `json:"toName"`
}

// RouteChoices lists the arrows that could be added from an outcome of the request: for each step of a flow that sends
// it, each step after it in the same list that no arrow from that outcome leads to yet. Empty when no flow sends the request.
func (s *RequestService) RouteChoices(node, outcome string) []RouteChoiceView {
	out := []RouteChoiceView{}
	s.with(node, func(o *openRequest) {
		t := o.req.Target()
		for _, c := range s.app.backend.Collections() {
			if c.Manifest.ID != t.Collection {
				continue
			}
			routes := vm.OutcomeRoutes(c, t.Request)
			for _, src := range vm.RouteSources(c, t.Request) {
				if !src.Offers(outcome) {
					continue
				}
				for _, to := range src.Targets {
					if slices.ContainsFunc(routes, func(r vm.OutcomeRoute) bool {
						return r.Outcome == outcome && r.Flow == src.FlowLabel && r.From == src.From.Name && r.To == to.Name
					}) {
						continue
					}
					out = append(out, RouteChoiceView{FlowNode: "f:" + string(c.Manifest.ID) + ":" + string(src.Flow), FlowLabel: src.FlowLabel,
						From: src.From.ID, FromName: src.From.Name, To: to.ID, ToName: to.Name})
				}
			}
		}
	})
	return out
}

// RouteOutcome adds an arrow to a flow: the step `to` runs when the step `from` (which sends this request) ends with
// the outcome. It is the edit dragging from the outcome's port makes, written to the flow's file at once: the flow need
// not be open. A flow that is open with unsaved changes is refused, so they are not saved along with it; a save that
// fails (the file changed on disk) is undone and says why. The file keeps its layout, comments and order: the arrow is
// one more entry in the step's after_outcome (or after_failure_of) list. node is the request's tab the outcome was
// dragged from: a tab that was closed meanwhile gets no arrow.
func (s *RequestService) RouteOutcome(node, outcome, flowNode, from, to string) error {
	if outcome == "" {
		return errors.New("choose the outcome to route")
	}
	w := s.app.watch()
	done := make(chan error, 1) // buffered: with an inline actor the save answers before this call waits
	s.app.actor.Do(func() {
		if _, open := s.reqs[node]; !open {
			done <- errors.New("the request is not open any more, so no arrow was added")
			return
		}
		s.app.flows.addArrow(flowNode, from, to, outcome, done)
	})
	return awaitErr(w, done)
}

// addArrow edits and saves the flow of flowNode (opening it if it is not open) and reports the result on done.
func (f *FlowService) addArrow(flowNode, from, to, outcome string, done chan<- error) {
	_, wasOpen := f.docs[flowNode]
	if _, err := f.open(flowNode); err != nil {
		done <- err
		return
	}
	o := f.docs[flowNode]
	finish := func(err error) {
		if !wasOpen && f.docs[flowNode] == o {
			delete(f.docs, flowNode) // it was opened only for this edit: nothing is left holding it
		}
		done <- err
	}
	if o.doc.Dirty() {
		finish(errors.New("the flow has changes that are not saved. Save or discard them in the flow, then route the outcome"))
		return
	}
	if err := o.doc.ConnectOutcome(from, to, outcome); err != nil {
		finish(err)
		return
	}
	o.doc.SaveThen(false, func() {
		if !o.doc.Dirty() {
			finish(nil)
			return
		}
		o.doc.Undo()
		finish(fmt.Errorf("the flow could not be saved, so no arrow was added: %s", saveFailure(o.doc)))
	})
}

// saveFailure says why a flow's save did not go through, in words.
func saveFailure(d *vm.FlowDoc) string {
	switch {
	case d.Err() != "":
		return d.Err()
	case d.ChangedOnDisk():
		return "the file changed on disk. Open the flow to choose between the two."
	}
	return "saving would drop the comments in the file. Open the flow and save it there."
}
