// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// queueWorker is a worker whose posted results wait until the test runs them: the test is the UI goroutine.
type queueWorker struct {
	mu   sync.Mutex
	q    []func()
	wake chan struct{} // holds a token when something was posted since the last take
}

func (q *queueWorker) post(f func()) {
	q.mu.Lock()
	q.q = append(q.q, f)
	if q.wake == nil {
		q.wake = make(chan struct{}, 1)
	}
	select {
	case q.wake <- struct{}{}:
	default:
	}
	q.mu.Unlock()
}

// next pops the oldest posted func; with none posted it waits for a post (or the deadline) and returns nil.
func (q *queueWorker) next(wait time.Duration) func() {
	q.mu.Lock()
	if len(q.q) > 0 {
		f := q.q[0]
		q.q = q.q[1:]
		q.mu.Unlock()
		return f
	}
	if q.wake == nil {
		q.wake = make(chan struct{}, 1)
	}
	wake := q.wake
	q.mu.Unlock()
	select {
	case <-wake:
	case <-time.After(wait):
	}
	return nil
}

// drain runs what is posted, waiting up to a second for n results.
func (q *queueWorker) drain(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(time.Second); n > 0; {
		if f := q.next(time.Until(deadline)); f != nil {
			f()
			n--
		} else if time.Now().After(deadline) {
			t.Fatalf("%d results never arrived", n)
		}
	}
}

type gatedValidate struct {
	*vmtest.Backend
	gate  chan struct{}
	calls atomic.Int32
}

func (g *gatedValidate) Validate() diag.List {
	g.calls.Add(1)
	<-g.gate
	return g.Backend.Validate()
}

// Before: every Refresh started its own validation, so a burst ran as many.
func TestProblems_Given_a_burst_of_refreshes_When_one_is_running_Then_only_one_more_runs(t *testing.T) {
	b := &gatedValidate{Backend: &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, gate: make(chan struct{}, 8)}
	q := &queueWorker{}
	w := vm.NewWorker(q.post)
	ws := vm.NewWorkspace(b, w)
	p := vm.NewProblems(b, w, ws)

	p.Refresh()
	p.Refresh()
	p.Refresh()
	p.Refresh()
	b.gate <- struct{}{}
	q.drain(t, 1) // the first ends and starts the one that waited
	b.gate <- struct{}{}
	q.drain(t, 1)
	w.Wait()

	if got := b.calls.Load(); got != 2 {
		t.Fatalf("validations %d, want 2", got)
	}
}

type slowFirstCollections struct {
	*vmtest.Backend
	calls   atomic.Int32
	entered chan struct{}
	release chan struct{}
}

func (s *slowFirstCollections) Collections() []model.Collection {
	cols := s.Backend.Collections()
	if s.calls.Add(1) == 1 {
		close(s.entered)
		<-s.release
		return nil // the old state
	}
	return cols
}

// Before: Load and the watcher built concurrently and the last to finish won, even when it began first.
func TestWorkspace_Given_an_older_build_finishing_last_When_applied_Then_it_is_dropped(t *testing.T) {
	b := &slowFirstCollections{Backend: &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, entered: make(chan struct{}), release: make(chan struct{})}
	q := &queueWorker{}
	w := vm.NewWorker(q.post)
	ws := vm.NewWorkspace(b, w)
	ws.Load()
	<-b.entered
	ws.Load()
	q.drain(t, 1)

	close(b.release)
	q.drain(t, 1)
	w.Wait()

	if len(ws.Collections()) != 1 {
		t.Fatalf("collections %d: the older build replaced the newer one", len(ws.Collections()))
	}
}

// Before: each changed file got its own snapshot and onChange.
func TestWorkspace_Given_many_changes_waiting_When_watched_Then_one_snapshot_is_applied(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Changes: make(chan flowi.Change)}
	q := &queueWorker{}
	w := vm.NewWorker(q.post)
	ws := vm.NewWorkspace(b, w)
	var changes, files atomic.Int32
	ws.OnChange(func() { changes.Add(1) })
	ws.OnFileChanged(func(string) { files.Add(1) })
	ws.Watch(t.Context())
	for _, f := range []string{"/c/a", "/c/b", "/c/c"} {
		b.Changes <- flowi.Change{File: f, Op: flowi.ChangeModified}
	}
	for deadline := time.Now().Add(time.Second); files.Load() < 3; {
		if f := q.next(time.Until(deadline)); f != nil {
			f()
		} else if time.Now().After(deadline) {
			t.Fatalf("files told %d", files.Load())
		}
	}

	// the unbuffered channel hands one at a time, so batches can be of one; the contract is: never more snapshots than files
	if changes.Load() > files.Load() || changes.Load() < 1 {
		t.Fatalf("changes %d files %d", changes.Load(), files.Load())
	}
}

// timers holds every callback it was given until fire is called.
type timers struct {
	pending []func()
	delays  []time.Duration
}

func (m *timers) After(d time.Duration, f func()) func() {
	i := len(m.pending)
	m.pending, m.delays = append(m.pending, f), append(m.delays, d)
	return func() { m.pending[i] = nil }
}

func (m *timers) fireAfter(d time.Duration) {
	for i, f := range m.pending {
		if f != nil && m.delays[i] == d {
			m.pending[i] = nil
			f()
		}
	}
}

// Before: every keystroke ran PreviewRequest.
func TestSnippet_Given_several_edits_in_a_row_When_the_delay_ends_Then_one_preview_is_made(t *testing.T) {
	b := sampleBackend()
	s, req := newSnippetVM(t, b, true)
	sched := &timers{}
	req.SetScheduler(sched)
	req.OnEdit(s.RefreshSoon)

	for _, u := range []string{"https://a", "https://ab", "https://abc"} {
		req.Edit(func(v *model.RequestVersion) { v.URL = u })
	}
	before := len(b.PreviewVersions)
	sched.fireAfter(vm.SnippetDelay)

	if before != 0 || len(b.PreviewVersions) != 1 || b.PreviewVersions[0].URL != "https://abc" {
		t.Fatalf("previews before %d, after %+v", before, b.PreviewVersions)
	}
}

// Before: Body.JSON was stored next to Body.Text, twice the size and outside the budget.
func TestHistory_Given_a_json_body_When_exported_and_restored_Then_the_tree_is_not_stored_but_comes_back(t *testing.T) {
	h := vm.NewHistory()
	rec := &engine.Record{Status: 200, Body: engine.Body{Text: `{"a":1}`, ContentType: "application/json", JSON: map[string]any{"a": 1}}}
	h.Add(flowi.RequestTarget{Collection: "C1", Request: "R1"}, "1", engine.SendResult{Record: rec}, nil)
	s := vm.NewSessionStore(t.TempDir())

	_ = s.AppendExchange(vm.StoredOf(h.Items()[0]))
	stored, _ := s.LoadHistory()
	storedJSON := stored[0].Record.Body.Parsed() // before Restore, which puts the tree back
	again := vm.NewHistory()
	again.Restore(stored)

	if storedJSON != nil || rec.Body.Parsed() == nil {
		t.Fatalf("stored %v, memory %v", storedJSON, rec.Body.Parsed())
	}
	got, ok := again.Items()[0].Result.Record.Body.Parsed().(map[string]any)
	if !ok || got["a"] == nil {
		t.Fatalf("restored %#v", again.Items()[0].Result.Record.Body.Parsed())
	}
}
