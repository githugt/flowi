// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// The runner: "Run…" on a collection, a folder, a request or a flow. It holds what to run and in which order, and what a
// failure does, and builds from them the flow that runs. Nothing here sends or writes: the bridge runs the flow it
// builds and keeps it as a flow on request. The order is always the person's own; the order the requests are listed in
// is only where it starts.

// What the runner was opened from.
const (
	RunCollection = "collection"
	RunFolder     = "folder"
	RunRequest    = "request"
	RunFlow       = "flow"
	RunGroup      = "group" // requests picked one by one (a group of tabs), from any collections
)

// What a failed step does.
const (
	RunStops       = "stop"   // the run stops
	RunSkipsFolder = "folder" // the rest of the folder is left out, and the next folder runs
	RunGoesOn      = "go"     // the run goes on with the next step
)

// Limits of the settings, so a typo cannot start a billion iterations or wait an hour.
const (
	maxRunIterations = 999
	maxRunRetries    = 5
	maxRunSeconds    = 3600
	maxRunWaitMillis = 60000
	retryWait        = 500 * time.Millisecond
)

// RunnerStep is one line of the list: a request to send, or (for a flow) a step of the flow.
type RunnerStep struct {
	// ID is the request's path, or the flow step's id: it names the line in every call.
	ID      string
	Name    string
	Verb    string   // GET, POST…; the step's type for a flow step that is not a request
	Group   string   // the folder it comes from, or the flow's group; "" for none
	Request model.ID // the request it sends; "" for a flow step that sends none
	Node    string   // its id in the flow that runs
	// Collection is the collection the request is in, and Path its path there, for a run of requests picked from several
	// collections (RunGroup), where ID is the request's id. Empty for every other run, whose steps are all of one collection.
	Collection model.ID
	Path       string
	On         bool
	// Sets and Reads are the values it keeps for later steps and the ones it needs that nothing in its own file gives,
	// by name: what the order check works from.
	Sets  []string
	Reads []string
}

// RunnerWarning says that a step needs a value that is not set before it.
type RunnerWarning struct {
	Step   string // the step that reads the value
	Value  string
	Setter string // the step that sets it
	// Later is true when the setter is in the run but after the step; false when it is not ticked.
	Later bool
}

// Runner is the choice of what to run. It is plain data: the bridge keeps one while the window is open.
type Runner struct {
	scope string
	title string
	c     model.Collection
	flow  *model.Flow // RunFlow: the flow as saved
	steps []RunnerStep
	first []RunnerStep // the list as it was opened, for Reset
	// loadedFail is what the flow itself does on a failure, so a run leaves its own choice alone until it is changed.
	loadedFail string

	Fail       string
	Retries    int
	Iterations int
	Timeout    int // seconds a request may take; 0 leaves it to the requests
	Wait       int // milliseconds to wait between steps
}

// NewRunner lists what a run from scope would run. ref is the folder's path (RunFolder), the request's id (RunRequest)
// or the flow's id (RunFlow); the collection's own run takes none.
func NewRunner(c model.Collection, scope, ref string) (*Runner, error) {
	r := &Runner{scope: scope, c: c, Fail: RunStops, Iterations: 1}
	name := c.Manifest.Name
	switch scope {
	case RunCollection:
		r.title = name
		r.steps = requestSteps(c.Requests, "")
	case RunFolder:
		prefix := strings.Trim(ref, "/") + "/"
		var in []model.Request
		for _, q := range c.Requests {
			if strings.HasPrefix(q.Path, prefix) {
				in = append(in, q)
			}
		}
		r.title = name + " › " + strings.ReplaceAll(strings.Trim(ref, "/"), "/", " › ")
		r.steps = requestSteps(in, strings.Trim(ref, "/"))
	case RunRequest:
		i := slices.IndexFunc(c.Requests, func(q model.Request) bool { return string(q.ID) == ref })
		if i < 0 {
			return nil, fmt.Errorf("the request %q is not in %s", ref, name)
		}
		r.title = name + " › " + strings.ReplaceAll(c.Requests[i].Path, "/", " › ")
		r.steps = requestSteps(c.Requests[i:i+1], path0(c.Requests[i].Path))
	case RunFlow:
		i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return string(f.ID) == ref })
		if i < 0 {
			return nil, fmt.Errorf("the flow %q is not in %s", ref, name)
		}
		f := c.Flows[i]
		r.flow = &f
		r.title = name + " › Flows › " + f.Path
		r.steps = flowSteps(c, f)
		r.loadedFail = failOf(f)
		r.Fail = r.loadedFail
	default:
		return nil, fmt.Errorf("cannot run from %q", scope)
	}
	r.assignNodes()
	r.first = slices.Clone(r.steps)
	return r, nil
}

