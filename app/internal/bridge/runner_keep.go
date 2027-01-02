// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// What the Run window does with a run besides sending it: keep it as a flow, update that flow, schedule it, and answer a
// server from saved responses. The settings that last are the ones a flow holds, so none of this is remembered by the
// window itself.

// SaveAsFlow keeps the list, in its order and with its settings, as a flow called name in the collection. It is the flow
// the scheduler, the command line and a right-click can run again. It works whatever the run's place is: a run here can be
// kept too. The flow is not opened.
func (s *RunnerService) SaveAsFlow(name string) (RunWindow, error) {
	var (
		coll  model.Collection
		draft model.Flow
		path  string
		err   error
	)
	s.app.actor.Do(func() {
		x := s.sess
		switch {
		case x == nil:
			err = errors.New("the Run window is not open")
		case x.phase == runRunning:
			err = errors.New("a run is going: stop it first")
		case x.kept != nil:
			err = errors.New("this is kept as a flow already: update it instead")
		case len(x.run.Reach()) > 0:
			err = errors.New("these requests are of more than one collection, and a flow can name only requests of its own collection: untick the others to keep it as a flow")
		default:
			x.name = strings.TrimSpace(name)
			if path = vm.FlowPathOf(x.name); path == "" {
				err = errors.New("give the flow a name")
				return
			}
			coll = x.run.Collection()
			if slices.ContainsFunc(coll.Flows, func(f model.Flow) bool { return f.Path == path }) {
				err = fmt.Errorf("the collection has a flow called %q: choose another name", path)
				return
			}
			draft, err = x.run.Draft(x.name, true)
			draft.Description = "Kept from a run of " + x.run.Title() + "."
		}
	})
	if err != nil {
		return s.refused(err)
	}
	type made struct {
		node string
		err  error
	}
	w := s.app.watch()
	done := make(chan made, 1)
	s.app.actor.Do(func() {
		s.app.workspace.CreateFlowBuilt(coll.Manifest.ID, path, draft, nil,
			func(node string) { done <- made{node: node} }, func(err error) { done <- made{err: err} })
	})
	m, werr := await(w, done)
	if werr != nil {
		return RunWindow{}, werr
	}
	if m.err != nil {
		return s.refused(m.err)
	}
	s.app.actor.Do(func() {
		if x := s.sess; x != nil {
			_, rest, _ := strings.Cut(strings.TrimPrefix(m.node, "f:"), ":")
			x.kept = &keptFlow{node: m.node, path: path, name: x.name, id: model.ID(rest)}
			x.keptSig = x.signature()
			x.info = fmt.Sprintf("Kept as the flow “%s”, with its order and settings.", path)
			x.notice = ""
			x.rev++
		}
	})
	return s.render()
}

// UpdateFlow writes the list, with its settings, over the flow it was kept as, or opened from. Steps without a tick are
// kept in a flow that was opened, marked as left out of every run; they are not removed.
func (s *RunnerService) UpdateFlow() (RunWindow, error) {
	var (
		target flowi.FlowTarget
		draft  model.Flow
		err    error
	)
	s.app.actor.Do(func() {
		x := s.sess
		switch {
		case x == nil:
			err = errors.New("the Run window is not open")
		case x.phase == runRunning:
			err = errors.New("a run is going: stop it first")
		case x.kept == nil:
			err = errors.New("this is not kept as a flow yet")
		default:
			target = flowi.FlowTarget{Collection: x.run.Collection().Manifest.ID, Flow: x.kept.id}
			draft, err = x.run.Draft(x.kept.name, true)
		}
	})
	if err != nil {
		return s.refused(err)
	}
	sum, err := s.app.backend.FlowSum(target)
	if err == nil {
		err = s.app.backend.SaveFlow(target, draft, false, sum)
	}
	if err != nil {
		return s.refused(fmt.Errorf("updating the flow: %w", err))
	}
	s.app.actor.Do(func() {
		if x := s.sess; x != nil {
			x.keptSig = x.signature()
			x.info = fmt.Sprintf("Updated the flow “%s” with this order and these settings.", x.kept.path)
			x.notice = ""
			x.rev++
		}
	})
	return s.render()
}

// ScheduleIt adds a schedule that runs the kept flow, in the environment chosen, as the form says. The schedule belongs
// to the workspace, as every schedule does, and runs only while `flowi serve` or the app's runner is on.
func (s *RunnerService) ScheduleIt() (RunWindow, error) {
	var (
		sch  ScheduleView
		cron string
		err  error
	)
	s.app.actor.Do(func() {
		x := s.sess
		switch {
		case x == nil:
			err = errors.New("the Run window is not open")
		case x.kept == nil:
			err = errors.New("keep it as a flow first: a schedule runs a saved flow")
		case x.keptSig != x.signature():
			err = errors.New("the list changed since it was kept: update the flow first")
		default:
			cron, err = vm.RunnerCron(x.sched.Every, x.sched.At, x.sched.Days)
			sch = ScheduleView{Name: strings.TrimSpace(x.sched.Name), Flow: x.kept.path, Collection: x.run.Collection().Manifest.Name, Cron: cron, Env: x.env}
		}
	})
	if err == nil && sch.Name == "" {
		err = errors.New("give the schedule a name")
	}
	if err != nil {
		return s.refused(err)
	}
	if problem := s.app.schedules.Save("", sch); problem != "" {
		return s.refused(errors.New(problem))
	}
	s.app.actor.Do(func() {
		if x := s.sess; x != nil {
			x.info = fmt.Sprintf("Scheduled “%s”: %s.", sch.Name, strings.ToLower(vm.DescribeCron(cron)))
			// Before: nothing said that a saved schedule does not run while schedules are off, which is how they start.
			if state := s.app.schedules.runnerView().State; state != "running" && state != "starting" {
				x.info += " Schedules are off, so nothing runs until you turn them on."
			}
			x.notice = ""
			x.rev++
		}
	})
	return s.render()
}

// answerFromSaved starts the replayer for the length of one run and returns a transport that sends the calls to hosts to
// it, and every other call where it was going. stop ends the replayer; call it when the run has ended.
func (s *RunnerService) answerFromSaved(ctx context.Context, hosts []string, env string) (http.RoundTripper, func(), error) {
	o := s.app.backend.ServeDefaults()
	o.ReplayAddr, o.NoTriggers, o.NoSchedules, o.ForwardEnv = "127.0.0.1:0", true, true, env
	sctx, cancel := context.WithCancel(ctx)
	srv, err := s.app.backend.Serve(sctx, o)
	if err != nil {
		cancel()
		return nil, nil, fmt.Errorf("starting the replayer: %w", err)
	}
	t := &savedTransport{addr: srv.ReplayAddr(), hosts: hosts, next: http.DefaultTransport}
	return t, func() {
		cancel()
		_ = srv.Wait() // a forced stop is no failure of the run that is over
	}, nil
}

// savedTransport sends the calls to some servers to the replayer, which answers them from saved responses; the replayer
// matches a call by its method and path, so the address is all that changes.
type savedTransport struct {
	addr  string
	hosts []string
	next  http.RoundTripper
}

func (t *savedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !slices.Contains(t.hosts, r.URL.Host) {
		return t.next.RoundTrip(r)
	}
	again := r.Clone(r.Context())
	again.URL.Scheme, again.URL.Host, again.Host = "http", t.addr, t.addr
	return t.next.RoundTrip(again)
}
