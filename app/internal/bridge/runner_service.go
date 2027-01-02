// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// RunnerService backs the Run window: "Run…" on a collection, a folder, a request or a flow. It holds one window's
// choices (the steps and their order, the environment, what a failure does), builds the flow that runs, runs it, and
// keeps it as a flow, a schedule or a command when asked. Nothing about a run is remembered after the window closes:
// the settings that last are the ones a flow holds.
type RunnerService struct {
	app  *App
	sess *runnerSession // on the actor; nil while no window is open

	emitMu   sync.Mutex
	lastEmit time.Time
	trailing *time.Timer // the send owed for what was held back

	going sync.WaitGroup // the runs that have started and not ended
}

func newRunnerService(a *App) *RunnerService { return &RunnerService{app: a} }

const (
	runSetup    = "setup"
	runRunning  = "running"
	runFinished = "finished"

	runHere     = "here"
	runSchedule = "schedule"
	runCLI      = "cli"
	runLoad     = "load"
	runFuzzBody = "fuzz" // a fuzz of the ticked requests

	runnerKey = "runner"
	// runnerEmitEvery is the shortest time between two views sent while a run goes: a long run makes many events.
	runnerEmitEvery = 33 * time.Millisecond
)

// runnerSession is one open window.
type runnerSession struct {
	run    *vm.Runner
	env    string
	method string
	phase  string
	rev    int

	result  *vm.RunnerResult
	started time.Time // of the run that is going or ended last
	runNo   int       // how many runs this window has started: a list kept from an earlier one is not this run's
	// saved are the servers whose answers came from saved responses in the run that ended last.
	saved []string
	offer *RunnerOffer
	// stepper holds the run that is going before each step, nil for one that runs through.
	stepper *stepper
	// env each of result and previous ran in; previous is the run before, to compare with.
	ranEnv, previousEnv string
	previous            *vm.RunnerResult

	kept    *keptFlow
	keptSig string
	name    string // the name box
	sched   RunnerSchedule

	inputs map[string]string // what the person gave the flow's inputs

	writeSig string
	writes   map[string]string // by step id in the flow: how it changes data

	notice, info string
}

// keptFlow is a flow the window made, or the one it was opened from.
type keptFlow struct {
	node string
	path string
	name string
	id   model.ID
	own  bool
}

// Open starts a window for what a row of the tree stands for: a collection, a folder, a request or a flow. mode says where
// the run goes at first ("", "here", "schedule" or "cli"). A window that is open is replaced: closing it again is Close.
// A window with a run going is not replaced: the run would be cancelled by someone who only wanted to look at another.
func (s *RunnerService) Open(row, mode string) (RunWindow, error) {
	var err error
	s.app.actor.Do(func() {
		if s.sess != nil && s.sess.phase == runRunning {
			err = errors.New("a run is going: stop it or wait for it to end")
			return
		}
		err = s.open(row, mode)
	})
	if err != nil {
		return RunWindow{}, err
	}
	return s.render()
}

// OpenGroup starts a window for requests picked one by one, the requests of a group of tabs: rows are the tree rows of
// the tabs in the order they run, and title says where the run is from. They may be of different collections; a row that
// is not a request is left out. mode is as for Open.
func (s *RunnerService) OpenGroup(rows []string, title, mode string) (RunWindow, error) {
	var err error
	s.app.actor.Do(func() {
		if s.sess != nil && s.sess.phase == runRunning {
			err = errors.New("a run is going: stop it or wait for it to end")
			return
		}
		err = s.openGroup(rows, title, mode)
	})
	if err != nil {
		return RunWindow{}, err
	}
	return s.render()
}

func (s *RunnerService) openGroup(rows []string, title, mode string) error {
	ws := s.app.workspace
	var list []vm.GroupRequest
	for _, row := range rows {
		n := ws.Node(row)
		if n.Kind != vm.NodeRequest {
			continue
		}
		c, ok := ws.Collection(n.Collection)
		if !ok {
			continue
		}
		if i := slices.IndexFunc(c.Requests, func(q model.Request) bool { return q.ID == n.Request }); i >= 0 {
			list = append(list, vm.GroupRequest{Collection: c, Request: c.Requests[i]})
		}
	}
	run, err := vm.NewGroupRunner(title, list)
	if err != nil {
		return err
	}
	return s.install(run, list[0].Collection, mode, nil, "")
}

func (s *RunnerService) open(row, mode string) error {
	ws := s.app.workspace
	n := ws.Node(row)
	scope, ref := "", ""
	switch n.Kind {
	case vm.NodeCollection:
		scope = vm.RunCollection
	case vm.NodeFolder:
		if n.Tree == "flows" {
			return errors.New("a folder of flows is not run as a whole: open the flow to run")
		}
		scope, ref = vm.RunFolder, n.Path
	case vm.NodeRequest:
		scope, ref = vm.RunRequest, string(n.Request)
	case vm.NodeFlow:
		scope, ref = vm.RunFlow, string(n.Flow)
	default:
		return errors.New("there is nothing to run from this row")
	}
	c, ok := ws.Collection(n.Collection)
	if !ok {
		return fmt.Errorf("the collection of %q is not loaded", row)
	}
	run, err := vm.NewRunner(c, scope, ref)
	if err != nil {
		return err
	}
	var flow *model.Flow
	if scope == vm.RunFlow {
		i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return f.ID == n.Flow })
		flow = &c.Flows[i]
	}
	return s.install(run, c, mode, flow, row)
}

