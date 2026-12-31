// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// LedgerEntry is one thing a saved run created and has not removed (or failed to remove), with the run it came from.
type LedgerEntry struct {
	Flow     model.ID
	FlowPath string
	FlowName string
	Run      string
	Env      string
	Started  time.Time
	// Index is the entry's place among what its run made, which names it to CleanUpOnly.
	Index int
	report.Resource
}

// Removable says the entry can be removed now: its values are in the saved run. One that held a secret was masked when
// the run was saved, so it could only be removed while the run was going.
func (e LedgerEntry) Removable() bool { return !e.Secret }

// Ledger lists what the saved runs of a collection created and did not remove, newest run first and in the order each
// run made them. A thing that was removed is not listed: it is in the run's own report.
func (fa Runs) Ledger(collection model.ID) ([]LedgerEntry, error) {
	root := filepath.Join(fa.w.Collections().DataDir(collection), "runs")
	flows, err := os.ReadDir(root)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil // nothing has run yet
		}
		return nil, fmt.Errorf("reading the saved runs: %w", err)
	}
	var out []LedgerEntry
	for _, d := range flows {
		if !d.IsDir() {
			continue
		}
		out = append(out, ledgerOfFlow(filepath.Join(root, d.Name()), model.ID(d.Name()))...)
	}
	slices.SortStableFunc(out, func(a, b LedgerEntry) int { return b.Started.Compare(a.Started) })
	return out, nil
}

func ledgerOfFlow(dir string, flow model.ID) []LedgerEntry {
	names, err := os.ReadDir(dir)
	if err != nil {
		return nil // the same leniency as Runs.List: a folder that cannot be read is a flow with no runs
	}
	var files []string
	for _, e := range names {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, e.Name())
		}
	}
	slices.Sort(files)
	slices.Reverse(files)
	var out []LedgerEntry
	for _, name := range files {
		// Every saved run is looked at, as a leftover can be old; only one that lists something is decoded.
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !bytes.Contains(data, []byte(`"resources"`)) {
			continue
		}
		run, ok := decodeRunResources(data)
		if !ok {
			continue
		}
		for i, r := range run.Resources {
			if r.State == report.ResourceCleaned {
				continue
			}
			out = append(out, LedgerEntry{Flow: flow, FlowPath: run.FlowPath, FlowName: run.FlowName, Run: run.ID, Env: run.Env, Started: run.Started, Index: i, Resource: r})
		}
	}
	return out
}

// savedResources is the part of a saved report the ledger reads.
type savedResources struct {
	ID        string            `json:"id"`
	FlowPath  string            `json:"flow_path"`
	FlowName  string            `json:"flow_name"`
	Env       string            `json:"env"`
	Overlay   string            `json:"overlay"`
	Started   time.Time         `json:"started"`
	Resources []report.Resource `json:"resources"`
}

func readRunResources(file string) (savedResources, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return savedResources{}, false
	}
	return decodeRunResources(data)
}

func decodeRunResources(data []byte) (savedResources, bool) {
	var run savedResources
	if json.Unmarshal(data, &run) != nil || run.ID == "" {
		return savedResources{}, false
	}
	return run, true
}

// CleanupResult is how removing what a run created went.
type CleanupResult struct {
	Removed int
	Failed  int
	// Skipped are the entries that could not be tried: their values hold a secret.
	Skipped int
	// Problems say, per entry, why one failed or was skipped: "label: reason".
	Problems []string
}

// CleanUp removes what the saved run created and has not removed: the pending and failed entries, the last made
// first, with the values the run saved, in the environment and with the overlay it ran with. Each entry's state in the saved run is updated,
// so the ledger shows what is left. An entry that held a secret is skipped and says so.
func (fa Runs) CleanUp(ctx context.Context, t FlowTarget, run string) (CleanupResult, error) {
	return fa.cleanUp(ctx, t, run, nil)
}

// CleanUpOnly is CleanUp for the entries whose Index is in only: the others stay in the ledger as they are. Naming
// none removes nothing.
func (fa Runs) CleanUpOnly(ctx context.Context, t FlowTarget, run string, only []int) (CleanupResult, error) {
	if len(only) == 0 {
		return CleanupResult{}, nil
	}
	return fa.cleanUp(ctx, t, run, only)
}

