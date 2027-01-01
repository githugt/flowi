// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// stepper holds a run of the window before each of its steps until the person says go (engine.Deps.Before).
type stepper struct {
	nodes map[string]bool // the steps of the list; the waits between them are not held

	serial sync.Mutex // one step is held at a time

	mu      sync.Mutex    // guards what follows
	rest    bool          // the person asked for the rest to run without stopping
	waiting chan struct{} // closed to let the held step start; nil when none is held
}

func newStepper(nodes []string) *stepper {
	st := &stepper{nodes: make(map[string]bool, len(nodes))}
	for _, n := range nodes {
		st.nodes[n] = true
	}
	return st
}

func (st *stepper) before(ctx context.Context, at engine.StepPoint) engine.StepChange {
	if !st.nodes[at.Node] {
		return engine.StepChange{}
	}
	st.serial.Lock()
	defer st.serial.Unlock()
	st.mu.Lock()
	if st.rest || ctx.Err() != nil {
		st.mu.Unlock()
		return engine.StepChange{}
	}
	waiting := make(chan struct{})
	st.waiting = waiting
	st.mu.Unlock()
	at.Hold()
	select {
	case <-waiting:
	case <-ctx.Done():
		st.mu.Lock()
		st.waiting = nil
		st.mu.Unlock()
	}
	return engine.StepChange{}
}

// release lets the held step start, and with all the ones after it. It reports false when no step is held.
func (st *stepper) release(all bool) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.waiting == nil {
		return false
	}
	st.rest = st.rest || all
	close(st.waiting)
	st.waiting = nil
	return true
}

// StartStepped is Start that stops before each step, until Next or RunRest.
func (s *RunnerService) StartStepped(confirmed bool) (RunWindow, error) {
	return s.runWith(confirmed, runMode{stepped: true})
}

// Next sends the step the run is waiting before, and stops before the one after it.
func (s *RunnerService) Next() (RunWindow, error) { return s.letGo(false) }

// RunRest sends the step the run is waiting before and every one after it without stopping again.
func (s *RunnerService) RunRest() (RunWindow, error) { return s.letGo(true) }

func (s *RunnerService) letGo(all bool) (RunWindow, error) {
	s.app.actor.Do(func() {
		x := s.sess
		if x == nil || x.stepper == nil || !x.stepper.release(all) {
			return
		}
		if x.result != nil {
			x.result.Held, x.result.HeldLane = "", ""
		}
		x.rev++
	})
	return s.render()
}

// RunnerDryRow is what one step would send.
type RunnerDryRow struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Verb    string   `json:"verb"`
	Method  string   `json:"method"` // "" for a step that sends no request
	URL     string   `json:"url"`
	Headers []string `json:"headers"` // "Name: value", secrets masked
	Body    string   `json:"body"`
	Writes  bool     `json:"writes"`
	// Notes say what cannot be known before the run: a value an earlier step sets when it gets there.
	Notes   []string `json:"notes"`
	Problem string   `json:"problem"` // why the step could not be sent as it stands
}

// RunnerDryRun is the list as it would be sent in an environment, with nothing sent.
type RunnerDryRun struct {
	Env  string         `json:"env"`
	Rows []RunnerDryRow `json:"rows"`
}

// dryStep is what one row of a dry run is made from, read on the actor.
type dryStep struct {
	step    vm.RunnerStep
	request model.Request
	coll    model.ID
	call    *model.RequestCall // the flow step's choices, nil for a plain list
	writes  bool
}

// DryRun renders every ticked step the way a send would and sends nothing: no hook runs, no secret is read and no value
// is extracted, so what a step reads from an earlier one is named rather than filled in.
func (s *RunnerService) DryRun() (RunnerDryRun, error) {
	// The writes are worked out with the view.
	if _, err := s.render(); err != nil {
		return RunnerDryRun{}, err
	}
	var (
		list []dryStep
		env  string
		err  error
	)
	s.app.actor.Do(func() {
		x := s.sess
		if x == nil {
			err = errors.New("the Run window is not open")
			return
		}
		env = x.env
		list = s.drySteps(x)
	})
	if err != nil {
		return RunnerDryRun{}, err
	}
	out := RunnerDryRun{Env: env, Rows: []RunnerDryRow{}}
	setBy := map[string]string{} // value name -> the step before that keeps it
	for _, d := range list {
		out.Rows = append(out.Rows, s.dryRow(d, env, setBy))
		for _, name := range d.step.Sets {
			setBy[name] = d.step.Name
		}
	}
	return out, nil
}

// drySteps are the ticked steps with the requests they send. On the actor.
func (s *RunnerService) drySteps(x *runnerSession) []dryStep {
	own := x.run.Collection()
	nodes := map[string]model.Node{}
	if draft, err := x.run.Draft(x.nameOrDefault(), true); err == nil && x.run.FlowID() != "" {
		for _, n := range draft.Nodes {
			nodes[n.ID] = n
		}
	}
	var out []dryStep
	for _, st := range x.run.Steps() {
		if !st.On {
			continue
		}
		d := dryStep{step: st, coll: cmp.Or(st.Collection, own.Manifest.ID), call: nodes[st.Node].Request}
		c := own
		if d.coll != own.Manifest.ID {
			c, _ = s.app.workspace.Collection(d.coll)
		}
		if i := slices.IndexFunc(c.Requests, func(r model.Request) bool { return r.ID == st.Request }); i >= 0 {
			d.request = c.Requests[i]
		}
		_, d.writes = x.writes[st.Node]
		out = append(out, d)
	}
	return out
}

func (s *RunnerService) dryRow(d dryStep, env string, setBy map[string]string) RunnerDryRow {
	row := RunnerDryRow{ID: d.step.ID, Name: d.step.Name, Verb: d.step.Verb, Writes: d.writes, Headers: []string{}, Notes: []string{}}
	if d.step.Request == "" {
		row.Notes = append(row.Notes, "This step sends no request of its own.")
		return row
	}
	pin := ""
	with := map[string]string{}
	if d.call != nil {
		pin = d.call.Version
		for _, kv := range d.call.With {
			with[kv.Key] = kv.Value
		}
	}
	version, ok := versionOf(d.request, pin)
	if !ok {
		row.Problem = "the request it sends is not in the collection"
		return row
	}
	for _, name := range d.step.Reads {
		if by, ok := setBy[name]; ok {
			row.Notes = append(row.Notes, fmt.Sprintf("{{%s}} is set by “%s” when the run gets there.", name, by))
		}
	}
	preview, err := s.app.backend.PreviewRequest(flowi.RequestTarget{Collection: d.coll, Request: d.request.ID}, version,
		flowi.SendOptions{Env: env, Version: version.Label, With: with}, false)
	if err != nil {
		row.Problem = vm.ErrorText(err)
		return row
	}
	p := preview.Masked
	row.Method, row.URL, row.Body = p.Method, p.URL, p.Body
	for _, h := range p.Headers {
		row.Headers = append(row.Headers, h.Name+": "+h.Value)
	}
	if p.File != "" {
		row.Body = "the file " + p.File
	}
	var parts []string
	for _, part := range p.Parts {
		parts = append(parts, part.Name)
	}
	if len(parts) > 0 {
		row.Body = "multipart: " + strings.Join(parts, ", ")
	}
	if preview.Diags.HasErrors() {
		row.Problem = vm.ErrorText(preview.Diags.Err())
	}
	return row
}
