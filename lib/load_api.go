// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Limits of a load test, so a typo does not turn a run into an attack on a server.
const (
	MaxLoadVUs      = 200
	MaxLoadDuration = time.Hour
	loadGrace       = 30 * time.Second // how long a turn that has begun may take once the time is up
)

// LoadThreshold is a limit a load test must stay inside to pass: "p95<500ms", "errors<1%", or the same for one step
// ("create:p95<300ms").
type LoadThreshold struct {
	Step   string  // a step id; "" for a whole turn of the flow
	Metric string  // avg, p50, p90, p95, p99, max (milliseconds) or errors (a share, 0 to 1)
	Max    float64 // the limit: milliseconds, or a share for errors
	Text   string  // as it was written
}

// ParseLoadThreshold reads "p95<500ms", "avg<1.5s", "errors<1%" or "step-id:p99<2s". Only "<" is understood: a threshold
// is a ceiling.
func ParseLoadThreshold(text string) (LoadThreshold, error) {
	t := LoadThreshold{Text: strings.TrimSpace(text)}
	body := t.Text
	if i := strings.IndexByte(body, ':'); i > 0 {
		t.Step, body = strings.TrimSpace(body[:i]), body[i+1:]
	}
	metric, limit, ok := strings.Cut(body, "<")
	if !ok {
		return LoadThreshold{}, fmt.Errorf("%q: write a limit such as p95<500ms or errors<1%%", text)
	}
	t.Metric = strings.ToLower(strings.TrimSpace(metric))
	limit = strings.TrimSpace(limit)
	switch t.Metric {
	case "errors", "error_rate":
		t.Metric = "errors"
		num, isPercent := strings.CutSuffix(limit, "%")
		v, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
		if err != nil || v < 0 {
			return LoadThreshold{}, fmt.Errorf("%q: errors<1%% takes a percentage", text)
		}
		if isPercent {
			v /= 100
		}
		t.Max = v
	case "avg", "p50", "p90", "p95", "p99", "max":
		d, err := time.ParseDuration(limit)
		if err != nil || d <= 0 {
			return LoadThreshold{}, fmt.Errorf("%q: %s<500ms takes a time such as 500ms or 1.5s", text, t.Metric)
		}
		t.Max = float64(d) / float64(time.Millisecond)
	default:
		return LoadThreshold{}, fmt.Errorf("%q: the metric is avg, p50, p90, p95, p99, max or errors", text)
	}
	return t, nil
}

// LoadOptions say how a flow is run under load: virtual users (VUs) each run the flow over and over.
type LoadOptions struct {
	Env     string
	Inputs  map[string]string
	Overlay string
	// Draft is the flow to run, as it is now, in place of the saved one: a flow with unsaved edits, or (when the target
	// names no flow) a list nobody has saved, which then runs as a try and leaves nothing behind. nil runs the saved flow.
	Draft *model.Flow
	// Reach lists other collections whose requests a draft list sends (see RunOptions.Reach); only for a draft that is no flow.
	Reach []model.ID
	// Data are rows of values for the flow's inputs: each turn takes the next row, round and round, and its values win over
	// Inputs. Empty: every turn uses Inputs.
	Data []map[string]string
	// VUs is the most users running at once; they start evenly over Ramp and all run until Ramp+Hold has passed.
	VUs        int
	Ramp, Hold time.Duration
	// Think is the pause between one turn of a user and the next.
	Think      time.Duration
	Thresholds []LoadThreshold
	// Observe is told how the test is going every Tick (default 1s), from the goroutine that runs it.
	Observe func(LoadPoint)
	Tick    time.Duration
}

// LoadStats are the times of a set of turns (or of one step), in milliseconds.
type LoadStats struct {
	Count  int     `json:"count"`
	Errors int     `json:"errors"`
	Min    float64 `json:"min"`
	Mean   float64 `json:"mean"`
	P50    float64 `json:"p50"`
	P90    float64 `json:"p90"`
	P95    float64 `json:"p95"`
	P99    float64 `json:"p99"`
	Max    float64 `json:"max"`
}

