// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

const (
	fuzzRunKey = "fuzzrun"
)

// FuzzRunRequest is what the window asks a fuzz of the list to do.
type FuzzRunRequest struct {
	Count  int    `json:"count"`  // the most bad bodies for each request (0: 20)
	Expect string `json:"expect"` // what a pass means (vm.FuzzNoServerError or vm.FuzzRejected)
	// ConfirmEnv is the environment's name typed by the person; a protected environment is not fuzzed without it.
	ConfirmEnv string `json:"confirmEnv"`
}

// FuzzRunRow is one request of the list and how its fuzz went.
type FuzzRunRow struct {
	Node   string         `json:"node"`
	Name   string         `json:"name"`
	State  string         `json:"state"` // waiting, running or done
	Result *vm.FuzzResult `json:"result"`
}

// FuzzRunView is the fuzz of the list as the window draws it.
type FuzzRunView struct {
	Phase   string       `json:"phase"` // idle, running or finished
	Env     string       `json:"env"`
	Count   int          `json:"count"`
	Rows    []FuzzRunRow `json:"rows"`
	Left    []string     `json:"left"`    // steps that are not requests, so there is nothing to fuzz in them
	Problem string       `json:"problem"` // why the run did not go
}

// fuzzRun is the state of the fuzz in the window: only one goes at a time.
type fuzzRun struct {
	mu   sync.Mutex
	view FuzzRunView
}

// copied is the view with its own rows: the run goes on changing the rows after a view has been handed out.
func (v FuzzRunView) copied() FuzzRunView {
	v.Rows, v.Left = slices.Clone(v.Rows), slices.Clone(v.Left)
	if v.Left == nil {
		v.Left = []string{}
	}
	if v.Rows == nil {
		v.Rows = []FuzzRunRow{}
	}
	return v
}

// fuzzDraft turns the ticked requests of a list into one flow of fuzz steps, in the order of the list. A fuzz that fails does
// not stop the ones after it, so every request gets its say. What cannot be fuzzed (a step that is not a request) is
// named in left.
func fuzzDraft(draft model.Flow, count int, expect string) (model.Flow, []FuzzRunRow, []string) {
	out := model.Flow{Meta: draft.Meta, Inputs: draft.Inputs}
	var rows []FuzzRunRow
	left := []string{} // never nil: the window reads its length
	for _, n := range draft.Nodes {
		switch {
		case n.Skipped || n.Type == "delay":
		case n.Type == "request" && n.Request != nil:
			call := *n.Request
			step := model.Node{ID: n.ID, Name: n.Name, Type: "fuzz", Request: &call, OnError: "continue",
				Params: []model.Field{{Key: "expect", Value: expect}, {Key: "count", Value: int64(count)}}}
			out.Nodes = append(out.Nodes, step)
			rows = append(rows, FuzzRunRow{Node: n.ID, Name: cmp.Or(n.Name, n.ID), State: "waiting"})
		default:
			left = append(left, cmp.Or(n.Name, n.ID))
		}
	}
	return out, rows, left
}

// StartFuzzRun sends bad bodies to each ticked request of the list, one request after another, built-in values in every field
// (for particular places and values, use the request's own Fuzz tab). It answers at once with the view; the run goes on and
// is sent as the "fuzzrun" event as each request finishes. A protected environment is fuzzed only with its name typed.
func (s *RunnerService) StartFuzzRun(req FuzzRunRequest) (FuzzRunView, error) {
	p, err := s.planRun(true)
	if err != nil {
		return FuzzRunView{}, err
	}
	if p.prot && req.ConfirmEnv != p.env {
		return FuzzRunView{}, fmt.Errorf("%s asks before it changes data, and bad bodies can break or change what is there: type %q to confirm", p.env, p.env)
	}
	expect := vm.FuzzNoServerError
	if req.Expect == vm.FuzzRejected {
		expect = vm.FuzzRejected
	}
	count := min(cmp.Or(req.Count, 20), vm.FuzzMaxCount)
	draft, rows, left := fuzzDraft(p.draft, count, expect)
	if len(rows) == 0 {
		return FuzzRunView{}, errors.New("tick at least one request: only requests have a body to make bad ones from")
	}
	ctx, finish, err := s.app.matrices.begin(fuzzRunKey)
	if err != nil {
		return FuzzRunView{}, errors.New("a fuzz is already going")
	}
	f := s.app.fuzzRun
	f.mu.Lock()
	f.view = FuzzRunView{Phase: "running", Env: p.env, Count: count, Rows: rows, Left: left}
	view := f.view.copied()
	f.mu.Unlock()
	s.app.emit("fuzzrun", view)

	running, err := s.app.backend.TryFlow(ctx, p.coll.Manifest.ID, draft, flowi.RunOptions{Env: p.env, Trigger: "app", Inputs: p.inputs, Reach: p.reach})
	if err != nil {
		finish()
		f.end(s.app, vm.ErrorText(err))
		return f.snapshot(), nil
	}
	s.going.Go(func() {
		defer finish()
		for e := range running.Events() {
			f.observe(s.app, e)
		}
		running.Wait()
		f.end(s.app, "")
	})
	return view, nil
}

// observe folds one event of the run into the view: a request that begins is running, one that ends has its result.
func (f *fuzzRun) observe(a *App, e engine.Event) {
	f.mu.Lock()
	changed := false
	switch ev := e.(type) {
	case engine.NodeStarted:
		if ev.Depth == 0 {
			changed = f.row(ev.Node, func(r *FuzzRunRow) { r.State = "running" })
		}
	case engine.NodeFinished:
		if ev.Depth == 0 {
			res := vm.FuzzResultOf(ev)
			changed = f.row(ev.Node, func(r *FuzzRunRow) { r.State, r.Result = "done", &res })
		}
	}
	view := f.view.copied()
	f.mu.Unlock()
	if changed {
		a.emit("fuzzrun", view)
	}
}

func (f *fuzzRun) row(node string, set func(*FuzzRunRow)) bool {
	for i := range f.view.Rows {
		if f.view.Rows[i].Node == node {
			set(&f.view.Rows[i])
			return true
		}
	}
	return false
}

// end finishes the run: a row that never got its turn (the run was stopped) is left as it was, without a result.
func (f *fuzzRun) end(a *App, problem string) {
	f.mu.Lock()
	f.view.Phase, f.view.Problem = "finished", problem
	view := f.view.copied()
	f.mu.Unlock()
	a.emit("fuzzrun", view)
}

func (f *fuzzRun) snapshot() FuzzRunView {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.view.copied()
}

// FuzzRunState is the fuzz as it stands: a window opened late has it.
func (s *RunnerService) FuzzRunState() FuzzRunView {
	v := s.app.fuzzRun.snapshot()
	if v.Phase == "" {
		return FuzzRunView{Phase: "idle", Rows: []FuzzRunRow{}, Left: []string{}}
	}
	return v
}

// CancelFuzzRun stops the fuzz that is going: the request in flight is dropped and no other is sent.
func (s *RunnerService) CancelFuzzRun() { s.app.matrices.cancel(fuzzRunKey) }

// ForgetFuzzRun clears a finished fuzz from the window.
func (s *RunnerService) ForgetFuzzRun() FuzzRunView {
	f := s.app.fuzzRun
	f.mu.Lock()
	if f.view.Phase == "finished" {
		f.view = FuzzRunView{}
	}
	f.mu.Unlock()
	return s.FuzzRunState()
}
