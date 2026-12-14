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
	for _, f := range c.Flows {
		out = append(out, routesInList(flowLabel(f), f.Nodes, sends)...)
	}
	return out
}

// flowLabel is the flow's path, or its name when it has none.
func flowLabel(f model.Flow) string {
	if f.Path == "" {
		return f.Name
	}
	return f.Path
}

// routesInList lists the arrows leaving the steps of list that send the request, and then those of the steps nested
// inside them.
func routesInList(flow string, list []model.Node, sends func(model.Node) bool) []OutcomeRoute {
	var out []OutcomeRoute
	for i, from := range list {
		if sends(from) {
			out = append(out, routesFrom(flow, list, i)...)
		}
		for _, children := range from.Children() {
			out = append(out, routesInList(flow, children, sends)...)
		}
	}
	return out
}

// routesFrom lists the arrows from list[i] to the other steps of the list, for the outcomes the step gives.
func routesFrom(flow string, list []model.Node, i int) []OutcomeRoute {
	from := list[i]
	var out []OutcomeRoute
	for j, to := range list {
		if j == i {
			continue
		}
		for _, outcome := range outcomesLeadingTo(from, to, j == i+1) {
			if givesOutcome(from, outcome) {
				out = append(out, OutcomeRoute{Outcome: outcome, Flow: flow, From: stepName(from), To: stepName(to)})
			}
		}
	}
	return out
}

// givesOutcome says whether the step can end with the outcome: a step with outcomes of its own only has those.
func givesOutcome(from model.Node, outcome string) bool {
	own := from.Request.Outcomes
	return len(own) == 0 || slices.ContainsFunc(own, func(o model.Outcome) bool { return o.Name == outcome })
}

// outcomesLeadingTo names the outcomes of from after which the step to runs. next says to is the step right after
// from in the list.
func outcomesLeadingTo(from, to model.Node, next bool) []string {
	var out []string
	needs, after := slices.Contains(to.Needs, from.ID), slices.Contains(to.AfterFailureOf, from.ID)
	if needs {
		out = append(out, model.OutcomeSuccess)
	}
	if after {
		out = append(out, model.OutcomeFailure)
	}
	if !needs && !after && next && hasNoArrow(to) {
		out = append(out, model.OutcomeSuccess) // a step with no arrow of its own follows the one before it
	}
	for _, entry := range to.AfterOutcome {
		if step, name, ok := strings.Cut(entry, ":"); ok && step == from.ID {
			out = append(out, name)
		}
	}
	return out
}

// hasNoArrow says whether a step waits for nothing and was not set apart, so it follows the step before it.
func hasNoArrow(n model.Node) bool {
	return len(n.Needs) == 0 && len(n.AfterFailureOf) == 0 && len(n.AfterOutcome) == 0 && !n.Unlinked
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
		label := flowLabel(f)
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