// install makes run the open window. flow is the flow it was opened from, with its row, or nil. On the actor.
func (s *RunnerService) install(run *vm.Runner, c model.Collection, mode string, flow *model.Flow, row string) error {
	ws := s.app.workspace
	rev := 0
	if s.sess != nil {
		rev = s.sess.rev + 1 // views of the new list must not look older than the last one of the old
	}
	s.stop()
	if mode != runSchedule && mode != runCLI && mode != runLoad {
		mode = runHere
	}
	s.sess = &runnerSession{run: run, rev: rev, env: ws.SelectedEnv(), method: mode, phase: runSetup, sched: defaultSchedule(c.Manifest.Name), inputs: map[string]string{}}
	if flow != nil {
		f := *flow
		s.sess.kept = &keptFlow{node: row, path: f.Path, name: cmp.Or(f.Name, f.Path), id: f.ID, own: true}
		s.sess.sched.Name = vm.ScheduleName(cmp.Or(f.Name, f.Path))
		s.sess.keptSig = s.sess.signature()
	} else {
		s.sess.name = suggestedFlowName(c.Manifest.Name, run.Title())
	}
	return nil
}

func defaultSchedule(collection string) RunnerSchedule {
	return RunnerSchedule{Name: vm.ScheduleName(collection), Every: vm.EveryDay, At: "09:00", Days: []int{1, 2, 3, 4, 5}}
}

// suggestedFlowName is a name for the run when it is kept: the folder or request it came from.
func suggestedFlowName(collection, title string) string {
	rest := strings.TrimPrefix(title, collection)
	rest = strings.TrimPrefix(rest, " › ")
	if rest == "" {
		return collection + " run"
	}
	return strings.ReplaceAll(rest, " › ", " ")
}

// signature says what the list, in order, with the settings that go into a flow, is: two equal signatures run the same.
func (x *runnerSession) signature() string {
	var b strings.Builder
	for _, st := range x.run.Steps() {
		if st.On {
			b.WriteString(st.ID)
			b.WriteByte('|')
		}
	}
	fmt.Fprintf(&b, "%s/%d/%d/%d", x.run.Fail, x.run.Retries, x.run.Timeout, x.run.Wait)
	return b.String()
}

// stop ends a run that is going and forgets the window. On the actor.
func (s *RunnerService) stop() {
	if s.sess != nil {
		s.app.matrices.cancel(runnerKey)
		s.app.matrices.cancel(loadKey)
		s.sess = nil
	}
}

// Close closes the window; a run that is going is cancelled first, because with the window gone nobody could stop it.
func (s *RunnerService) Close() {
	s.app.actor.Do(s.stop)
}

// act changes the open window on the actor and answers with its new view. An action on a window that is not open, or that
// is running, is refused: the run's list must not change under it.
func (s *RunnerService) act(change func(*runnerSession) error) (RunWindow, error) {
	var err error
	s.app.actor.Do(func() {
		switch {
		case s.sess == nil:
			err = errors.New("the Run window is not open")
		case s.sess.phase == runRunning:
			err = errors.New("a run is going: stop it first")
		default:
			s.sess.notice, s.sess.info = "", ""
			err = change(s.sess)
			if err != nil {
				s.sess.notice = vm.ErrorText(err)
				err = nil // the window shows why; the view still comes back
			}
			s.sess.rev++
		}
	})
	if err != nil {
		return RunWindow{}, err
	}
	return s.render()
}

// Toggle ticks a step or takes its tick off.
func (s *RunnerService) Toggle(id string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.Toggle(id); return nil })
}

// ToggleGroup ticks the steps of the group that starts with step first, or takes every tick off when all were ticked.
func (s *RunnerService) ToggleGroup(first string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.ToggleGroup(first); return nil })
}

// Move puts step id where it was dropped, on step target.
func (s *RunnerService) Move(id, target string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.Move(id, target); return nil })
}

// Shift moves a step one place up (-1) or down (1): the keyboard's way to reorder.
func (s *RunnerService) Shift(id string, by int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.Shift(id, by); return nil })
}

// Reset puts the list back as it was when the window opened.
func (s *RunnerService) Reset() (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.Reset(); return nil })
}

// Fix puts right the warning on step: the step that sets the value moves up to it, ticked.
func (s *RunnerService) Fix(step string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error {
		i := slices.IndexFunc(x.run.Warnings(), func(w vm.RunnerWarning) bool { return w.Step == step })
		if i < 0 {
			return nil // already fixed
		}
		x.run.Fix(x.run.Warnings()[i])
		return nil
	})
}

// SetEnv chooses where the run goes. The environment the rest of the window uses is not changed.
func (s *RunnerService) SetEnv(name string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error {
		if !slices.Contains(s.app.workspace.Environments(), name) {
			return fmt.Errorf("there is no environment called %q", name)
		}
		x.env = name
		return nil
	})
}

// SetFail chooses what a failed step does: "stop", "folder" or "go".
func (s *RunnerService) SetFail(what string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.SetFail(what); return nil })
}

// SetRetries chooses how many more times a failed step is sent.
func (s *RunnerService) SetRetries(n int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.SetRetries(n); return nil })
}

// SetIterations chooses how many times the whole list runs.
func (s *RunnerService) SetIterations(n int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.SetIterations(n); return nil })
}

// SetTimeout chooses how many seconds a request may take; 0 leaves it to the requests.
func (s *RunnerService) SetTimeout(seconds int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.SetTimeout(seconds); return nil })
}

// SetWait chooses how many milliseconds pass between two steps.
func (s *RunnerService) SetWait(ms int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.run.SetWait(ms); return nil })
}

// SetMethod chooses where the run goes: "here", "schedule" or "cli".
func (s *RunnerService) SetMethod(method string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error {
		if !slices.Contains([]string{runHere, runSchedule, runCLI, runLoad, runFuzzBody}, method) {
			return fmt.Errorf("a run goes here, on a schedule, to a command line, as a load test or as a fuzz, not %q", method)
		}
		x.method = method
		return nil
	})
}

// SetInput gives one of the flow's inputs a value.
func (s *RunnerService) SetInput(name, value string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.inputs[name] = value; return nil })
}

