// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"errors"
	"fmt"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

const (
	loadKey = "load"
	// loadChartPoints is how many points of the series the window is sent: it has no use for more than it has pixels.
	loadChartPoints = 120
)

// LoadRequest is what the window asks a load test to do. Times are whole seconds (think time, milliseconds).
type LoadRequest struct {
	VUs         int      `json:"vus"`
	RampSeconds int      `json:"rampSeconds"`
	HoldSeconds int      `json:"holdSeconds"`
	ThinkMillis int      `json:"thinkMillis"`
	Thresholds  []string `json:"thresholds"` // "p95<500ms", "errors<1%", "create:p99<2s"
	DataCSV     string   `json:"dataCsv"`    // a first line naming inputs, then a row for each turn
	// ConfirmEnv is the environment's name typed by the person; a protected environment is not loaded without it.
	ConfirmEnv string `json:"confirmEnv"`
}

// LoadView is the load test as the window draws it.
type LoadView struct {
	Phase   string  `json:"phase"` // idle, running or finished
	Env     string  `json:"env"`
	Flow    string  `json:"flow"`
	VUs     int     `json:"vus"`
	Elapsed float64 `json:"elapsed"` // seconds so far
	Total   float64 `json:"total"`   // seconds the test is meant to take (ramp and hold)
	// Series is the chart: users, turns per second, p95 and error share each second.
	Series     []flowi.LoadPoint `json:"series"`
	Turns      int               `json:"turns"`
	Errors     int               `json:"errors"`
	Result     *flowi.LoadResult `json:"result"`
	Steps      []vm.LoadStepView `json:"steps"`
	HasBase    bool              `json:"hasBaseline"` // an earlier test of this flow in this window is what the steps are set beside
	Problem    string            `json:"problem"`
	Thresholds []string          `json:"thresholds"` // as asked, so the window can show them again
}

// loadRun is the state of the test in the window: only one test runs at a time.
type loadRun struct {
	mu     sync.Mutex
	view   LoadView
	series []flowi.LoadPoint
	prev   map[string]*flowi.LoadResult // the last finished test of each flow, the baseline of the next
	began  time.Time
}

// StartLoad runs the list under load with the virtual users, ramp, hold and think time asked, and answers at once with
// the view; the test goes on and is sent as the "load" event every second until it ends. It runs the list as it is in the
// window, kept as a flow or not: nothing needs saving first, and an unsaved list leaves nothing behind. A protected
// environment is loaded only with its name typed.
func (s *RunnerService) StartLoad(req LoadRequest) (LoadView, error) {
	p, err := s.planRun(true)
	if err != nil {
		return LoadView{}, err
	}
	env, fname := p.env, cmp.Or(p.draft.Name, "run")
	target := flowi.FlowTarget{Collection: p.coll.Manifest.ID, Flow: p.flow}
	prot := p.prot
	if prot && req.ConfirmEnv != env {
		return LoadView{}, fmt.Errorf("%s asks before it changes data, and a load test sends a great many requests to it: type %q to confirm", env, env)
	}
	rows, err := vm.ParseLoadData(req.DataCSV)
	if err != nil {
		return LoadView{}, err
	}
	var limits []flowi.LoadThreshold
	for _, text := range req.Thresholds {
		if text == "" {
			continue
		}
		th, err := flowi.ParseLoadThreshold(text)
		if err != nil {
			return LoadView{}, err
		}
		limits = append(limits, th)
	}
	ctx, finish, err := s.app.matrices.begin(loadKey)
	if err != nil {
		return LoadView{}, errors.New("a load test is already going")
	}
	l := s.app.loadRun
	total := time.Duration(req.RampSeconds+req.HoldSeconds) * time.Second
	l.mu.Lock()
	l.series, l.began = nil, time.Now()
	l.view = LoadView{Phase: "running", Env: env, Flow: fname, VUs: req.VUs, Total: total.Seconds(), Series: []flowi.LoadPoint{}, Steps: []vm.LoadStepView{}, Thresholds: req.Thresholds}
	view := l.view
	l.mu.Unlock()
	s.app.emit("load", view)

	opts := flowi.LoadOptions{Env: env, Inputs: p.inputs, Draft: &p.draft, Reach: p.reach, Data: rows, VUs: req.VUs, Ramp: time.Duration(req.RampSeconds) * time.Second, Hold: time.Duration(req.HoldSeconds) * time.Second,
		Think: time.Duration(req.ThinkMillis) * time.Millisecond, Thresholds: limits,
		Observe: func(p flowi.LoadPoint) { s.app.loadRun.observe(s.app, p) }}
	s.going.Go(func() {
		defer finish()
		res, err := s.app.backend.LoadFlow(ctx, target, opts)
		s.app.loadRun.finish(s.app, baselineKey(p), res, err)
	})
	return view, nil
}

// observe adds a second to the chart and tells the window.
func (l *loadRun) observe(a *App, p flowi.LoadPoint) {
	l.mu.Lock()
	l.series = append(l.series, p)
	l.view.Series = vm.Thin(l.series, loadChartPoints)
	l.view.Elapsed, l.view.Turns, l.view.Errors, l.view.VUs = p.Second, p.Turns, p.TotalError, cmp.Or(p.VUs, l.view.VUs)
	view := l.view
	l.mu.Unlock()
	a.emit("load", view)
}

// finish records the end of the test: its result, the steps set beside the test before, and what it is a baseline for.
func (l *loadRun) finish(a *App, key string, res flowi.LoadResult, err error) {
	l.mu.Lock()
	v := l.view
	v.Phase = "finished"
	if err != nil {
		v.Problem = vm.ErrorText(err)
	} else {
		prev := l.prev[key]
		v.Result, v.Steps, v.HasBase = &res, vm.LoadSteps(res, prev), prev != nil
		v.Series, v.Elapsed, v.Turns, v.Errors, v.Problem = vm.Thin(res.Series, loadChartPoints), res.Duration, res.Turns.Count, res.Turns.Errors, res.Problem
		if !res.Cancelled && res.Problem == "" {
			if l.prev == nil {
				l.prev = map[string]*flowi.LoadResult{}
			}
			l.prev[key] = &res
		}
	}
	l.view = v
	l.mu.Unlock()
	a.emit("load", v)
}

// LoadState is the test as it stands: a window opened late has it.
func (s *RunnerService) LoadState() LoadView {
	l := s.app.loadRun
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.view.Phase == "" {
		return LoadView{Phase: "idle", Series: []flowi.LoadPoint{}, Steps: []vm.LoadStepView{}}
	}
	return l.view
}

// CancelLoad stops the test that is going: the turns in flight are dropped and the answer says it was cancelled.
func (s *RunnerService) CancelLoad() { s.app.matrices.cancel(loadKey) }

// ForgetLoad clears the finished test from the window, keeping it as the baseline of the next.
func (s *RunnerService) ForgetLoad() LoadView {
	l := s.app.loadRun
	l.mu.Lock()
	if l.view.Phase == "finished" {
		l.view = LoadView{}
	}
	l.mu.Unlock()
	return s.LoadState()
}

// baselineKey names what a test is a baseline for: the flow, or for a list that is no flow, its name in this collection.
func baselineKey(p runPlan) string {
	if p.flow != "" {
		return string(p.flow)
	}
	return string(p.coll.Manifest.ID) + "/" + cmp.Or(p.draft.Name, "run")
}
