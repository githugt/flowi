// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Ledger is the library's list of what saved runs created and did not remove, and the way to remove it.
type Ledger interface {
	Ledger(collection model.ID) ([]flowi.LedgerEntry, error)
	CleanUpOnly(ctx context.Context, t flowi.FlowTarget, run string, only []int) (flowi.CleanupResult, error)
}

// WithLedger lets the window list and remove what runs left behind.
func WithLedger(l Ledger) Option {
	return func(o *appOptions) { o.ledger = l }
}

var errNoLedger = errors.New("the resource ledger is not available here")

// cleanTimeout bounds one run's removals: each is an HTTP call, and a service that does not answer must not hold the screen.
const cleanTimeout = 2 * time.Minute

// LedgerEntryView is one thing a run created and did not remove.
type LedgerEntryView struct {
	// Index names the entry to Clean among what its run made.
	Index   int    `json:"index"`
	Label   string `json:"label"`
	Request string `json:"request"`
	// With are the values the removal is sent with, as "id=o-7, kind=order": masked text, as the saved run holds it.
	With      string `json:"with"`
	State     string `json:"state"` // pending or failed
	Detail    string `json:"detail"`
	Removable bool   `json:"removable"`
}

// LedgerRunView is the leftovers of one run.
type LedgerRunView struct {
	Run      string            `json:"run"`
	Flow     string            `json:"flow"` // the flow's id, to name it in Clean
	FlowName string            `json:"flowName"`
	Env      string            `json:"env"`
	At       string            `json:"at"`  // when the run started, in local time as "2006-01-02 15:04"
	Ago      string            `json:"ago"` // the same as "2 h ago"
	Entries  []LedgerEntryView `json:"entries"`
	// Removable says at least one entry can be sent again.
	Removable bool `json:"removable"`
}

// LedgerScopeView is the leftovers of one collection.
type LedgerScopeView struct {
	Scope string          `json:"scope"`
	Label string          `json:"label"`
	Runs  []LedgerRunView `json:"runs"`
	// Error is why the ledger could not be read ("" when it could).
	Error string `json:"error"`
}

// LedgerView is the Ledger screen.
type LedgerView struct {
	Scopes []LedgerScopeView `json:"scopes"`
}

// LedgerCleanView is how removing a run's leftovers went.
type LedgerCleanView struct {
	Removed  int      `json:"removed"`
	Failed   int      `json:"failed"`
	Skipped  int      `json:"skipped"`
	Problems []string `json:"problems"`
	Error    string   `json:"error"`
}

// LedgerService lists what runs created and did not remove, and removes it.
type LedgerService struct{ app *App }

func newLedgerService(a *App) *LedgerService { return &LedgerService{app: a} }

// State reads the saved runs of every collection. Runs finish while the screen is open, so the screen asks again; there
// is no event for it.
func (s *LedgerService) State() LedgerView {
	v := LedgerView{Scopes: []LedgerScopeView{}}
	if s.app.ledger == nil {
		return v
	}
	var cols []model.Collection
	s.app.actor.Do(func() { cols = s.app.workspace.Collections() })
	for _, c := range cols {
		if c.Manifest.Name == "" || strings.HasPrefix(string(c.Manifest.ID), "scratch") {
			continue
		}
		scope := LedgerScopeView{Scope: string(c.Manifest.ID), Label: c.Manifest.Name, Runs: []LedgerRunView{}}
		entries, err := s.app.ledger.Ledger(c.Manifest.ID)
		if err != nil {
			scope.Error = vm.ErrorText(err)
		}
		scope.Runs = ledgerRuns(entries, time.Now())
		v.Scopes = append(v.Scopes, scope)
	}
	return v
}

// ledgerRuns groups entries by run, keeping the order they came in (newest run first).
func ledgerRuns(entries []flowi.LedgerEntry, now time.Time) []LedgerRunView {
	runs := []LedgerRunView{}
	at := map[string]int{}
	for _, e := range entries {
		i, ok := at[e.Run]
		if !ok {
			i = len(runs)
			at[e.Run] = i
			runs = append(runs, LedgerRunView{Run: e.Run, Flow: string(e.Flow), FlowName: nameOrPath(e), Env: e.Env, At: e.Started.Local().Format("2006-01-02 15:04"), Ago: vm.AgoWords(e.Started, now), Entries: []LedgerEntryView{}})
		}
		runs[i].Entries = append(runs[i].Entries, LedgerEntryView{
			Index: e.Index, Label: e.Label, Request: e.Request, With: withText(e.With), State: e.State, Detail: e.Detail, Removable: e.Removable(),
		})
		runs[i].Removable = runs[i].Removable || e.Removable()
	}
	return runs
}

func nameOrPath(e flowi.LedgerEntry) string {
	if e.FlowName != "" {
		return e.FlowName
	}
	return e.FlowPath
}

// withText is the values of a removal as one line, in key order.
func withText(m map[string]string) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

// Clean removes the chosen entries of one run, the last made first. It blocks until the removals are sent or time runs
// out.
func (s *LedgerService) Clean(scope, flow, run string, only []int) LedgerCleanView {
	if s.app.ledger == nil {
		return LedgerCleanView{Error: errNoLedger.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), cleanTimeout)
	defer cancel()
	got, err := s.app.ledger.CleanUpOnly(ctx, flowi.FlowTarget{Collection: model.ID(scope), Flow: model.ID(flow)}, run, only)
	if err != nil {
		return LedgerCleanView{Error: vm.ErrorText(err)}
	}
	return LedgerCleanView{Removed: got.Removed, Failed: got.Failed, Skipped: got.Skipped, Problems: nonNil(got.Problems)}
}