// GroupRequest is a request picked for a run of RunGroup, with the collection it is in.
type GroupRequest struct {
	Collection model.Collection
	Request    model.Request
}

// NewGroupRunner lists a run of the requests in list, in that order, from whatever collections they are in. The first
// one's collection is the one the run is made in (its settings, and where a kept flow is written); the others are reached
// by id (Reach). title says where the run is from: "Orders" for a group of tabs of that name.
func NewGroupRunner(title string, list []GroupRequest) (*Runner, error) {
	if len(list) == 0 {
		return nil, errors.New("there is no request to run")
	}
	r := &Runner{scope: RunGroup, c: list[0].Collection, title: title, Fail: RunStops, Iterations: 1}
	several := slices.ContainsFunc(list, func(g GroupRequest) bool { return g.Collection.Manifest.ID != list[0].Collection.Manifest.ID })
	seen := map[model.ID]bool{}
	for _, g := range list {
		if seen[g.Request.ID] {
			continue // a request twice in the list would be one line with two results
		}
		seen[g.Request.ID] = true
		group := dirOf(g.Request.Path)
		if several {
			group = g.Collection.Manifest.Name
		}
		s := requestStep(g.Request, group)
		s.ID, s.Path, s.Collection = string(g.Request.ID), g.Request.Path, g.Collection.Manifest.ID
		r.steps = append(r.steps, s)
	}
	r.assignNodes()
	r.first = slices.Clone(r.steps)
	return r, nil
}

// Reach is the collections, other than the one the run is made in, whose requests the ticked steps send: what the run
// has to be allowed to name (flowi.RunOptions.Reach).
func (r *Runner) Reach() []model.ID {
	var out []model.ID
	for _, s := range r.steps {
		if s.On && s.Collection != "" && s.Collection != r.c.Manifest.ID && !slices.Contains(out, s.Collection) {
			out = append(out, s.Collection)
		}
	}
	return out
}

// CollectionDraft is the steps a run sends of one collection, as a flow of that collection.
type CollectionDraft struct {
	Collection model.ID
	Flow       model.Flow
}

// WriteDrafts is the ticked steps of a run of picked requests, one flow for each collection they are of, in the order the
// collections first come, each step naming its request as that collection's own flow would. A question about what the
// steps change is asked a collection at a time with them. nil for any other run.
func (r *Runner) WriteDrafts() []CollectionDraft {
	if r.scope != RunGroup {
		return nil
	}
	var out []CollectionDraft
	for _, s := range r.steps {
		if !s.On {
			continue
		}
		i := slices.IndexFunc(out, func(d CollectionDraft) bool { return d.Collection == s.Collection })
		if i < 0 {
			out = append(out, CollectionDraft{Collection: s.Collection, Flow: model.Flow{Meta: model.Meta{Name: "run"}}})
			i = len(out) - 1
		}
		out[i].Flow.Nodes = append(out[i].Flow.Nodes, model.Node{ID: s.Node, Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: s.Request, Path: cmp.Or(s.Path, s.ID)}}})
	}
	return out
}

// path0 is the folder of a request path: "orders/create" is "orders", "health" is "".
func path0(p string) string {
	dir, _, ok := strings.Cut(p, "/")
	if !ok {
		return ""
	}
	return dir
}

func dirOf(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[:i]
}

// requestSteps lists the requests in the order the tree shows them: in a folder, its own folders first, then its requests,
// each by name. root is the folder the list is for; a request's group is its folder below it.
func requestSteps(list []model.Request, root string) []RunnerStep {
	list = slices.Clone(list)
	slices.SortStableFunc(list, func(a, b model.Request) int { return treeOrder(a.Path, b.Path) })
	steps := make([]RunnerStep, 0, len(list))
	for _, q := range list {
		group := strings.TrimPrefix(strings.TrimPrefix(dirOf(q.Path), root), "/")
		if root == "" {
			group = dirOf(q.Path)
		}
		steps = append(steps, requestStep(q, group))
	}
	return steps
}

