// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"log/slog"

	"github.com/githugt/flowi/app/internal/vm"
)

// SessionService keeps what carries over between sessions: the open tabs,
// and, when ui.keep_history is on, the run log and the response history.
type SessionService struct {
	app    *App
	store  *vm.SessionStore
	writer *vm.SessionWriter
	logger *slog.Logger
}

// newSessionService builds the service for the session. logger gets what could not be kept.
func newSessionService(a *App, logger *slog.Logger) *SessionService {
	s := &SessionService{app: a, store: vm.NewSessionStore(a.backend.SessionDir()), logger: logger}
	s.writer = vm.NewSessionWriter(func(err error) {
		logger.Warn("the session could not be kept", "Event", "SessionSaveProblem", "Error", err)
	})
	return s
}

// Restore brings back the last session's run log and response history (when
// ui.keep_history is on) and returns the tab rows to open (when
// ui.restore_tabs is on). Call it once the workspace tree has loaded.
func (s *SessionService) Restore() []string {
	restoreTabs, keepHistory := s.prefs()
	var tabs []string
	if restoreTabs {
		var err error
		if tabs, err = s.store.LoadTabs(); err != nil {
			s.logger.Warn("the last session's tabs could not be restored", "Event", "SessionRestoreProblem", "Error", err)
		}
	}
	if keepHistory {
		s.restoreHistory()
	} else if err := s.store.DropHistory(); err != nil {
		s.logger.Warn("the stored history could not be removed", "Event", "SessionRestoreProblem", "Error", err)
	}
	return nonNil(tabs)
}

func (s *SessionService) restoreHistory() {
	lines, lerr := s.store.LoadLog()
	items, herr := s.store.LoadHistory()
	for _, err := range []error{lerr, herr} {
		if err != nil {
			s.logger.Warn("the last session's history could not be restored", "Event", "SessionRestoreProblem", "Error", err)
		}
	}
	s.app.actor.Do(func() {
		s.app.log.Restore(lines)
		s.app.history.Restore(items)
		// Each send stores its own exchange (and the log); the other stored exchanges are not written again. The journal
		// holds the changes in order, so the writer's "newest write under a name wins" loses none of them.
		journal := vm.NewHistoryJournal(s.store)
		s.app.history.OnStore(func(ex vm.Exchange) {
			journal.Add(vm.StoredOf(ex))
			saved := append([]string(nil), s.app.log.Lines()...) // copied here: the writer runs on its own goroutine
			s.writer.Queue("history", func() error {
				first := journal.Flush()
				if err := s.store.SaveLog(saved); err != nil && first == nil {
					first = err
				}
				return first
			})
		})
		s.app.history.OnForget(func(keys []string) {
			journal.Remove(keys)
			s.writer.Queue("history", journal.Flush)
		}, func() {
			journal.Clear()
			s.writer.Queue("history", journal.Flush)
		})
	})
}

// ShowWelcome says whether the welcome page is what the window should open with: true on the first launch only.
// It marks the welcome as shown, so every later launch opens the home page. When the marker cannot be kept the
// answer is still true this once; the welcome page then comes back next launch, which is better than never.
func (s *SessionService) ShowWelcome() bool {
	shown, err := s.store.WelcomeShown()
	if err != nil {
		s.logger.Warn("the first-run marker could not be read", "Event", "SessionRestoreProblem", "Error", err)
		return false // an unreadable marker is not evidence of a first run
	}
	if shown {
		return false
	}
	if err := s.store.MarkWelcomeShown(); err != nil {
		s.logger.Warn("the first-run marker could not be kept", "Event", "SessionSaveProblem", "Error", err)
	}
	return true
}

// SaveTabs stores the rows of the open tabs.
func (s *SessionService) SaveTabs(rows []string) {
	s.writer.Queue("tabs", func() error { return s.store.SaveTabs(rows) })
}

// SaveTabGroups stores the groups of the open tabs, with the rows of each one's tabs.
func (s *SessionService) SaveTabGroups(groups []vm.TabGroup) {
	s.writer.Queue("tabgroups", func() error { return s.store.SaveTabGroups(groups) })
}

// RestoreTabGroups returns the groups of the last session's tabs, to put on the tabs that Restore brought back. It is
// empty when the tabs are not restored.
func (s *SessionService) RestoreTabGroups() []vm.TabGroup {
	if restoreTabs, _ := s.prefs(); !restoreTabs {
		return []vm.TabGroup{}
	}
	groups, err := s.store.LoadTabGroups()
	if err != nil {
		s.logger.Warn("the last session's tab groups could not be restored", "Event", "SessionRestoreProblem", "Error", err)
	}
	if groups == nil {
		return []vm.TabGroup{}
	}
	for i := range groups {
		groups[i].Rows = nonNil(groups[i].Rows)
	}
	return groups
}

func (s *SessionService) prefs() (restoreTabs, keepHistory bool) {
	r := s.app.backend.Settings("")
	if v, ok := r.Get("ui.restore_tabs"); ok {
		restoreTabs, _ = v.Value.(bool)
	}
	if v, ok := r.Get("ui.keep_history"); ok {
		keepHistory, _ = v.Value.(bool)
	}
	return restoreTabs, keepHistory
}
