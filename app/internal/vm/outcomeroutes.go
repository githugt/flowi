// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// OutcomeRoute is one arrow a flow draws from an outcome of a request: when the request ends with Outcome, the flow
// goes on to the step To.
type OutcomeRoute struct {
	Outcome string
	Flow    string // the flow's path (its name when it has none)
	From    string // the step that sends the request
	To      string // the step the arrow leads to
}

// OutcomeRoutes lists the arrows of the collection's flows that leave the request's outcomes, in flow order. A step
// that sends the request has an arrow on success when another step needs it, or follows it with no arrow of its own
// (the step after it in the same list); on failure when a step lists it in after-failure-of; and one per named
// outcome a step lists in after-outcome. A step that gives the request outcomes of its own only has the arrows of
// the outcomes it names.
func OutcomeRoutes(c model.Collection, request model.ID) []OutcomeRoute {
	var out []OutcomeRoute
	sends := sendsRequest(c, request)
	named := func(from model.Node, outcome string) bool {
		own := from.Request.Outcomes
		return len(own) == 0 || slices.ContainsFunc(own, func(o model.Outcome) bool { return o.Name == outcome })
	}
	var walk func(flow string, list []model.Node)
	walk = func(flow string, list []model.Node) {
		for i, from := range list {
			if sends(from) {
				for j, to := range list {
					if j == i {
						continue
					}
					add := func(outcome string) {
						if named(from, outcome) {
							out = append(out, OutcomeRoute{Outcome: outcome, Flow: flow, From: stepName(from), To: stepName(to)})
						}
					}
					needs, after := slices.Contains(to.Needs, from.ID), slices.Contains(to.AfterFailureOf, from.ID)
					if needs {
						add(model.OutcomeSuccess)
					}
					if after {
						add(model.OutcomeFailure)
					}
					if !needs && !after && j == i+1 && len(to.Needs) == 0 && len(to.AfterFailureOf) == 0 && len(to.AfterOutcome) == 0 && !to.Unlinked {
						add(model.OutcomeSuccess) // a step with no arrow of its own follows the one before it
					}
					for _, entry := range to.AfterOutcome {
						if step, name, ok := strings.Cut(entry, ":"); ok && step == from.ID {
							add(name)
						}
					}
				}
			}
			for _, children := range from.Children() {
				walk(flow, children)
			}
		}
	}
	for _, f := range c.Flows {
		label := f.Path
		if label == "" {
			label = f.Name
		}
		walk(label, f.Nodes)
	}
	return out
}

// ExtractedText is a value an extraction took, as text for a row: a string as it is, anything else as JSON, cut
// to what fits a chip.
func ExtractedText(v any) string { return shortenValue(v) }

// sendsRequest returns whether a step sends the request of this collection (by id, or by its path).
func sendsRequest(c model.Collection, request model.ID) func(model.Node) bool {
	byPath := map[string]model.ID{}
	for _, r := range c.Requests {
		byPath[r.Path] = r.ID
	}
	return func(n model.Node) bool {
		if n.Request == nil || n.Request.Request.Collection != "" {
			return false
		}
		id := n.Request.Request.ID
		if id == "" {
			id = byPath[n.Request.Request.Path]
		}
		return id == request
	}
}

// RouteStep is a step of a flow, by its id and the name it is shown with.
type RouteStep struct {
	ID   string
	Name string
}

// RouteSource is a step of a flow that sends the request, and the steps an arrow from it could lead to: the steps after
// it in its own list (a step waits only for a step next to it).
type RouteSource struct {
	Flow      model.ID
	FlowLabel string // the flow's path (its name when it has none)
	From      RouteStep
	Targets   []RouteStep
	// Own names the outcomes the step gives the request when it has a list of its own (a step with one only has arrows
	// for those); nil when it uses the request's.
	Own []string
}

// RouteSources lists, for each step of the collection's flows that sends the request, where an arrow from one of its
// outcomes could go, in flow order. "Route it" offers these.
func RouteSources(c model.Collection, request model.ID) []RouteSource {
	var out []RouteSource
	sends := sendsRequest(c, request)
	for _, f := range c.Flows {
		label := f.Path
		if label == "" {
			label = f.Name
		}
		var walk func(list []model.Node)
		walk = func(list []model.Node) {
			for i, from := range list {
				if sends(from) {
					src := RouteSource{Flow: f.ID, FlowLabel: label, From: RouteStep{ID: from.ID, Name: stepName(from)}, Targets: []RouteStep{}}
					for _, o := range from.Request.Outcomes {
						src.Own = append(src.Own, o.Name)
					}
					for _, to := range list[i+1:] {
						src.Targets = append(src.Targets, RouteStep{ID: to.ID, Name: stepName(to)})
					}
					out = append(out, src)
				}
				for _, children := range from.Children() {
					walk(children)
				}
			}
		}
		walk(f.Nodes)
	}
	return out
}

// Offers says whether an arrow from the step can leave the outcome: a step with outcomes of its own only has arrows
// for those it names.
func (r RouteSource) Offers(outcome string) bool {
	return len(r.Own) == 0 || slices.Contains(r.Own, outcome)
}
