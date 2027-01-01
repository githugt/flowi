// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// fakeRuntime records what nodes ask for and answers from scripts.
type fakeRuntime struct {
	mu sync.Mutex

	stopped bool
	// close steps: the connections that are open, the names asked to close that were, and how often all was asked
	openConns   []string
	closedConns []string
	closedAll   int
	// loop control: what was asked, whether the step sits outside any loop, and whether the enclosing turn ended
	ended       []string
	outsideLoop bool
	turnEnded   bool
	now         time.Time
	laneStep    time.Duration // Now advances by this per lane run

	lanes     [][]Lane
	laneOpts  []LaneOptions
	laneReply func(call int, lanes []Lane) []LaneResult

	requests   []RequestCall
	requestOut Outcome
	subflows   []map[string]any
	subflowOut Outcome
	https      []HTTPCall
	httpOut    HTTPResult
	background []HTTPCall

	sleeps   []time.Duration
	sleepErr error
	random   time.Duration

	reports map[string]report.Run
	files   []string
	written map[string][]byte
	fileErr error

	schemaOut map[string]SchemaCheck

	destinations []ResolvedDestination
	cleanups     []Cleanup // what RegisterCleanup was given
	noRequest    bool      // RegisterCleanup refuses: the request is not in the collection
	fuzz         FuzzSubject
	fuzzErr      error
	requestFor   func(RequestCall) Outcome // when set, answers each request
}

func (f *fakeRuntime) StepLabel(id string) string { return id }

func (f *fakeRuntime) CheckSchema(step string) SchemaCheck { return f.schemaOut[step] }

func newFakeRuntime() *fakeRuntime {
	return &fakeRuntime{now: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC), reports: map[string]report.Run{}, written: map[string][]byte{}}
}

func (f *fakeRuntime) Lanes(_ context.Context, lanes []Lane, o LaneOptions) []LaneResult {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := len(f.lanes)
	f.lanes = append(f.lanes, lanes)
	f.laneOpts = append(f.laneOpts, o)
	f.now = f.now.Add(f.laneStep)
	if f.laneReply != nil {
		return f.laneReply(call, lanes)
	}
	out := make([]LaneResult, len(lanes))
	for i := range out {
		out[i] = LaneResult{Status: StatusPassed}
	}
	return out
}

func (f *fakeRuntime) Request(_ context.Context, c RequestCall) Outcome {
	f.mu.Lock()
	f.requests = append(f.requests, c)
	f.mu.Unlock()
	if f.requestFor != nil {
		return f.requestFor(c)
	}
	return f.requestOut
}

func (f *fakeRuntime) Destinations() []ResolvedDestination { return f.destinations }

func (f *fakeRuntime) ResolveRequest(path string) (model.Ref, bool) {
	if f.noRequest {
		return model.Ref{}, false
	}
	return model.Ref{ID: model.ID("id-" + path), Path: path}, true
}

func (f *fakeRuntime) ReadFile(dir, name string) ([]byte, error) { return f.written[dir+"/"+name], nil }

func (f *fakeRuntime) RegisterCleanup(c Cleanup) bool {
	if f.noRequest {
		return false
	}
	f.cleanups = append(f.cleanups, c)
	return true
}

func (f *fakeRuntime) Approve(context.Context, Approval) (bool, string) { return true, "" }

func (f *fakeRuntime) FuzzSubject(context.Context, RequestCall) (FuzzSubject, error) {
	return f.fuzz, f.fuzzErr
}

func (f *fakeRuntime) Subflow(_ context.Context, _ model.Ref, inputs map[string]any) Outcome {
	f.subflows = append(f.subflows, inputs)
	return f.subflowOut
}

func (f *fakeRuntime) HTTP(_ context.Context, c HTTPCall) HTTPResult {
	f.https = append(f.https, c)
	return f.httpOut
}

func (f *fakeRuntime) Background(_ string, c HTTPCall) { f.background = append(f.background, c) }

func (f *fakeRuntime) Sleep(_ context.Context, d time.Duration) error {
	f.sleeps = append(f.sleeps, d)
	f.now = f.now.Add(d)
	return f.sleepErr
}

// CloseConnections records the names it was asked to close; the names in open are the ones that were open.
func (f *fakeRuntime) CloseConnections(names []string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var missing []string
	for _, name := range names {
		if slices.Contains(f.openConns, name) {
			f.closedConns = append(f.closedConns, name)
		} else {
			missing = append(missing, name)
		}
	}
	return missing
}

func (f *fakeRuntime) CloseAllConnections() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closedAll++
	return len(f.openConns)
}

func (f *fakeRuntime) StopRun() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopped = true
}

func (f *fakeRuntime) Stopped() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopped
}

func (f *fakeRuntime) EndIteration() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, "next")
	return !f.outsideLoop
}

func (f *fakeRuntime) LeaveLoop() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ended = append(f.ended, "leave")
	return !f.outsideLoop
}

func (f *fakeRuntime) IterationEnded() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.turnEnded
}

func (f *fakeRuntime) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fakeRuntime) RandomDuration(lo, _ time.Duration) time.Duration {
	if f.random != 0 {
		return f.random
	}
	return lo
}

func (f *fakeRuntime) Report(of string) (report.Run, bool) {
	r, ok := f.reports[of]
	return r, ok
}

func (f *fakeRuntime) WriteFile(dir, name string, data []byte, appendTo bool) (string, error) {
	if f.fileErr != nil {
		return "", f.fileErr
	}
	key := dir + "/" + name
	if appendTo {
		f.written[key] = append(f.written[key], data...)
	} else {
		f.written[key] = data
	}
	f.files = append(f.files, key)
	return key, nil
}