// SetName is the name the run is kept under.
func (s *RunnerService) SetName(name string) (RunWindow, error) {
	return s.act(func(x *runnerSession) error { x.name = name; return nil })
}

// SetSchedule is what the schedule form holds.
func (s *RunnerService) SetSchedule(name, every, at string, days []int) (RunWindow, error) {
	return s.act(func(x *runnerSession) error {
		x.sched = RunnerSchedule{Name: name, Every: every, At: at, Days: days}
		return nil
	})
}

// Back leaves a result for the settings, as they were.
func (s *RunnerService) Back() (RunWindow, error) {
	var err error
	s.app.actor.Do(func() {
		switch {
		case s.sess == nil:
			err = errors.New("the Run window is not open")
		case s.sess.phase == runRunning:
			err = errors.New("a run is going: stop it first")
		default:
			s.sess.keepForComparison()
			s.sess.phase, s.sess.result, s.sess.offer, s.sess.saved = runSetup, nil, nil, nil
			s.sess.notice, s.sess.info = "", ""
			s.sess.rev++
		}
	})
	if err != nil {
		return RunWindow{}, err
	}
	return s.render()
}

// View is the window as it stands, for a front end that was reloaded while it was open.
func (s *RunnerService) View() (RunWindow, error) { return s.render() }

// render builds the view. How the steps change data is read from the files, so it is asked off the actor, and only when
// the ticked steps are not the ones it was last asked for.
func (s *RunnerService) render() (RunWindow, error) {
	var (
		draft  model.Flow
		coll   model.ID
		sig    string
		cached bool
		open   bool
	)
	s.app.actor.Do(func() {
		x := s.sess
		if open = x != nil; !open {
			return
		}
		coll = x.run.Collection().Manifest.ID
		sig = x.signature()
		if cached = x.writeSig == sig; !cached {
			draft, _ = x.run.Draft("run", true) // refused with nothing ticked: then nothing changes data either
		}
	})
	if !open {
		return RunWindow{}, errors.New("the Run window is not open")
	}
	var writes map[string]string
	if !cached {
		writes = s.writesOf(coll, draft)
	}
	var view RunWindow
	s.app.actor.Do(func() {
		if s.sess == nil {
			open = false
			return
		}
		if !cached {
			s.sess.writeSig, s.sess.writes = sig, writes
		}
		view = s.build()
	})
	if !open {
		return RunWindow{}, errors.New("the Run window is not open")
	}
	return view, nil
}

// writesOf says, by the id of each step, how it changes data. A draft that cannot be read says nothing changes data: a
// protected environment still asks before a run (see Start).
func (s *RunnerService) writesOf(coll model.ID, draft model.Flow) map[string]string {
	out := map[string]string{}
	if len(draft.Nodes) == 0 {
		return out
	}
	list, err := s.app.backend.DraftFlowWrites(coll, draft)
	if err != nil {
		return out
	}
	for _, w := range list {
		out[w.Step] = w.What
	}
	return out
}

// draftWrites lists the steps of draft that change data. A run of picked requests names requests of other collections,
// which a collection can look up only by itself: each collection's part is asked about in that collection, and the answers
// are put together. parts is empty for any other run, which is asked as a whole.
func (s *RunnerService) draftWrites(coll model.ID, draft model.Flow, parts []vm.CollectionDraft) ([]flowi.FlowWrite, error) {
	if len(parts) == 0 {
		return s.app.backend.DraftFlowWrites(coll, draft)
	}
	var all []flowi.FlowWrite
	for _, part := range parts {
		list, err := s.app.backend.DraftFlowWrites(part.Collection, part.Flow)
		if err != nil {
			return nil, err
		}
		all = append(all, list...)
	}
	return all, nil
}

// Writes says, one line each, which ticked steps change data, for the question before a run in a protected environment.
func (s *RunnerService) Writes() ([]string, error) {
	var (
		draft model.Flow
		coll  model.ID
		parts []vm.CollectionDraft
		err   error
	)
	s.app.actor.Do(func() {
		if s.sess == nil {
			err = errors.New("the Run window is not open")
			return
		}
		coll = s.sess.run.Collection().Manifest.ID
		parts = s.sess.run.WriteDrafts()
		draft, err = s.sess.run.Draft("run", true)
	})
	if err != nil {
		return nil, err
	}
	list, err := s.draftWrites(coll, draft, parts)
	if err != nil {
		return nil, err
	}
	return append([]string{}, vm.WriteLines(list)...), nil
}