// ErrorRate is the share of the turns (or step runs) that failed, 0 to 1.
func (s LoadStats) ErrorRate() float64 {
	if s.Count == 0 {
		return 0
	}
	return float64(s.Errors) / float64(s.Count)
}

// LoadStep is one top-level step of the flow over the whole test.
type LoadStep struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Stats LoadStats `json:"stats"`
}

// LoadPoint is the state of the test at one moment: what the live chart draws.
type LoadPoint struct {
	Second     float64 `json:"second"`     // since the start
	VUs        int     `json:"vus"`        // users running now
	Turns      int     `json:"turns"`      // turns finished so far
	PerSecond  float64 `json:"perSecond"`  // turns finished in the last tick, per second
	P95        float64 `json:"p95"`        // of the turns finished in the last tick, milliseconds; 0 when none
	ErrorRate  float64 `json:"errorRate"`  // of the turns finished in the last tick
	TotalError int     `json:"totalError"` // failed turns so far
}

// LoadVerdict is how one threshold ended.
type LoadVerdict struct {
	Text   string  `json:"text"`
	Passed bool    `json:"passed"`
	Saw    float64 `json:"saw"` // the value measured, in the metric's unit
	Unit   string  `json:"unit"`
}

// LoadFailure is one way turns failed, with how often.
type LoadFailure struct {
	Step   string `json:"step"` // the step's name; "" when the failure belongs to no step
	Reason string `json:"reason"`
	Count  int    `json:"count"`
}

// maxLoadFailures is how many ways of failing a result names: the most frequent ones.
const maxLoadFailures = 5

// LoadResult is what a load test found.
type LoadResult struct {
	Env        string        `json:"env"`
	Flow       string        `json:"flow"`
	VUs        int           `json:"vus"`
	Duration   float64       `json:"duration"` // seconds
	Turns      LoadStats     `json:"turns"`
	Steps      []LoadStep    `json:"steps"`
	Series     []LoadPoint   `json:"series"`
	Thresholds []LoadVerdict `json:"thresholds"`
	// Passed is true when every threshold held (and the test was not cancelled). A test with no thresholds passes when
	// no turn failed.
	Passed    bool `json:"passed"`
	Cancelled bool `json:"cancelled"`
	// Problem says why no turn could start at all (the environment, a missing input): "" when turns ran.
	Problem string `json:"problem"`
	// Failures say why turns failed. Before: a test could end at 100% failed without a word about the cause.
	Failures []LoadFailure `json:"failures"`
}

// StatsOf summarises times in milliseconds; errors is how many of the count failed.
func StatsOf(ms []float64, errs int) LoadStats {
	if len(ms) == 0 {
		return LoadStats{Errors: errs}
	}
	sorted := slices.Clone(ms)
	sort.Float64s(sorted)
	var sum float64
	for _, v := range sorted {
		sum += v
	}
	at := func(p float64) float64 { return sorted[max(0, int(math.Ceil(p/100*float64(len(sorted))))-1)] }
	return LoadStats{Count: len(sorted), Errors: errs, Min: sorted[0], Mean: sum / float64(len(sorted)), P50: at(50), P90: at(90), P95: at(95), P99: at(99), Max: sorted[len(sorted)-1]}
}

// loadSamples collects what the users saw, from many goroutines.
type loadSamples struct {
	mu      sync.Mutex
	turns   []float64
	failed  int
	steps   map[string]*stepSamples
	order   []string
	window  []float64 // turns finished since the last tick
	winFail int
	live    int
	problem string
	why     map[failureKey]*LoadFailure
}

// failureKey groups failures that are the same in kind: the text of one of them may name a different id each time.
type failureKey struct {
	step   string
	code   diag.Code
	status int
}

