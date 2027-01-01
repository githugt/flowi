// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// keptNotebookRuns is how many run records one notebook keeps; the oldest go first.
const keptNotebookRuns = 50

// notebookRunRecord is what is kept of a run of a notebook: how it ended, not what its blocks answered. The keys are
// those of a flow's report, so one reader reads both.
type notebookRunRecord struct {
	ID         string    `json:"id"`
	Env        string    `json:"env,omitempty"`
	Trigger    string    `json:"trigger"`
	Status     string    `json:"status"` // passed, failed or cancelled
	Note       string    `json:"note,omitempty"`
	Started    time.Time `json:"started"`
	DurationMS int64     `json:"duration_ms"`
}

// Runs lists the recorded runs of a notebook, newest first, at most limit of them (0: 50). A run is recorded when
// NotebookRunOptions.Trigger names who started it.
func (fa Notebooks) Runs(collection model.ID, name string, limit int) []RunSummary {
	if limit <= 0 {
		limit = maxFlowRuns
	}
	dir := fa.w.notebookRunsDir(collection, name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("the saved runs of a notebook could not be listed", "Event", "RunsListFailed", "Dir", dir, "Error", err)
		}
		return nil
	}
	var out []RunSummary
	for _, file := range newestRunFiles(entries) {
		if len(out) == limit {
			break
		}
		if s, ok := readRunSummary(filepath.Join(dir, file)); ok {
			out = append(out, s)
		}
	}
	return out
}

// notebookRunsDir is where the records of one notebook are kept. The name is escaped, so a notebook in a folder has
// one folder of records like any other.
func (w *Workspace) notebookRunsDir(collection model.ID, name string) string {
	return filepath.Join(w.Collections().DataDir(collection), "notebook-runs", url.PathEscape(name))
}

// moveNotebookRuns gives the records of a renamed notebook its new name. Records already kept under that name (of a
// notebook that was there before) stay beside them. A record that cannot be moved is logged and never stops a rename.
func (w *Workspace) moveNotebookRuns(collection model.ID, from, to string) {
	src, dst := w.notebookRunsDir(collection, from), w.notebookRunsDir(collection, to)
	entries, err := os.ReadDir(src)
	if errors.Is(err, fs.ErrNotExist) || src == dst {
		return
	}
	if err == nil {
		err = os.MkdirAll(dst, 0o700)
	}
	for _, file := range newestRunFiles(entries) {
		if err == nil {
			err = os.Rename(filepath.Join(src, file), filepath.Join(dst, file))
		}
	}
	if err != nil {
		slog.Warn("a notebook's saved runs could not be moved", "Event", "NotebookRunsNotMoved", "Dir", src, "Error", err)
		return
	}
	_ = os.Remove(src) // only an empty folder goes: on a system that ignores case it may be the new one
}

// newestRunFiles are the record files of a folder, newest first: run ids are ordered by time.
func newestRunFiles(entries []os.DirEntry) []string {
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	return names
}

// recordNotebookRun keeps a run of a notebook and drops the oldest records past keptNotebookRuns. A record that cannot
// be written is logged and never changes how the run went.
func (w *Workspace) recordNotebookRun(ctx context.Context, collection model.ID, run NotebookRun, o NotebookRunOptions, started time.Time) {
	rec := notebookRunRecord{ID: string(w.newID()), Env: o.Env, Trigger: o.Trigger, Status: "passed", Started: started, DurationMS: time.Since(started).Milliseconds()}
	switch {
	case ctx.Err() != nil:
		rec.Status = "cancelled"
	case run.Failed > 0:
		rec.Status, rec.Note = "failed", notebookNote(run)
	}
	dir := w.notebookRunsDir(collection, run.Name)
	if err := writeNotebookRun(dir, rec); err != nil {
		slog.Warn("a notebook's run could not be recorded", "Event", "NotebookRunNotRecorded", "Dir", dir, "Error", err)
	}
}

func writeNotebookRun(dir string, rec notebookRunRecord) error {
	data, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := store.Apply([]store.FileChange{{File: filepath.Join(dir, rec.ID+".json"), New: data}}); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	if files := newestRunFiles(entries); len(files) > keptNotebookRuns {
		for _, old := range files[keptNotebookRuns:] {
			if err := os.Remove(filepath.Join(dir, old)); err != nil {
				return fmt.Errorf("dropping an old record: %w", err)
			}
		}
	}
	return nil
}

// notebookNote says the first thing that did not pass, as its block says it under itself (already masked).
func notebookNote(run NotebookRun) string {
	if msgs := notebookOutcome(run).Messages; len(msgs) > 0 {
		return shortNote(msgs[0])
	}
	return ""
}

func shortNote(s string) string {
	const limit = 200
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}