// treeOrder compares two request paths as the sidebar lists them: folders before the requests beside them.
func treeOrder(a, b string) int {
	as, bs := strings.Split(a, "/"), strings.Split(b, "/")
	for i := 0; i < len(as) && i < len(bs); i++ {
		if as[i] == bs[i] {
			continue
		}
		aFolder, bFolder := i < len(as)-1, i < len(bs)-1
		if aFolder != bFolder {
			if aFolder {
				return -1
			}
			return 1
		}
		return cmp.Compare(as[i], bs[i])
	}
	return cmp.Compare(len(as), len(bs))
}

func requestStep(q model.Request, group string) RunnerStep {
	name := cmp.Or(q.Name, q.Path[strings.LastIndex(q.Path, "/")+1:])
	s := RunnerStep{ID: q.Path, Name: name, Verb: verbOf(q), Group: group, Request: q.ID, On: true}
	if len(q.Versions) == 0 {
		return s
	}
	v := q.Versions[defaultIndex(q)]
	for _, x := range v.Extract {
		if x.Keep == model.KeepCollection || x.Keep == model.KeepGlobal {
			s.Sets = append(s.Sets, x.Name)
		}
	}
	for _, in := range analysis.RequestInputs(q.File, v) {
		if in.Expr == "with."+in.Name {
			continue // a flow gives these; a plain run has no flow to give them
		}
		s.Reads = append(s.Reads, in.Name)
	}
	// What the request fills in by itself is not something another step has to set.
	own := map[string]bool{}
	for _, kv := range v.Variables {
		own[kv.Key] = true
	}
	for _, x := range v.Extract {
		own[x.Name] = true
	}
	s.Reads = slices.DeleteFunc(s.Reads, func(n string) bool { return own[n] })
	return s
}

// flowSteps lists a flow's own steps: a request step by its request's name, any other by its type.
func flowSteps(c model.Collection, f model.Flow) []RunnerStep {
	steps := make([]RunnerStep, 0, len(f.Nodes))
	for _, n := range f.Nodes {
		s := RunnerStep{ID: n.ID, Name: cmp.Or(n.Name, n.ID), Verb: string(n.Type), Group: n.Group, Node: n.ID, On: !n.Skipped}
		if n.Request != nil {
			ref := n.Request.Request
			if i := slices.IndexFunc(c.Requests, func(q model.Request) bool {
				return (ref.ID != "" && q.ID == ref.ID) || (ref.Path != "" && q.Path == ref.Path)
			}); i >= 0 {
				q := c.Requests[i]
				s.Verb, s.Request = verbOf(q), q.ID
				if n.Name == "" {
					s.Name = cmp.Or(q.Name, q.Path)
				}
			}
		}
		steps = append(steps, s)
	}
	return steps
}

// failOf is what the flow does when a step fails, as far as the three choices can say it.
func failOf(f model.Flow) string {
	if len(f.Nodes) > 0 && !slices.ContainsFunc(f.Nodes, func(n model.Node) bool { return n.OnError != "continue" }) {
		return RunGoesOn
	}
	return RunStops
}

// assignNodes gives every request line its id in the flow that runs: its last name made safe to read in a template, and
// a number when another line has it already. A line keeps the id for as long as the runner lives, so a result stays on
// its line however the list is changed.
func (r *Runner) assignNodes() {
	taken := map[string]bool{}
	for i := range r.steps {
		if r.steps[i].Node == "" {
			continue
		}
		taken[r.steps[i].Node] = true
	}
	for i := range r.steps {
		if r.steps[i].Node != "" {
			continue
		}
		id := stepNodeID(cmp.Or(r.steps[i].Path, r.steps[i].ID), taken)
		taken[id] = true
		r.steps[i].Node = id
	}
}

// stepNodeID is a flow step id out of a request path: its last part, with every character a template cannot read in a
// name turned into an underscore, and a number after it when taken has it.
func stepNodeID(path string, taken map[string]bool) string {
	base := path[strings.LastIndex(path, "/")+1:]
	var b strings.Builder
	for _, c := range base {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteByte('_')
		}
	}
	id := strings.Trim(b.String(), "_")
	if id == "" || unicode.IsDigit(rune(id[0])) {
		id = "step_" + id
	}
	if !taken[id] {
		return id
	}
	for n := 2; ; n++ {
		if next := id + "_" + strconv.Itoa(n); !taken[next] {
			return next
		}
	}
}

// VerbOfRequest is the verb a request is listed with: GET, POST, GQL, gRPC…
func VerbOfRequest(r model.Request) string { return verbOf(r) }

// Scope is what the runner was opened from.
func (r *Runner) Scope() string { return r.scope }