// build is the view of the session. On the actor.
func (s *RunnerService) build() RunWindow {
	x := s.sess
	c := x.run.Collection()
	steps := x.run.Steps()
	warns := x.run.Warnings()
	warnOf := map[string]RunnerWarningView{}
	nameOf := func(id string) string {
		if i := slices.IndexFunc(steps, func(st vm.RunnerStep) bool { return st.ID == id }); i >= 0 {
			return steps[i].Name
		}
		return id
	}
	view := RunWindow{
		Rev: x.rev, Scope: x.run.Scope(), Title: x.run.Title(), Collection: string(c.Manifest.ID), CollectionName: c.Manifest.Name,
		Phase: x.phase, Method: x.method, Total: len(steps), Ticked: x.run.Ticked(), CanMove: x.run.CanMove(),
		Warnings: []RunnerWarningView{}, Inputs: []RunnerInput{}, Envs: nonNil(s.app.workspace.Environments()),
		Env: x.env, Protected: slices.Contains(s.app.workspace.ProtectedEnvs(), x.env),
		Fail: x.run.Fail, Retries: x.run.Retries, Iterations: x.run.Iterations, Timeout: x.run.Timeout, Wait: x.run.Wait,
		RunNo: x.runNo, Notice: x.notice, Info: x.info, Offer: x.offer, Schedule: x.scheduleView(),
	}
	for _, w := range warns {
		text, fix := "", ""
		if w.Later {
			text = fmt.Sprintf("“%s” reads {{%s}}, which “%s” sets later.", nameOf(w.Step), w.Value, nameOf(w.Setter))
			fix = fmt.Sprintf("Move “%s” up", nameOf(w.Setter))
		} else {
			text = fmt.Sprintf("“%s” reads {{%s}}, which nothing you ticked sets.", nameOf(w.Step), w.Value)
			fix = fmt.Sprintf("Add “%s”", nameOf(w.Setter))
		}
		v := RunnerWarningView{Step: w.Step, Setter: w.Setter, Text: text, Fix: fix}
		view.Warnings = append(view.Warnings, v)
		if _, seen := warnOf[w.Step]; !seen {
			warnOf[w.Step] = v
		}
	}
	pos := 0
	for _, st := range steps {
		if st.On {
			pos++
		}
		row := RunnerRow{ID: st.ID, Node: st.Node, Name: st.Name, Verb: st.Verb, On: st.On, Warn: warnOf[st.ID].Text}
		if st.On {
			row.Pos = pos
			_, row.Write = x.writes[st.Node]
			if row.Write {
				view.Writes++
			}
		}
		if r := x.result; r != nil {
			row.Result = rowResult(r.Steps[st.Node], x.run.Iterations)
		}
		if n := len(view.Groups); n > 0 && view.Groups[n-1].Name == st.Group {
			g := &view.Groups[n-1]
			g.Steps = append(g.Steps, row)
			if st.On {
				g.Ticked++
			}
			continue
		}
		g := RunnerGroup{Name: st.Group, First: st.ID, Steps: []RunnerRow{row}}
		if st.On {
			g.Ticked = 1
		}
		view.Groups = append(view.Groups, g)
	}
	view.Groups = nonNilGroups(view.Groups)
	view.Inputs = x.inputsView(c)
	view.Goal, view.Offers = x.suggestionsAt(steps, warns)
	view.Kept = x.keptView()
	view.Result = x.resultView(steps)
	x.compare(&view, steps)
	view.Stepping = x.phase == runRunning && x.stepper != nil
	view.Held, view.HeldText = x.heldStep(steps)
	view.Summary = x.summary(view)
	view.Action = x.action(view)
	return view
}

func nonNilGroups(g []RunnerGroup) []RunnerGroup {
	if g == nil {
		return []RunnerGroup{}
	}
	return g
}

// rowResult is the step's result as the window shows it; nil before the run reaches it.
func rowResult(r *vm.RunnerStepResult, rounds int) *RunnerRowResult {
	if r == nil || r.State == vm.ResultWaiting {
		return nil
	}
	out := &RunnerRowResult{State: r.State, Millis: r.Millis, Passed: r.Passed, Failed: r.Failed, Problem: r.Problem, Code: r.Code, Calls: len(r.Calls)}
	if r.State == vm.ResultRunning && !r.Since.IsZero() {
		out.Since = r.Since.UnixMilli()
	}
	if r.Lane != "" && rounds > 1 {
		if n, err := strconv.Atoi(strings.Trim(r.Lane, "[]")); err == nil {
			out.Lane = fmt.Sprintf("time %d of %d", n+1, rounds)
		}
	}
	return out
}

// callLabel names a time a step ran: the time round of the list it was in, or the lane of a loop inside it.
func callLabel(lane string, rounds int) string {
	if lane == "" {
		if rounds > 1 {
			return "Time 1"
		}
		return "Once"
	}
	if n, err := strconv.Atoi(strings.Trim(lane, "[]")); err == nil {
		if rounds > 1 {
			return fmt.Sprintf("Time %d of %d", n+1, rounds)
		}
		return fmt.Sprintf("Time %d", n+1)
	}
	return lane
}

func callState(st engine.Status) string {
	switch st {
	case engine.StatusPassed:
		return vm.ResultPassed
	case engine.StatusFailed, engine.StatusError:
		return vm.ResultFailed
	}
	return vm.ResultSkipped
}

func callRowOf(i int, c *vm.RunnerCall, rounds int) RunnerCallRow {
	row := RunnerCallRow{Index: i, Label: callLabel(c.Lane, rounds), State: callState(c.Status), Millis: c.Millis, Problem: c.Problem, Tries: c.Tries, Sent: c.Record != nil}
	if c.Record != nil {
		row.Code = codeOf(c.Record, string(c.Status))
	} else if c.Code != "" {
		row.Code = c.Code
	}
	return row
}

// callsOf is the calls of the step with this id so far, and the number of times the list was asked to run. On the actor.
func (s *RunnerService) callsOf(id string) ([]*vm.RunnerCall, int, error) {
	x := s.sess
	if x == nil {
		return nil, 0, errors.New("the Run window is not open")
	}
	i := slices.IndexFunc(x.run.Steps(), func(st vm.RunnerStep) bool { return st.ID == id })
	if i < 0 {
		return nil, 0, errors.New("there is no such step")
	}
	if x.result == nil {
		return nil, x.run.Iterations, nil
	}
	r := x.result.Steps[x.run.Steps()[i].Node]
	if r == nil {
		return nil, x.run.Iterations, nil
	}
	return r.Calls, x.run.Iterations, nil
}

