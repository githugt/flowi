// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The reach builder works out the flow that gets to a request: to send it, the request reads values (an id, a token)
// that other requests of the collection extract from their responses, and those requests read values in turn. The
// plan is the ordered list of requests to send, with where each value comes from, and the flow that does it.
//
// A value comes from the first of: an environment variable of that name (nothing to send for it), a request of the
// collection whose chosen version extracts a value of that name, or a flow input the person gives when running. The
// app shows more evidence than this (response schemas, saved responses, link decisions); the command line follows
// the explicit signal, which is the extraction, and says what it could not find.

// maxReachSteps bounds the walk: a collection whose values lead through more requests than this is not a chain a
// person reads, and the bound keeps a graph with many cycles from running long.
const maxReachSteps = 24

// ReachInput is one value a step reads and where it comes from.
type ReachInput struct {
	Name string
	// From is "step <id>" for a value an earlier step extracts, "flow input" for one the run is given, or
	// "environment" for one an environment holds.
	From string
	// Expr is what the flow writes for it ({{nodes.login.token}}, {{inputs.id}}); empty for "environment", where the
	// request already reads it.
	Expr string
}

// ReachStep is one request of the chain.
type ReachStep struct {
	ID      string // the node id in the flow
	Request string // the request's path
	Inputs  []ReachInput
	// Writes says how sending it changes data (see WritesOf), or "" for a read.
	Writes string
}

// ReachPlan is the flow that reaches a request and what it is made of. Nothing is written until Flows.CreateReach.
type ReachPlan struct {
	Collection model.ID
	Goal       string // the path of the request to reach
	Name       string // the flow's path in the collection
	Steps      []ReachStep
	// FlowInputs are the values nothing in the collection makes: the run is asked for them.
	FlowInputs []string
	// Notes say what the walk could not settle (a cycle, more than one request that could make a value, the step limit).
	Notes []string
	Flow  model.Flow
}

// PlanReach works out the chain of requests that reaches goal (a path, id or name) in collection. An unknown request is
// FLW-REQ-001.
func (fa Flows) PlanReach(collection model.ID, goal string) (ReachPlan, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return ReachPlan{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	g, err := requestByRef(c, goal)
	if err != nil {
		return ReachPlan{}, err
	}
	rw := &reachWalk{c: c, env: w.reachEnvNames(c), done: map[string]string{}, visiting: map[string]bool{}, taken: map[string]bool{}}
	rw.visit(g)
	plan := ReachPlan{Collection: collection, Goal: g.Path, Name: freeFlowName(c, "reach-"+lastSegment(g.Path)),
		Steps: rw.steps, FlowInputs: rw.flowInputs, Notes: rw.notes}
	plan.Flow = rw.flow(plan.Name, g)
	return plan, nil
}

// CreateReach writes the planned flow under plan.Name and returns it. A name that is taken is FLW-WRITE-002.
func (fa Flows) CreateReach(plan ReachPlan) (FlowTarget, error) {
	w := fa.w

	t, err := w.Flows().New(plan.Collection, plan.Name)
	if err != nil {
		return FlowTarget{}, err
	}
	if err := w.Flows().Save(t, plan.Flow, SaveOptions{DropComments: true}); err != nil { // the file was created a moment ago: it has no comments
		return FlowTarget{}, err
	}
	return t, nil
}

// requestByRef finds a request of c by path, id or name.
func requestByRef(c model.Collection, ref string) (model.Request, error) {
	match := func(by func(model.Request) string) int {
		return slices.IndexFunc(c.Requests, func(r model.Request) bool { return by(r) == ref })
	}
	for _, by := range []func(model.Request) string{
		func(r model.Request) string { return r.Path },
		func(r model.Request) string { return string(r.ID) },
		func(r model.Request) string { return r.Name },
	} {
		if i := match(by); i >= 0 {
			return c.Requests[i], nil
		}
	}
	return model.Request{}, diagErr(diag.CodeRequestNotFound, map[string]string{"ref": ref})
}

// reachEnvNames are the variable names any environment of the workspace or the collection holds.
func (w *Workspace) reachEnvNames(c model.Collection) map[string]bool {
	out := map[string]bool{}
	for _, e := range append(w.Environments().List(), c.Environments...) {
		for _, v := range e.Vars {
			out[v.Name] = true
		}
	}
	return out
}

type reachWalk struct {
	c          model.Collection
	env        map[string]bool
	steps      []ReachStep
	done       map[string]string // request path -> step id
	visiting   map[string]bool
	taken      map[string]bool // step ids
	flowInputs []string
	notes      []string
}

// reachVersion is the version of r a chain sends: its default, else the last.
func reachVersion(r model.Request) model.RequestVersion {
	if i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.Default }); i >= 0 {
		return r.Versions[i]
	}
	if len(r.Versions) == 0 {
		return model.RequestVersion{}
	}
	return r.Versions[len(r.Versions)-1]
}

// visit adds r and, before it, the requests that make what it reads. It returns r's step id, or "" when r is already
// being worked out (a cycle) or the step limit is reached.
func (rw *reachWalk) visit(r model.Request) string {
	if id, ok := rw.done[r.Path]; ok {
		return id
	}
	if rw.visiting[r.Path] {
		rw.notes = append(rw.notes, "a request that makes a value for "+r.Path+" needs "+r.Path+" itself: that value is asked for instead")
		return ""
	}
	if len(rw.steps) >= maxReachSteps {
		rw.notes = append(rw.notes, fmt.Sprintf("stopped at %d steps: the rest of the chain is asked for as flow inputs", maxReachSteps))
		return ""
	}
	rw.visiting[r.Path] = true
	defer delete(rw.visiting, r.Path)
	v := reachVersion(r)
	inputs := slices.SortedFunc(slices.Values(analysis.RequestInputs(r.File, v)), func(a, b analysis.RequestInput) int { return cmp.Compare(a.Name, b.Name) })
	var in []ReachInput
	seen := map[string]bool{}
	for _, ri := range inputs {
		if seen[ri.Name] {
			continue
		}
		seen[ri.Name] = true
		if input, ok := rw.source(r, ri); ok {
			in = append(in, input)
		}
	}
	id := reachID(r.Path, rw.taken)
	rw.taken[id] = true
	rw.done[r.Path] = id
	rw.steps = append(rw.steps, ReachStep{ID: id, Request: r.Path, Inputs: in, Writes: reachWrites(r, v)})
	return id
}