// note counts one failure of a step (or, with step "", of a turn). The caller holds the lock.
func (s *loadSamples) note(step string, status int, diags diag.List) {
	key := failureKey{step: step}
	reason := ""
	for _, d := range diags {
		if d.Severity == diag.SeverityError {
			key.code, reason = d.Code, diag.Text(d)
			break
		}
	}
	if status >= 400 {
		key.code, key.status = "", status
		reason = strings.TrimSpace(fmt.Sprintf("answered %d %s", status, http.StatusText(status)))
	}
	if reason == "" {
		return
	}
	if s.why == nil {
		s.why = map[failureKey]*LoadFailure{}
	}
	f := s.why[key]
	if f == nil {
		f = &LoadFailure{Step: step, Reason: reason}
		s.why[key] = f
	}
	f.Count++
}

type stepSamples struct {
	ms     []float64
	errors int
}

func (s *loadSamples) step(id string) *stepSamples {
	st := s.steps[id]
	if st == nil {
		st = &stepSamples{}
		s.steps[id] = st
		s.order = append(s.order, id)
	}
	return st
}

// Load runs the flow under load and answers when the time is up and the last turn has ended (or ctx is done, which
// cancels it). It needs no more than the run of a flow does: the environment must exist and the flow's inputs must be
// given (by Inputs or by every row of Data). Nothing is saved, and the turns are not counted as runs of the flow.
// A turn fails when the flow fails or a step got a 5xx answer; a 4xx is the flow's own business (add a check to make it one).
func (fa Flows) Load(ctx context.Context, t FlowTarget, o LoadOptions) (LoadResult, error) {
	switch {
	case o.VUs < 1 || o.VUs > MaxLoadVUs:
		return LoadResult{}, fmt.Errorf("virtual users: choose from 1 to %d", MaxLoadVUs)
	case o.Hold < time.Second:
		return LoadResult{}, errors.New("hold: run for at least one second")
	case o.Ramp < 0 || o.Think < 0:
		return LoadResult{}, errors.New("ramp and think time cannot be negative")
	case o.Ramp+o.Hold > MaxLoadDuration:
		return LoadResult{}, fmt.Errorf("a load test runs for at most %s", MaxLoadDuration)
	}
	flow, err := fa.loadFlow(t, o)
	if err != nil {
		return LoadResult{}, err
	}
	names := map[string]string{}
	for _, n := range flow.Nodes {
		names[n.ID] = cmp.Or(n.Name, n.ID)
	}
	tick := cmp.Or(o.Tick, time.Second)
	total := o.Ramp + o.Hold
	start := time.Now()
	deadline := start.Add(total)
	samples := &loadSamples{steps: map[string]*stepSamples{}}
	// The grace comes after the time is up, so a turn that began in time can end; a cancel from outside stops it at once.
	turnCtx, stopTurns := context.WithCancel(ctx)
	defer stopTurns()
	go func() {
		select {
		case <-time.After(time.Until(deadline) + loadGrace):
			stopTurns()
		case <-turnCtx.Done():
		}
	}()

	var rows sync.Mutex
	next := 0
	takeRow := func() map[string]string {
		if len(o.Data) == 0 {
			return nil
		}
		rows.Lock()
		defer rows.Unlock()
		row := o.Data[next%len(o.Data)]
		next++
		return row
	}

	var users sync.WaitGroup
	for i := 0; i < o.VUs; i++ {
		offset := time.Duration(0)
		if o.Ramp > 0 && o.VUs > 1 {
			offset = o.Ramp * time.Duration(i) / time.Duration(o.VUs)
		}
		users.Add(1)
		go func() {
			defer users.Done()
			select {
			case <-time.After(offset):
			case <-turnCtx.Done():
				return
			}
			samples.mu.Lock()
			samples.live++
			samples.mu.Unlock()
			defer func() {
				samples.mu.Lock()
				samples.live--
				samples.mu.Unlock()
			}()
			for time.Now().Before(deadline) && turnCtx.Err() == nil {
				inputs := maps2(o.Inputs, takeRow())
				fa.loadTurn(turnCtx, t, o, inputs, samples)
				if o.Think > 0 {
					select {
					case <-time.After(o.Think):
					case <-turnCtx.Done():
					}
				}
			}
		}()
	}

	done := make(chan struct{})
	go func() { users.Wait(); close(done) }()
	var series []LoadPoint
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	last := start
loop:
	for {
		select {
		case <-done:
			break loop
		case now := <-ticker.C:
			p := samples.point(now.Sub(start).Seconds(), now.Sub(last).Seconds())
			last = now
			series = append(series, p)
			if o.Observe != nil {
				o.Observe(p)
			}
		}
	}
	return finishLoad(o, flow.Path, series, samples, names, time.Since(start), ctx.Err() != nil), nil
}