// Title says where the run is from: "Shop › orders".
func (r *Runner) Title() string { return r.title }

// Collection is the collection it runs in.
func (r *Runner) Collection() model.Collection { return r.c }

// FlowID is the flow a flow run started from, "" for any other.
func (r *Runner) FlowID() model.ID {
	if r.flow == nil {
		return ""
	}
	return r.flow.ID
}

// Steps is the list in the order it runs.
func (r *Runner) Steps() []RunnerStep { return slices.Clone(r.steps) }

// Ticked is how many steps will run.
func (r *Runner) Ticked() int {
	n := 0
	for _, s := range r.steps {
		if s.On {
			n++
		}
	}
	return n
}

// CanMove says whether a step can be moved. A flow's steps follow its arrows, so only a flow that runs one after the
// other can be put in another order.
func (r *Runner) CanMove() bool {
	if r.flow == nil {
		return true
	}
	return !slices.ContainsFunc(r.flow.Nodes, func(n model.Node) bool {
		return len(n.Needs) > 0 || len(n.AfterFailureOf) > 0 || len(n.AfterOutcome) > 0 || n.Unlinked || n.When != "" || n.Concurrent || n.Attach != ""
	})
}

func (r *Runner) index(id string) int {
	return slices.IndexFunc(r.steps, func(s RunnerStep) bool { return s.ID == id })
}

// Toggle ticks a step or takes the tick off.
func (r *Runner) Toggle(id string) {
	if i := r.index(id); i >= 0 {
		r.steps[i].On = !r.steps[i].On
	}
}

// ToggleGroup ticks every step of the group the step id is first in, or takes every tick off when all were ticked.
func (r *Runner) ToggleGroup(first string) {
	i := r.index(first)
	if i < 0 {
		return
	}
	lo, hi := r.groupAt(i)
	all := true
	for _, s := range r.steps[lo:hi] {
		all = all && s.On
	}
	for j := lo; j < hi; j++ {
		r.steps[j].On = !all
	}
}

// groupAt is the run of steps next to each other with the group of step i: lo up to hi.
func (r *Runner) groupAt(i int) (lo, hi int) {
	lo, hi = i, i+1
	for lo > 0 && r.steps[lo-1].Group == r.steps[i].Group {
		lo--
	}
	for hi < len(r.steps) && r.steps[hi].Group == r.steps[i].Group {
		hi++
	}
	return lo, hi
}

// Move puts step id next to target: before it when it was below, after it when it was above, which is where it lands when
// it is dragged there. A flow that cannot be put in another order is left as it is.
func (r *Runner) Move(id, target string) {
	from, to := r.index(id), r.index(target)
	if from < 0 || to < 0 || from == to || !r.CanMove() {
		return
	}
	s := r.steps[from]
	r.steps = slices.Delete(r.steps, from, from+1)
	at := r.index(target) // where the target is now that the step has left
	if from < to {
		at++ // dragged down: it lands after the target
	}
	r.steps = slices.Insert(r.steps, at, s)
}

// Shift moves step id one place up (-1) or down (+1); it stays put at the ends.
func (r *Runner) Shift(id string, by int) {
	from := r.index(id)
	to := from + by
	if from < 0 || to < 0 || to >= len(r.steps) || !r.CanMove() {
		return
	}
	r.steps[from], r.steps[to] = r.steps[to], r.steps[from]
}

// Reset puts the list back as it was opened: the same steps, in the same order, ticked as they were.
func (r *Runner) Reset() {
	r.steps = slices.Clone(r.first)
}

// Has says whether the list holds the step.
func (r *Runner) Has(id string) bool { return r.index(id) >= 0 }

// Warnings lists the steps that read a value some other step sets, when it is not set before them: later in the run, or
// by a step that is not ticked. A value the environment, the request itself or nothing in the list gives is not a
// warning: the order has no say in it.
func (r *Runner) Warnings() []RunnerWarning {
	if r.flow != nil {
		return nil
	}
	env := map[string]bool{}
	for _, e := range r.c.Environments {
		for _, v := range e.Vars {
			if !v.Secret {
				env[v.Name] = true
			}
		}
	}
	var out []RunnerWarning
	have := map[string]bool{}
	for _, s := range r.steps {
		if !s.On {
			continue
		}
		for _, name := range s.Reads {
			if have[name] || env[name] {
				continue
			}
			if w, ok := r.settersOf(s, name); ok {
				out = append(out, w)
			}
		}
		for _, name := range s.Sets {
			have[name] = true
		}
	}
	return out
}