// Sequence is the calls of the run from the from-th on, in the order they ended: what happened, in sequence, step after step
// and time round after time round. The window asks for what it has not got yet, so a long run is not sent over and over.
func (s *RunnerService) Sequence(from int) (RunnerSequence, error) {
	var (
		out RunnerSequence
		err error
	)
	s.app.actor.Do(func() {
		x := s.sess
		if x == nil {
			err = errors.New("the Run window is not open")
			return
		}
		out = RunnerSequence{Run: x.runNo, Rows: []RunnerSeqRow{}}
		if x.result == nil {
			return
		}
		out.Total = len(x.result.Order)
		steps := x.run.Steps()
		for i := max(from, 0); i < len(x.result.Order); i++ {
			at := x.result.Order[i]
			j := slices.IndexFunc(steps, func(st vm.RunnerStep) bool { return st.Node == at.Node })
			if j < 0 {
				continue
			}
			c := x.result.Steps[at.Node].Calls[at.Index]
			row := callRowOf(at.Index, c, x.run.Iterations)
			round := ""
			if x.run.Iterations > 1 {
				round = row.Label
			}
			out.Rows = append(out.Rows, RunnerSeqRow{Seq: i, Step: steps[j].ID, Name: steps[j].Name, Verb: steps[j].Verb, Round: round, RunnerCallRow: row})
		}
	})
	return out, err
}

// Call is one time the step ran, with what it sent and what came back.
func (s *RunnerService) Call(id string, index int) (RunnerCallView, error) {
	var (
		calls  []*vm.RunnerCall
		rounds int
		err    error
	)
	s.app.actor.Do(func() { calls, rounds, err = s.callsOf(id) })
	if err != nil {
		return RunnerCallView{}, err
	}
	if index < 0 || index >= len(calls) {
		return RunnerCallView{}, errors.New("the step did not run that many times")
	}
	c := calls[index]
	v := RunnerCallView{Row: callRowOf(index, c, rounds), Reason: c.Reason}
	if c.Record == nil {
		if c.Status == engine.StatusPassed || c.Status == engine.StatusFailed || c.Status == engine.StatusError {
			v.Note = "This time sent nothing, or the run was too long to keep what it sent."
		}
		return v, nil
	}
	ex := vm.Exchange{Title: v.Row.Label, Result: engine.SendResult{Status: c.Status, Record: c.Record, Diags: c.Diags, Checks: c.Checks}}
	v.Response = responseOf(ex, vm.ViewJSON)
	return v, nil
}

// inputsView lists the flow's inputs, for a run of a flow that asks for some.
func (x *runnerSession) inputsView(c model.Collection) []RunnerInput {
	out := []RunnerInput{}
	if x.run.FlowID() == "" {
		return out
	}
	i := slices.IndexFunc(c.Flows, func(f model.Flow) bool { return f.ID == x.run.FlowID() })
	if i < 0 {
		return out
	}
	for _, in := range c.Flows[i].Inputs {
		out = append(out, RunnerInput{Name: in.Name, Value: x.inputs[in.Name], Required: in.Default == ""})
	}
	return out
}

// suggestionsAt is the request Suggestions starts from, and what it would offer: the warnings and the flows that already
// reach it. The steps the chain builder would add are worked out when the panel is open.
func (x *runnerSession) suggestionsAt(steps []vm.RunnerStep, warns []vm.RunnerWarning) (goal string, offers int) {
	switch {
	case x.run.Scope() == vm.RunRequest && len(steps) > 0:
		goal = steps[0].ID
	case len(warns) > 0:
		goal = warns[0].Step
	}
	if i := slices.IndexFunc(steps, func(st vm.RunnerStep) bool { return st.ID == goal }); i >= 0 {
		offers = len(vm.FlowsReaching(x.run.Collection(), steps[i].Request, x.run.FlowID()))
	}
	return goal, offers + len(warns)
}

// keptView says whether the run is kept as a flow.
func (x *runnerSession) keptView() RunnerKept {
	k := RunnerKept{Name: x.name}
	if x.kept != nil {
		k = RunnerKept{Saved: true, Name: x.kept.name, Path: x.kept.path, Node: x.kept.node, Own: x.kept.own, Dirty: x.keptSig != x.signature()}
	}
	return k
}

// scheduleView is the schedule form with its cron worked out.
func (x *runnerSession) scheduleView() RunnerSchedule {
	v := x.sched
	if v.Days == nil {
		v.Days = []int{}
	}
	cron, err := vm.RunnerCron(v.Every, v.At, v.Days)
	if err != nil {
		v.Error = err.Error()
		return v
	}
	v.Cron, v.Words = cron, vm.DescribeCron(cron)
	return v
}

// resultView counts the steps by how they ended.
func (x *runnerSession) resultView(steps []vm.RunnerStep) *RunnerResultView {
	r := x.result
	if r == nil {
		return nil
	}
	v := &RunnerResultView{Status: r.Status, Millis: r.Duration.Milliseconds(), Problem: r.Problem, Saved: nonNil(x.saved), Rounds: x.run.Iterations}
	if x.phase == runRunning {
		v.Since = x.started.UnixMilli()
	}
	first := ""
	for _, st := range steps {
		if !st.On {
			continue
		}
		v.Total++
		res := r.Steps[st.Node]
		if res == nil {
			continue
		}
		switch res.State {
		case vm.ResultPassed:
			v.Passed++
			v.Done++
		case vm.ResultFailed:
			v.Failed++
			v.Done++
			first = cmp.Or(first, st.Name)
		case vm.ResultSkipped:
			v.Skipped++
		}
	}
	if v.Failed > 0 && v.Skipped > 0 && x.run.Fail != vm.RunGoesOn {
		v.Stopped = fmt.Sprintf("It stopped at “%s”, so %s not run.", first, runCount(v.Skipped, "step was", "steps were"))
	}
	if left := v.Total - v.Done - v.Skipped; left > 0 && x.phase == runFinished {
		v.Skipped += left // steps the run never reached
	}
	return v
}

func runCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// summary is the line under the window: what a press of the main button does.
func (x *runnerSession) summary(v RunWindow) string {
	parts := []string{runCount(v.Ticked, "step", "steps")}
	if x.run.Iterations > 1 {
		parts[0] += " × " + strconv.Itoa(x.run.Iterations)
	}
	parts = append(parts, cmp.Or(v.Env, "no environment"))
	switch x.run.Fail {
	case vm.RunGoesOn:
		parts = append(parts, "keeps going on a failure")
	case vm.RunSkipsFolder:
		parts = append(parts, "skips a folder on a failure")
	default:
		parts = append(parts, "stops on a failure")
	}
	if v.Writes > 0 {
		parts = append(parts, runCount(v.Writes, "step changes data", "steps change data"))
	}
	return strings.Join(parts, " · ")
}

// action is the main button: what it is called and whether it can be pressed. After a run it runs the same list again;
// the window offers the settings beside it ("New run").
func (x *runnerSession) action(v RunWindow) RunnerAction {
	switch x.phase {
	case runRunning:
		if x.result != nil && x.result.Held != "" {
			return RunnerAction{Kind: "next", Label: "Send next step", Enabled: true}
		}
		return RunnerAction{Kind: "stop", Label: "Stop run", Enabled: true}
	case runFinished:
		return RunnerAction{Kind: "rerun", Label: "Run again", Enabled: v.Ticked > 0}
	}
	a := RunnerAction{Enabled: v.Ticked > 0}
	if !a.Enabled {
		a.Reason = vm.ErrNothingToRun.Error()
	}
	switch x.method {
	case runSchedule:
		a.Kind, a.Label = "schedule", "Schedule run"
	case runCLI:
		a.Kind, a.Label = "copy", "Copy command"
	case runLoad:
		a.Kind, a.Label = "load", "Start load test"
		return a // it runs the list as it is, kept as a flow or not
	case runFuzzBody:
		a.Kind, a.Label = "fuzz", "Send bad bodies"
		return a // the same: the ticked requests, as they are in the window
	default:
		a.Kind, a.Label = "start", "Start run"
		return a
	}
	switch {
	case x.kept == nil:
		a.Enabled, a.Reason = false, "Keep it as a flow first: a schedule and a command run a saved flow."
	case v.Kept.Dirty:
		a.Enabled, a.Reason = false, "The list changed since it was kept: update the flow first."
	case x.method == runSchedule && x.scheduleView().Error != "":
		a.Enabled, a.Reason = false, x.scheduleView().Error
	}
	return a
}

// Suggest is the Suggestions panel for goal, the request to reach ("" is the one the window would start from): what the
// chain builder says it needs, in the order they run, and the flows of the collection that already send it.
func (s *RunnerService) Suggest(goal string) (RunnerSuggestions, error) {
	var (
		c     model.Collection
		steps []vm.RunnerStep
		skip  model.ID
		open  bool
	)
	s.app.actor.Do(func() {
		if open = s.sess != nil; open {
			c, steps, skip = s.sess.run.Collection(), s.sess.run.Steps(), s.sess.run.FlowID()
			if goal == "" {
				goal, _ = s.sess.suggestionsAt(steps, s.sess.run.Warnings())
			}
		}
	})
	if !open {
		return RunnerSuggestions{}, errors.New("the Run window is not open")
	}
	out := RunnerSuggestions{Goal: goal, Goals: []RunnerGoal{}, Needs: []RunnerNeed{}, Flows: []RunnerFlowOffer{}}
	out.Goals = append(out.Goals, runnerGoals(c)...)
	i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.Path == goal })
	if i < 0 {
		out.Note = "Pick the request you want to reach."
		return out, nil
	}
	goalReq := c.Requests[i]
	for _, f := range vm.FlowsReaching(c, goalReq.ID, skip) {
		out.Flows = append(out.Flows, RunnerFlowOffer{Node: "f:" + string(c.Manifest.ID) + ":" + string(f.ID), Name: f.Name, Steps: f.Steps})
	}
	w, req, err := s.app.collection.chainWorldOf(string(c.Manifest.ID), string(goalReq.ID))
	if err != nil {
		out.Note = vm.ErrorText(err)
		return out, nil
	}
	plan, _ := s.app.collection.planChain(w, req, ChainChoices{})
	for _, st := range plan.Chain.Steps {
		if st.Cleanup || st.Listen {
			continue
		}
		need := RunnerNeed{Path: st.Request, Name: st.Name, Verb: st.Method, Role: st.Role, In: slices.ContainsFunc(steps, func(r vm.RunnerStep) bool { return r.ID == st.Request && r.On })}
		if st.Goal {
			need.Role = "the one you want"
		}
		out.Needs = append(out.Needs, need)
	}
	out.Done = len(out.Needs) > 0 && !slices.ContainsFunc(out.Needs, func(n RunnerNeed) bool { return !n.In })
	if len(out.Needs) == 0 {
		out.Note = "Flowi found nothing this request needs first."
	}
	return out, nil
}

