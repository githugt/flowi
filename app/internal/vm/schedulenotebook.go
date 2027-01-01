// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"fmt"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// ScheduledNotebooksBackend is what the schedules that run a notebook use of the workspace. Its methods read and write
// files and send requests: call them only through a Worker.
type ScheduledNotebooksBackend interface {
	NotebookList(collection model.ID) ([]flowi.NotebookInfo, error)
	// NotebookRuns lists the recorded runs of a notebook, newest first.
	NotebookRuns(collection model.ID, name string, limit int) []flowi.RunSummary
	// RunNotebook runs a saved notebook in env ("" the default), records how it ended as a run started in the app, and
	// writes nothing to its file.
	RunNotebook(ctx context.Context, collection model.ID, name, env string) (flowi.NotebookRun, error)
}

// NotebookOption is a notebook a schedule can run.
type NotebookOption struct {
	Collection   string
	CollectionID model.ID
	Name         string
}

// Label is the notebook as the screens name it: "Collection › name".
func (n NotebookOption) Label() string { return n.Collection + " › " + n.Name }

// NotebookOptionsOf lists the notebooks of the collections. A collection whose folder cannot be read has none to show.
func NotebookOptionsOf(b ScheduledNotebooksBackend, cols []model.Collection) []NotebookOption {
	var out []NotebookOption
	for _, c := range cols {
		list, err := b.NotebookList(c.Manifest.ID)
		if err != nil {
			continue
		}
		for _, n := range list {
			out = append(out, NotebookOption{Collection: c.Manifest.Name, CollectionID: c.Manifest.ID, Name: n.Name})
		}
	}
	return out
}

// MatchNotebookIn is the index of the notebook a schedule runs, found as the library finds it: by its name, in the
// collection the schedule names (by name or id), or in any. -1 when none matches, or when several do.
func MatchNotebookIn(notebooks []NotebookOption, x model.Schedule) int {
	found, at := 0, -1
	for i, n := range notebooks {
		inCollection := x.Collection == "" || x.Collection == n.Collection || x.Collection == string(n.CollectionID)
		if inCollection && n.Name == x.Notebook {
			found, at = found+1, i
		}
	}
	if found != 1 {
		return -1
	}
	return at
}

// notebookStanding is where a schedule of a notebook stands: how the notebook's newest run went. There is nothing to
// check ahead of time, since each block names what it needs.
func notebookStanding(b ScheduledNotebooksBackend, sc model.Schedule, notebooks []NotebookOption, now time.Time) ScheduleStanding {
	st := ScheduleStanding{Name: sc.Name, Disabled: sc.Disabled, Env: sc.Env, Notebook: NotebookOption{Name: sc.Notebook}}
	i := MatchNotebookIn(notebooks, sc)
	if i < 0 {
		return st
	}
	st.Notebook, st.Found = notebooks[i], true
	runs := b.NotebookRuns(st.Notebook.CollectionID, st.Notebook.Name, 0)
	st.Last = newestRun(runs, sc.Env, now)
	st.History = runHistory(runs, sc.Env, now)
	st.Runs = runMarks(runs, sc.Env, now)
	return st
}

// Notebooks are the notebooks of every mounted collection, as read with the list of schedules.
func (s *Schedules) Notebooks() []NotebookOption { return s.notebooks }

// NotebookRunning says the notebook of the schedule called name is running because Run now was pressed.
func (s *Schedules) NotebookRunning(name string) bool { return s.running[name] }

// RunNotebookNow runs the notebook of the schedule called name once, by hand, in the schedule's environment. It returns
// at once: the schedules read as changed when it starts and again when it ends, and Err says why it could not run. The
// run does not hold up a save or a removal.
func (s *Schedules) RunNotebookNow(name string) error {
	sched, ok := s.Find(name)
	if !ok {
		return fmt.Errorf("there is no schedule called %q", name)
	}
	i := MatchNotebookIn(s.notebooks, sched)
	if i < 0 {
		return fmt.Errorf("the notebook of %s cannot be found, so it cannot run", name)
	}
	if s.running[name] {
		return fmt.Errorf("%s is already running", name)
	}
	if s.running == nil {
		s.running = map[string]bool{}
	}
	s.running[name] = true
	s.onChange.fire()
	target := s.notebooks[i]
	ended := func(err error) {
		delete(s.running, name)
		s.change(func() error { return err }, nil)
	}
	RunFail(s.w, func() error {
		_, err := s.b.RunNotebook(context.Background(), target.CollectionID, target.Name, sched.Env)
		return err
	}, ended, ended)
	return nil
}