// settersOf finds the step that sets name for step s: one ticked after s first, else one that is not ticked.
func (r *Runner) settersOf(s RunnerStep, name string) (RunnerWarning, bool) {
	at := r.index(s.ID)
	var off string
	for i, o := range r.steps {
		if i == at || !slices.Contains(o.Sets, name) {
			continue
		}
		if o.On {
			return RunnerWarning{Step: s.ID, Value: name, Setter: o.ID, Later: true}, true
		}
		if off == "" {
			off = o.ID
		}
	}
	if off != "" {
		return RunnerWarning{Step: s.ID, Value: name, Setter: off}, true
	}
	return RunnerWarning{}, false
}

// Fix puts the warning's setter right before the step that needs it and ticks it.
func (r *Runner) Fix(w RunnerWarning) {
	from, to := r.index(w.Setter), r.index(w.Step)
	if from < 0 || to < 0 {
		return
	}
	s := r.steps[from]
	s.On = true
	r.steps = slices.Delete(r.steps, from, from+1)
	if from < to {
		to--
	}
	r.steps = slices.Insert(r.steps, to, s)
}

// UseRequests makes the requests at paths part of the run, in that order and ticked, right before the last of them when it
// is already in the list, else at the end. A request the list does not have yet is added from the collection.
func (r *Runner) UseRequests(paths []string) {
	if r.flow != nil || len(paths) == 0 {
		return
	}
	var add []RunnerStep
	for _, p := range paths {
		var s RunnerStep
		if i := r.index(p); i >= 0 {
			s = r.steps[i]
		} else if j := slices.IndexFunc(r.c.Requests, func(q model.Request) bool { return q.Path == p }); j >= 0 {
			s = requestStep(r.c.Requests[j], dirOf(p))
		} else {
			continue
		}
		s.On = true
		add = append(add, s)
	}
	if len(add) == 0 {
		return
	}
	last := add[len(add)-1].ID
	r.steps = slices.DeleteFunc(r.steps, func(s RunnerStep) bool {
		return slices.ContainsFunc(add, func(a RunnerStep) bool { return a.ID == s.ID })
	})
	at := slices.IndexFunc(r.steps, func(s RunnerStep) bool { return s.ID == last })
	if at < 0 {
		at = len(r.steps)
	}
	taken := map[string]bool{}
	for _, s := range r.steps {
		taken[s.Node] = true
	}
	for i := range add {
		if add[i].Node == "" {
			add[i].Node = stepNodeID(cmp.Or(add[i].Path, add[i].ID), taken)
		}
		taken[add[i].Node] = true
	}
	r.steps = slices.Insert(r.steps, at, add...)
	if r.scope == RunRequest {
		r.scope = RunCollection
	}
}

// SetFail chooses what a failed step does.
func (r *Runner) SetFail(f string) {
	if slices.Contains([]string{RunStops, RunSkipsFolder, RunGoesOn}, f) {
		r.Fail = f
	}
}

// SetRetries chooses how many more times a failed step is sent.
func (r *Runner) SetRetries(n int) { r.Retries = clampInt(n, 0, maxRunRetries) }

// SetIterations chooses how many times the whole list runs.
func (r *Runner) SetIterations(n int) { r.Iterations = clampInt(n, 1, maxRunIterations) }

// SetTimeout chooses how many seconds a request may take; 0 leaves it to the requests.
func (r *Runner) SetTimeout(seconds int) { r.Timeout = clampInt(seconds, 0, maxRunSeconds) }

// SetWait chooses how many milliseconds to wait between steps.
func (r *Runner) SetWait(ms int) { r.Wait = clampInt(ms, 0, maxRunWaitMillis) }

func clampInt(n, lo, hi int) int { return max(lo, min(hi, n)) }

// ErrNothingToRun is why a run that has no step ticked does not start.
var ErrNothingToRun = errors.New("tick at least one step to run")

// Draft is the flow that runs: the ticked steps in order, each with what a failure does, how many times it is tried again
// and how long it may take; the list is repeated Iterations times unless once is set. A flow that was opened keeps
// its own steps and arrows: a step without a tick is left out of the run, and the flow's own choices are touched only
// where the runner's differ from them. name is the flow's name when it is kept.
func (r *Runner) Draft(name string, once bool) (model.Flow, error) {
	if r.Ticked() == 0 {
		return model.Flow{}, ErrNothingToRun
	}
	var f model.Flow
	if r.flow != nil {
		f = r.draftOfFlow()
	} else {
		f = model.Flow{Meta: model.Meta{Name: name}, Nodes: r.nodes()}
	}
	if f.Name == "" {
		f.Name = name
	}
	if !once && r.Iterations > 1 {
		f.Nodes = []model.Node{{ID: "each_run", Type: "batch", Params: []model.Field{{Key: "times", Value: int64(r.Iterations)}}, Body: f.Nodes}}
	}
	return f, nil
}