// loadTurn is one turn of one user: a whole run of the flow, timed, with the time of each top-level step.
func (fa Flows) loadTurn(ctx context.Context, t FlowTarget, o LoadOptions, inputs map[string]string, samples *loadSamples) {
	began := time.Now()
	run, err := fa.startTurn(ctx, t, o, inputs)
	if err != nil {
		samples.mu.Lock()
		samples.problem = err.Error()
		samples.mu.Unlock()
		select { // a turn that cannot even start must not spin
		case <-time.After(250 * time.Millisecond):
		case <-ctx.Done():
		}
		return
	}
	type stepTime struct {
		id     string
		ms     float64
		failed bool
		status int
		diags  diag.List
	}
	var steps []stepTime
	serverBroke := false
	for e := range run.Events() {
		if ev, ok := e.(engine.NodeFinished); ok && ev.Depth == 0 && ev.Status != engine.StatusSkipped {
			// A step fails when the flow says so, and also when the server answered with a 5xx: a flow that does not check the
			// status would otherwise report a server that is falling over as healthy.
			broke := ev.Status != engine.StatusPassed || serverError(ev.Outputs)
			steps = append(steps, stepTime{ev.Node, float64(ev.Duration) / float64(time.Millisecond), broke, answeredStatus(ev.Outputs), ev.Diags})
			if broke {
				serverBroke = true
			}
		}
	}
	res := run.Wait()
	if ctx.Err() != nil {
		return // a turn the end of the test cut off says nothing about the server
	}
	ms := float64(time.Since(began)) / float64(time.Millisecond)
	failed := res.Status != engine.StatusPassed || serverBroke
	samples.mu.Lock()
	defer samples.mu.Unlock()
	samples.problem = ""
	samples.turns = append(samples.turns, ms)
	samples.window = append(samples.window, ms)
	if failed {
		samples.failed++
		samples.winFail++
	}
	named := false
	for _, s := range steps {
		st := samples.step(s.id)
		st.ms = append(st.ms, s.ms)
		if s.failed {
			st.errors++
			samples.note(s.id, s.status, s.diags)
			named = true
		}
	}
	if failed && !named {
		samples.note("", 0, res.Diags)
	}
}

// serverError says whether a step's outputs hold a 5xx status.
func serverError(outputs map[string]any) bool { return answeredStatus(outputs) >= 500 }

// answeredStatus is the HTTP status in a step's outputs, 0 when there is none.
func answeredStatus(outputs map[string]any) int {
	switch v := outputs["status"].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

// failures are the most frequent ways the turns failed, the commonest first.
func (s *loadSamples) failures(names map[string]string) []LoadFailure {
	out := []LoadFailure{}
	for _, f := range s.why {
		one := *f
		one.Step = cmp.Or(names[f.Step], f.Step)
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b LoadFailure) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Step, b.Step), cmp.Compare(a.Reason, b.Reason))
	})
	return out[:min(len(out), maxLoadFailures)]
}