// source says where the value ri that r reads comes from. ok is false for a bare name an environment gives: the
// request already reads it there and the flow says nothing.
func (rw *reachWalk) source(r model.Request, ri analysis.RequestInput) (ReachInput, bool) {
	if ri.Expr == ri.Name && rw.env[ri.Name] {
		return ReachInput{}, false
	}
	if p, ok := rw.provider(r, ri.Name); ok {
		if id := rw.visit(p); id != "" {
			return ReachInput{Name: ri.Name, From: "step " + id, Expr: "{{nodes." + id + "." + ri.Name + "}}"}, true
		}
	}
	if !slices.Contains(rw.flowInputs, ri.Name) {
		rw.flowInputs = append(rw.flowInputs, ri.Name)
	}
	return ReachInput{Name: ri.Name, From: "flow input", Expr: "{{inputs." + ri.Name + "}}"}, true
}

// provider is the request, other than r, whose chosen version extracts name. With several, the first by path is taken
// and the others are named in a note.
func (rw *reachWalk) provider(r model.Request, name string) (model.Request, bool) {
	var found []model.Request
	for _, q := range rw.c.Requests {
		if q.Path != r.Path && slices.ContainsFunc(reachVersion(q).Extract, func(e model.Extraction) bool { return e.Name == name }) {
			found = append(found, q)
		}
	}
	if len(found) == 0 {
		return model.Request{}, false
	}
	slices.SortFunc(found, func(a, b model.Request) int { return cmp.Compare(a.Path, b.Path) })
	if len(found) > 1 {
		others := make([]string, 0, len(found)-1)
		for _, q := range found[1:] {
			others = append(others, q.Path)
		}
		rw.notes = append(rw.notes, fmt.Sprintf("%q is extracted by %s as well as %s: %s was used", name, strings.Join(others, ", "), found[0].Path, found[0].Path))
	}
	return found[0], true
}

// flow is the flow the plan stands for: a request step each, in order, with the values it takes from earlier steps and
// from the flow's inputs as `with` entries.
func (rw *reachWalk) flow(name string, goal model.Request) model.Flow {
	f := model.Flow{Meta: model.Meta{Name: name, Description: "Reaches " + goal.Path + ": " + stepIDs(rw.steps) + ". Built by Flowi from the values the requests extract."}}
	for _, in := range rw.flowInputs {
		f.Inputs = append(f.Inputs, model.Input{Name: in})
	}
	for _, s := range rw.steps {
		r, _ := requestByRef(rw.c, s.Request)
		call := &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}}
		for _, in := range s.Inputs {
			call.With = append(call.With, model.KeyValue{Key: in.Name, Value: in.Expr})
		}
		f.Nodes = append(f.Nodes, model.Node{ID: s.ID, Type: "request", Request: call})
	}
	return f
}

func stepIDs(steps []ReachStep) string {
	ids := make([]string, len(steps))
	for i, s := range steps {
		ids[i] = s.ID
	}
	return strings.Join(ids, " → ")
}

func lastSegment(path string) string { return path[strings.LastIndex(path, "/")+1:] }

// freeFlowName is base, or base-2, base-3… when a flow of c has that path already.
func freeFlowName(c model.Collection, base string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(c.Flows, func(f model.Flow) bool { return f.Path == n })
	}
	if !taken(base) {
		return base
	}
	for n := 2; ; n++ {
		if name := fmt.Sprintf("%s-%d", base, n); !taken(name) {
			return name
		}
	}
}

// reachID is a node id for the request at path: its last segment with anything but letters, digits and _ turned into
// _, made unique among taken.
func reachID(path string, taken map[string]bool) string {
	var b strings.Builder
	for _, r := range lastSegment(path) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := strings.Trim(b.String(), "_")
	if id == "" || unicode.IsDigit(rune(id[0])) {
		id = "step_" + id
	}
	base := id
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	return id
}

// reachWrites is WritesOf with one refinement: a POST to a request that signs in (login, token, auth…) does not count as
// a write of data. Nearly every chain starts with a login, and warning that it changes data taught people to ignore the
// warning that matters. The question before a run in a protected environment still lists it (WritesOf is untouched).
func reachWrites(r model.Request, v model.RequestVersion) string {
	what, writes := WritesOf(v)
	if !writes {
		return ""
	}
	if v.Family() == model.FamilyHTTP && strings.EqualFold(v.Method, "POST") && (isSignInName(r.Name) || isSignInName(lastSegment(r.Path))) {
		return ""
	}
	return what
}

// isSignInName says a name means signing in: compared with only letters and digits kept and lower-cased, so "Sign in"
// and "sign-in" are one. The whole name must match, so "login-history" and "signup" do not.
func isSignInName(name string) bool {
	var b strings.Builder
	for _, c := range strings.ToLower(name) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			b.WriteRune(c)
		}
	}
	return slices.Contains([]string{"login", "logon", "signin", "authenticate", "authorize", "auth", "token", "oauth", "oauth2", "refreshtoken", "accesstoken"}, b.String())
}