// runnerGoals lists the requests of the collection, for the "to reach" choice.
func runnerGoals(c model.Collection) []RunnerGoal {
	out := make([]RunnerGoal, 0, len(c.Requests))
	for _, r := range c.Requests {
		out = append(out, RunnerGoal{Path: r.Path, Name: cmp.Or(r.Name, r.Path), Verb: vm.VerbOfRequest(r)})
	}
	slices.SortFunc(out, func(a, b RunnerGoal) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

// UseSuggestion makes the steps the chain builder says goal needs part of the run, in order.
func (s *RunnerService) UseSuggestion(goal string) (RunWindow, error) {
	sug, err := s.Suggest(goal)
	if err != nil {
		return RunWindow{}, err
	}
	paths := make([]string, len(sug.Needs))
	for i, n := range sug.Needs {
		paths[i] = n.Path
	}
	return s.act(func(x *runnerSession) error {
		if len(paths) == 0 {
			return errors.New("there are no steps to use")
		}
		x.run.UseRequests(paths)
		x.info = fmt.Sprintf("Using %s in order. Keep them as a flow to run them again.", runCount(len(paths), "step", "steps"))
		return nil
	})
}

// OpenFlow replaces the list with a flow of the collection, loaded with its own order and settings.
func (s *RunnerService) OpenFlow(node string) (RunWindow, error) {
	var (
		err    error
		method string
	)
	s.app.actor.Do(func() {
		if s.sess == nil {
			err = errors.New("the Run window is not open")
			return
		}
		method = s.sess.method
		env := s.sess.env
		err = s.open(node, method)
		if err == nil {
			s.sess.env = env
		}
	})
	if err != nil {
		return RunWindow{}, err
	}
	return s.render()
}

// Start runs the list for real, in the environment chosen, and answers as soon as the run is under way: the steps, what
// they do and how it ends go out as "runner" events. Before: it answered when the run had ended, so a long run was one
// call that waited and the window said Flowi might be stuck. In an environment that asks before steps that change data, a run that
// changes some is refused until confirmed is true (Writes says which).
func (s *RunnerService) Start(confirmed bool) (RunWindow, error) {
	return s.runWith(confirmed, runMode{})
}

// StartAgainstSaved is Start with the servers in hosts answered from saved responses instead of called: the replayer
// answers for them, and every other call goes where it would have.
func (s *RunnerService) StartAgainstSaved(hosts []string, confirmed bool) (RunWindow, error) {
	return s.runWith(confirmed, runMode{hosts: hosts})
}

// runMode is how a run of the window is asked for, beyond the list and its settings.
type runMode struct {
	hosts   []string // answered from saved responses
	stepped bool     // held before each step
	failed  bool     // only the steps of the last run that did not pass
}

// runPlan is everything a run needs, read once on the actor.
type runPlan struct {
	coll  model.Collection
	draft model.Flow
	nodes []string
	flow  model.ID // the flow being run, "" for a list
	// reach is the collections other than coll whose requests the list sends (a run of picked requests); parts, for such a
	// run, is its steps one collection at a time, which is how a question about what they write is asked.
	reach  []model.ID
	parts  []vm.CollectionDraft
	env    string
	inputs map[string]string
	prot   bool
}

// planRun is what a start runs. once leaves out the repeat of the list (its "times" setting): a load test repeats the
// list itself, as many times as its users get through.
func (s *RunnerService) planRun(once bool) (runPlan, error) {
	var (
		p   runPlan
		err error
	)
	s.app.actor.Do(func() {
		x := s.sess
		switch {
		case x == nil:
			err = errors.New("the Run window is not open")
		case x.phase == runRunning:
			err = errors.New("a run is already going")
		default:
			p.coll, p.flow, p.env, p.inputs = x.run.Collection(), x.run.FlowID(), x.env, givenInputs(x.inputs)
			p.prot = slices.Contains(s.app.workspace.ProtectedEnvs(), x.env)
			p.draft, err = x.run.Draft(x.nameOrDefault(), once)
			p.reach, p.parts = x.run.Reach(), x.run.WriteDrafts()
			for _, st := range x.run.Steps() {
				if st.On {
					p.nodes = append(p.nodes, st.Node)
				}
			}
		}
	})
	return p, err
}

func givenInputs(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func (x *runnerSession) nameOrDefault() string { return cmp.Or(strings.TrimSpace(x.name), "run") }

func (s *RunnerService) runWith(confirmed bool, mode runMode) (RunWindow, error) {
	hosts := mode.hosts
	// A rerun sends each of its steps once, however many times the list was asked to run.
	p, err := s.planRun(mode.failed)
	if errors.Is(err, vm.ErrNothingToRun) {
		return s.refused(err)
	}
	if err != nil {
		return RunWindow{}, err
	}
	if err := s.refuseUnconfirmed(p, confirmed); err != nil {
		return s.refused(err)
	}
	ctx, finish, err := s.app.matrices.begin(runnerKey)
	if err != nil {
		return RunWindow{}, errors.New("a run is already going")
	}
	opts := flowi.RunOptions{Env: p.env, Trigger: "app", Inputs: p.inputs}
	var base *vm.RunnerResult // what a rerun of some steps stands on
	if mode.failed {
		plan, last, saved, err := s.planRerun()
		if err != nil {
			finish()
			return s.refused(err)
		}
		opts.Only, opts.Prior, opts.PriorVars, opts.Kept, opts.Purpose = plan.Only, plan.Prior, plan.Vars, plan.Kept, engine.PurposeStep
		p.nodes, base, hosts = plan.Only, &last, saved
	}
	stopServing := func() {}
	if len(hosts) > 0 {
		var transport http.RoundTripper
		if transport, stopServing, err = s.answerFromSaved(ctx, hosts, p.env); err != nil {
			finish()
			return s.refused(err)
		}
		opts.Transport = transport
	}
	var hold *stepper
	if mode.stepped {
		hold = newStepper(p.nodes)
		opts.Before = hold.before
	}
	running, err := s.begin(ctx, p, opts)
	if err != nil {
		stopServing()
		finish()
		return s.refused(err)
	}
	// Only the window the run was started from hears about it. Before: closing it and opening another while the cancelled
	// run was still ending wrote that run's result into the new window.
	var own *runnerSession
	s.app.actor.Do(func() {
		if x := s.sess; x != nil {
			own = x
			x.keepForComparison()
			began := vm.RunnerResult{Steps: map[string]*vm.RunnerStepResult{}}
			if base != nil {
				for _, n := range p.nodes {
					began.Steps[n] = &vm.RunnerStepResult{}
				}
				began = vm.MergeRerun(*base, began, p.nodes)
			}
			x.phase, x.result, x.offer, x.saved, x.notice, x.info = runRunning, &began, nil, hosts, "", ""
			x.ranEnv = p.env
			x.stepper = hold
			x.started = time.Now()
			x.runNo++
			x.rev++
			s.publish(true)
		}
	})
	view, err := s.render()
	s.going.Go(func() {
		s.follow(own, running, p.nodes, hosts, base, func() {
			stopServing()
			finish()
		})
	})
	return view, err
}

// follow reads the run to its end and keeps the window that started it up to date. done releases what the run held; it
// is called before the window hears of the end, so "Run again" pressed at once is not refused.
func (s *RunnerService) follow(own *runnerSession, running vm.Running, nodes, hosts []string, base *vm.RunnerResult, done func()) {
	whole := func(r vm.RunnerResult) vm.RunnerResult {
		if base == nil {
			return r
		}
		return vm.MergeRerun(*base, r, nodes)
	}
	res := vm.FoldRun(running, nodes, func(r *vm.RunnerResult) {
		merged := whole(*r)
		snap := copyResult(&merged)
		s.app.actor.Do(func() {
			if x := s.sess; x != nil && x == own && x.phase == runRunning {
				x.result = snap
				x.rev++
				s.publish(false)
			}
		})
	})
	done()
	res = whole(res)
	s.app.actor.Do(func() {
		if x := s.sess; x != nil && x == own {
			x.phase, x.result, x.stepper = runFinished, &res, nil
			x.offer = x.offerFor(res, hosts)
			x.rev++
			s.publish(true)
		}
	})
}

// refused puts the reason a run did not start in the window, and answers with the window.
func (s *RunnerService) refused(err error) (RunWindow, error) {
	s.app.actor.Do(func() {
		if s.sess != nil {
			s.sess.notice = vm.ErrorText(err)
			s.sess.rev++
		}
	})
	return s.render()
}

// begin starts the run: a flow that was opened runs as that flow, so its run is kept in its history like any run of it;
// a list that is not a flow runs as a try, which leaves no flow, no saved run and no activity behind.
func (s *RunnerService) begin(ctx context.Context, p runPlan, opts flowi.RunOptions) (vm.Running, error) {
	if p.flow != "" {
		opts.Draft = &p.draft
		return s.app.backend.RunFlow(ctx, flowi.FlowTarget{Collection: p.coll.Manifest.ID, Flow: p.flow}, opts)
	}
	opts.Reach = p.reach
	return s.app.backend.TryFlow(ctx, p.coll.Manifest.ID, p.draft, opts)
}

// refuseUnconfirmed stops a run in an environment that asks first when it changes data (or when it cannot be told that it
// does not) and was not confirmed. A front end that forgot to ask cannot send.
func (s *RunnerService) refuseUnconfirmed(p runPlan, confirmed bool) error {
	if !p.prot || confirmed {
		return nil
	}
	writes, err := s.draftWrites(p.coll.Manifest.ID, p.draft, p.parts)
	if err == nil && len(writes) == 0 {
		return nil
	}
	return fmt.Errorf("%s asks before steps that change data, and this run has some: confirm to run it", p.env)
}

func copyResult(r *vm.RunnerResult) *vm.RunnerResult {
	out := *r
	out.Steps = make(map[string]*vm.RunnerStepResult, len(r.Steps))
	for k, v := range r.Steps {
		c := *v
		out.Steps[k] = &c
	}
	return &out
}

// publish sends the view as the "runner" event. While a run goes it is sent at most about 30 times a second: a long list
// makes more events than a window can draw. What is held back is owed, and sent when the interval is over. On the actor.
// Before: it was dropped, so a step that ended just before a slow one started showed as unfinished until the slow one ended.
func (s *RunnerService) publish(force bool) {
	s.emitMu.Lock()
	wait := runnerEmitEvery - time.Since(s.lastEmit)
	if !force && wait > 0 {
		if s.trailing == nil {
			s.trailing = time.AfterFunc(wait, s.publishOwed)
		}
		s.emitMu.Unlock()
		return
	}
	if s.trailing != nil {
		s.trailing.Stop()
		s.trailing = nil
	}
	s.lastEmit = time.Now()
	s.emitMu.Unlock()
	if s.sess != nil {
		s.app.emit("runner", s.build())
	}
}

// publishOwed sends the view that publish held back, unless a later send has already carried it.
func (s *RunnerService) publishOwed() {
	s.app.actor.Do(func() {
		s.emitMu.Lock()
		owed := s.trailing != nil
		s.emitMu.Unlock()
		if owed {
			s.publish(true)
		}
	})
}

// Cancel stops the run that is going. The step in flight is aborted and nothing after it is sent.
func (s *RunnerService) Cancel() { s.app.matrices.cancel(runnerKey) }

// offerFor says, after a run, whether it can be run again against saved answers and why: a server did not answer. Never
// when the run was already answered from saved responses, and never as a default.
func (x *runnerSession) offerFor(res vm.RunnerResult, against []string) *RunnerOffer {
	for _, st := range x.run.Steps() {
		r := res.Steps[st.Node]
		if !st.On || r == nil || r.State != vm.ResultFailed {
			continue
		}
		host := vm.UnreachedHost(r.Code, r.Problem)
		if host == "" || slices.Contains(against, host) {
			continue
		}
		return &RunnerOffer{Host: host, Reason: host + " did not answer."}
	}
	return nil
}

// heldStep is the step a stepped run is waiting before, and the words for it.
func (x *runnerSession) heldStep(steps []vm.RunnerStep) (string, string) {
	r := x.result
	if x.phase != runRunning || r == nil || r.Held == "" {
		return "", ""
	}
	i := slices.IndexFunc(steps, func(st vm.RunnerStep) bool { return st.Node == r.Held })
	if i < 0 {
		return "", ""
	}
	text := "Waiting before “" + steps[i].Name + "”"
	if n, err := strconv.Atoi(strings.Trim(r.HeldLane, "[]")); err == nil && x.run.Iterations > 1 {
		text += fmt.Sprintf(", time %d of %d", n+1, x.run.Iterations)
	}
	return steps[i].ID, text
}