func (s *loadSamples) point(second, window float64) LoadPoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := LoadPoint{Second: second, VUs: s.live, Turns: len(s.turns), TotalError: s.failed}
	if window > 0 {
		p.PerSecond = float64(len(s.window)) / window
	}
	if len(s.window) > 0 {
		st := StatsOf(s.window, s.winFail)
		p.P95, p.ErrorRate = st.P95, st.ErrorRate()
	}
	s.window, s.winFail = nil, 0
	return p
}

func finishLoad(o LoadOptions, flow string, series []LoadPoint, s *loadSamples, names map[string]string, took time.Duration, cancelled bool) LoadResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := LoadResult{Env: o.Env, Flow: flow, VUs: o.VUs, Duration: took.Seconds(), Series: series, Cancelled: cancelled, Turns: StatsOf(s.turns, s.failed)}
	if res.Series == nil {
		res.Series = []LoadPoint{}
	}
	res.Steps = []LoadStep{}
	for _, id := range s.order {
		st := s.steps[id]
		res.Steps = append(res.Steps, LoadStep{ID: id, Name: cmp.Or(names[id], id), Stats: StatsOf(st.ms, st.errors)})
	}
	if res.Turns.Count == 0 {
		res.Problem = cmp.Or(s.problem, "no turn finished in time")
	}
	res.Failures = s.failures(names)
	res.Thresholds = []LoadVerdict{}
	ok := !cancelled && res.Turns.Count > 0
	for _, th := range o.Thresholds {
		stats := res.Turns
		if th.Step != "" {
			stats = LoadStats{}
			for _, st := range res.Steps {
				if st.ID == th.Step {
					stats = st.Stats
				}
			}
		}
		saw, unit := stats.Metric(th.Metric)
		verdict := LoadVerdict{Text: th.Text, Saw: saw, Unit: unit, Passed: stats.Count > 0 && saw < th.Max}
		ok = ok && verdict.Passed
		res.Thresholds = append(res.Thresholds, verdict)
	}
	if len(o.Thresholds) == 0 {
		ok = ok && res.Turns.Errors == 0
	}
	res.Passed = ok
	return res
}

// Metric is one of the numbers a threshold names, and its unit.
func (s LoadStats) Metric(name string) (float64, string) {
	switch name {
	case "avg":
		return s.Mean, "ms"
	case "p50":
		return s.P50, "ms"
	case "p90":
		return s.P90, "ms"
	case "p95":
		return s.P95, "ms"
	case "p99":
		return s.P99, "ms"
	case "max":
		return s.Max, "ms"
	}
	return s.ErrorRate(), "share"
}

// maps2 is a with b's entries on top, as a new map; nil when both are empty.
func maps2(a, b map[string]string) map[string]string {
	if len(a)+len(b) == 0 {
		return nil
	}
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// loadFlow is the flow a test runs: the draft when there is one, else the saved flow of the target.
func (fa Flows) loadFlow(t FlowTarget, o LoadOptions) (model.Flow, error) {
	if o.Draft != nil && t.Flow == "" {
		return *o.Draft, nil
	}
	_, flow, err := fa.w.flowFor(t)
	if err != nil {
		return model.Flow{}, err
	}
	if o.Draft != nil {
		return *o.Draft, nil
	}
	return flow, nil
}

// turnRun is what a run and a try have in common: events to drain and a result to wait for.
type turnRun interface {
	Events() <-chan engine.Event
	Wait() engine.RunResult
}

// startTurn starts one turn: a saved flow runs as one (with its draft, when it has one, and no report kept), a list
// that is no flow runs as a try, which keeps nothing.
func (fa Flows) startTurn(ctx context.Context, t FlowTarget, o LoadOptions, inputs map[string]string) (turnRun, error) {
	ro := RunOptions{Env: o.Env, Inputs: inputs, Overlay: o.Overlay, Trigger: "load", Purpose: engine.PurposeLoad, NoReport: true, Draft: o.Draft, Reach: o.Reach}
	if t.Flow == "" && o.Draft != nil {
		return fa.Try(ctx, t.Collection, *o.Draft, ro)
	}
	return fa.Run(ctx, t, ro)
}