// cleanUp removes the entries in only, or every one that is left when only is nil.
func (fa Runs) cleanUp(ctx context.Context, t FlowTarget, run string, only []int) (CleanupResult, error) {
	w := fa.w
	if run == "" || strings.IndexFunc(run, func(r rune) bool { return !isIDRune(r) }) >= 0 {
		return CleanupResult{}, fmt.Errorf("%q is not a run id", run)
	}
	if t.Flow == "" || strings.IndexFunc(string(t.Flow), func(r rune) bool { return !isIDRune(r) }) >= 0 {
		return CleanupResult{}, fmt.Errorf("%q is not a flow id", t.Flow)
	}
	file := filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow), run+".json")
	saved, ok := readRunResources(file)
	if !ok {
		return CleanupResult{}, fmt.Errorf("the saved run %s could not be read", run)
	}
	requests := ledgerRequestPaths(w.Collections().List(), t.Collection)
	todo := cleanupTodo(saved.Resources, requests).named(only)
	var res CleanupResult
	for _, i := range todo.gone {
		saved.Resources[i].State, saved.Resources[i].Detail = report.ResourceFailed, "the collection no longer has the request "+saved.Resources[i].Request
		res.Failed++
		res.Problems = append(res.Problems, saved.Resources[i].Label+": "+saved.Resources[i].Detail)
	}
	for _, i := range todo.skip {
		saved.Resources[i].Detail = "its values held a secret, or it had headers, and a saved run keeps neither"
		res.Skipped++
		res.Problems = append(res.Problems, saved.Resources[i].Label+": "+saved.Resources[i].Detail)
	}
	if len(todo.run) > 0 {
		states, err := fa.runCleanups(ctx, t.Collection, saved, todo.run, requests)
		if err != nil {
			return res, err
		}
		for k, i := range todo.run {
			r := &saved.Resources[i]
			r.State, r.Detail = states[k].state, states[k].detail
			if r.State == report.ResourceCleaned {
				res.Removed++
				continue
			}
			res.Failed++
			res.Problems = append(res.Problems, r.Label+": "+r.Detail)
		}
	}
	return res, writeResources(file, saved.Resources)
}

type todoList struct{ run, skip, gone []int }

// named keeps the entries in only; all of them when only is nil.
func (t todoList) named(only []int) todoList {
	if only == nil {
		return t
	}
	other := func(i int) bool { return !slices.Contains(only, i) }
	return todoList{run: slices.DeleteFunc(t.run, other), skip: slices.DeleteFunc(t.skip, other), gone: slices.DeleteFunc(t.gone, other)}
}

// ledgerRequestPaths maps the path of each request of a collection to its id.
func ledgerRequestPaths(all []model.Collection, id model.ID) map[string]model.ID {
	out := map[string]model.ID{}
	for _, c := range all {
		if c.Manifest.ID != id {
			continue
		}
		for _, r := range c.Requests {
			out[r.Path] = r.ID
		}
	}
	return out
}

// cleanupTodo picks the entries to remove, last made first; those that cannot be (a secret); and those whose request
// the collection has lost since the run.
func cleanupTodo(all []report.Resource, requests map[string]model.ID) todoList {
	var t todoList
	for i := len(all) - 1; i >= 0; i-- {
		switch {
		case all[i].State == report.ResourceCleaned:
		case all[i].Secret:
			t.skip = append(t.skip, i)
		case requests[all[i].Request] == "":
			t.gone = append(t.gone, i)
		default:
			t.run = append(t.run, i)
		}
	}
	return t
}

type cleanupState struct{ state, detail string }

// runCleanups sends the removals as one draft flow, in order, each step waiting for the one before so that a thing made
// from another goes first. A step that fails does not stop the ones after it: the rest are still worth removing.
func (fa Runs) runCleanups(ctx context.Context, collection model.ID, saved savedResources, idx []int, requests map[string]model.ID) ([]cleanupState, error) {
	draft := model.Flow{Meta: model.Meta{Name: "Remove what " + saved.FlowName + " created"}}
	for k, i := range idx {
		r := saved.Resources[i]
		n := model.Node{ID: fmt.Sprintf("c%d", k), Type: "request", Name: r.Label, Request: &model.RequestCall{Request: model.Ref{ID: requests[r.Request], Path: r.Request}, With: keyValues(r.With), Removal: true},
			OnError: "continue"}
		if k > 0 {
			n.Needs = []string{fmt.Sprintf("c%d", k-1)}
		}
		draft.Nodes = append(draft.Nodes, n)
	}
	run, err := fa.w.Flows().Try(ctx, collection, draft, RunOptions{Env: saved.Env, Overlay: saved.Overlay, Trigger: "cleanup", Purpose: engine.PurposeCleanup})
	if err != nil {
		return nil, err
	}
	for range run.Events() { // the run blocks on a full buffer
	}
	res := run.Wait()
	states := make([]cleanupState, len(idx))
	for k := range idx {
		states[k] = cleanupState{state: report.ResourceFailed, detail: "the removal did not run"}
		for _, n := range res.Report.Nodes {
			if n.ID == fmt.Sprintf("c%d", k) && n.Status == string(engine.StatusPassed) {
				states[k] = cleanupState{state: report.ResourceCleaned}
			} else if n.ID == fmt.Sprintf("c%d", k) {
				states[k].detail = nodeProblem(n)
			}
		}
	}
	return states, nil
}

func nodeProblem(n report.Node) string {
	for _, d := range n.Diagnostics {
		if d.Message != "" {
			return d.Message
		}
	}
	return "the request did not succeed"
}

func keyValues(m map[string]string) []model.KeyValue {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]model.KeyValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, model.KeyValue{Key: k, Value: m[k]})
	}
	return out
}

// writeResources replaces the resources of a saved report and leaves every other field as it was, so a report written by
// a newer version loses nothing here.
func writeResources(file string, resources []report.Resource) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fmt.Errorf("reading the saved run: %w", err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("reading the saved run: %w", err)
	}
	if doc["resources"], err = json.Marshal(resources); err != nil {
		return err
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return fmt.Errorf("saving the ledger: %w", err)
	}
	if err := os.Rename(tmp, file); err != nil {
		_ = os.Remove(tmp) // best effort: a leftover temp file is harmless
		return fmt.Errorf("saving the ledger: %w", err)
	}
	return nil
}