// draftOfFlow is the flow with the runner's order and ticks.
func (r *Runner) draftOfFlow() model.Flow {
	f := *r.flow
	byID := map[string]model.Node{}
	for _, n := range f.Nodes {
		byID[n.ID] = n
	}
	f.Nodes = make([]model.Node, 0, len(r.steps))
	for _, s := range r.steps {
		n := byID[s.ID]
		n.Skipped = !s.On
		f.Nodes = append(f.Nodes, n)
	}
	if r.Fail != r.loadedFail {
		r.applyFail(f.Nodes)
	}
	for i := range f.Nodes {
		r.applySettings(&f.Nodes[i])
	}
	return f
}

// nodes are the request steps of the ticked lines, with the delays between them.
func (r *Runner) nodes() []model.Node {
	var nodes []model.Node
	for _, s := range r.steps {
		if !s.On {
			continue
		}
		if r.Wait > 0 && len(nodes) > 0 {
			nodes = append(nodes, model.Node{ID: "wait_" + strconv.Itoa(len(nodes)), Type: "delay", Params: []model.Field{{Key: "duration", Value: (time.Duration(r.Wait) * time.Millisecond).String()}}})
		}
		ref := model.Ref{ID: s.Request, Path: cmp.Or(s.Path, s.ID)}
		if s.Collection != r.c.Manifest.ID {
			ref.Collection = string(s.Collection) // of another collection; empty for the run's own, which a flow names plainly
		}
		nodes = append(nodes, model.Node{ID: s.Node, Type: "request", Group: s.Group, Request: &model.RequestCall{Request: ref}})
	}
	r.applyFail(nodes)
	for i := range nodes {
		r.applySettings(&nodes[i])
	}
	return nodes
}

// applyFail sets what each step does when it fails.
func (r *Runner) applyFail(nodes []model.Node) {
	for i := range nodes {
		if nodes[i].Skipped || nodes[i].Type == "delay" {
			continue
		}
		switch r.Fail {
		case RunGoesOn:
			nodes[i].OnError = "continue"
		case RunSkipsFolder:
			nodes[i].OnError = r.nextGroup(nodes, i)
		default:
			nodes[i].OnError = ""
		}
	}
}

// nextGroup is the on-error of nodes[i] that leaves the rest of its group out: a jump to the first step of the next
// group, or nothing (the run stops) when the group is the last one.
func (r *Runner) nextGroup(nodes []model.Node, i int) string {
	for j := i + 1; j < len(nodes); j++ {
		if nodes[j].Group != nodes[i].Group && !nodes[j].Skipped && nodes[j].Type != "delay" {
			return "goto:" + nodes[j].ID
		}
	}
	return ""
}

// applySettings gives a step that sends something the runner's retries and time limit.
func (r *Runner) applySettings(n *model.Node) {
	if !n.Type.CanRetry() {
		return
	}
	if r.Retries > 0 {
		n.Retries, n.RetryWait = r.Retries, retryWait
	}
	if r.Timeout > 0 {
		n.Timeout = time.Duration(r.Timeout) * time.Second
	}
}

// FlowReach is a flow of the collection that sends a request, to offer it to someone who wants to reach the request.
type FlowReach struct {
	ID    model.ID
	Path  string
	Name  string
	Steps int
}

// FlowsReaching lists the flows of the collection that send the request, a flow that is skip itself left out.
func FlowsReaching(c model.Collection, request model.ID, skip model.ID) []FlowReach {
	var out []FlowReach
	for _, f := range c.Flows {
		if f.ID == skip || !sends(f.Nodes, request) {
			continue
		}
		out = append(out, FlowReach{ID: f.ID, Path: f.Path, Name: cmp.Or(f.Name, f.Path), Steps: len(f.Nodes)})
	}
	slices.SortFunc(out, func(a, b FlowReach) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

func sends(nodes []model.Node, request model.ID) bool {
	for n := range model.Walk(nodes) {
		if n.Request != nil && n.Request.Request.ID == request {
			return true
		}
	}
	return false
}
