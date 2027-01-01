// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"slices"

	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// Review tells what changed in the collection since the last git commit, in the terms of the app: for each
// request, flow, environment or authentication that was added, changed or deleted, the fields that differ, who uses
// it and what would break, and any text that looks like a credential about to be committed. Nothing is written, to the
// repository or to the collection: git is only asked to list and to read (see changes.ExecGit).
//
// A collection in no repository is changes.ErrNotRepository, and a machine without git changes.ErrGitUnavailable; both
// say there is nothing to review.
//
// Before: the only trace of git in the app was the branch name. What had changed, what it affected and whether it was
// safe to commit meant leaving the app and reading YAML diffs.
func (fa Changes) Review(ctx context.Context, collection model.ID) (changes.Report, error) {
	w := fa.w

	return w.Changes().ReviewWith(ctx, collection, changes.ExecGit{})
}

// ReviewWith is Changes.Review reading the repository through g, for a caller that has its own way to ask git.
func (fa Changes) ReviewWith(ctx context.Context, collection model.ID, g changes.Git) (changes.Report, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	others := slices.Clone(w.collections)
	schedules := slices.Clone(w.model.Schedules)
	w.mu.RUnlock()
	if !ok {
		return changes.Report{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	// A store of its own, so reading the last commit's copy leaves no trace in the one the workspace diagnoses with.
	st := store.New(w.codec)
	st.SetRunning(w.opts.Version)
	return changes.Review(ctx, c.Root, changes.Options{
		Git:       g,
		Load:      st.Load,
		Known:     &c,
		Others:    others,
		Contracts: w.contracts(),
		Schedules: w.resolvedSchedules(schedules),
		Reads:     reviewReads,
	})
}

// resolvedSchedules pairs each schedule with the flow it runs; one whose flow cannot be found is left out.
func (w *Workspace) resolvedSchedules(list []model.Schedule) []changes.Schedule {
	var out []changes.Schedule
	for _, s := range list {
		if s.Notebook != "" {
			continue // the review reads flows; a notebook's schedule names none
		}
		t, err := w.Schedules().Resolve(s)
		if err != nil {
			continue // a schedule with no flow runs nothing, and validation says so
		}
		out = append(out, changes.Schedule{Name: s.Name, Cron: s.Cron, Disabled: s.Disabled, Flow: t.Flow, Collection: t.Collection})
	}
	return out
}

// reviewReads adapts VariableReadsOf to what the review asks for.
func reviewReads(c model.Collection) []changes.Reader {
	var out []changes.Reader
	for _, r := range VariableReadsOf(c) {
		if r.Namespace == ReadSecret {
			continue
		}
		out = append(out, changes.Reader{Namespace: r.Namespace, Name: r.Name, Kind: r.Kind, Owner: r.Owner, Guarded: r.Guarded})
	}
	return out
}
