// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// LogLine is a line of the run log.
type LogLine struct {
	At      string `json:"at"`
	Level   string `json:"level"` // INFO, WARN, ERROR
	Step    string `json:"step"`
	Message string `json:"message"`
	Tone    string `json:"tone"`             // none, pending, success, redirect, client, server, cancelled
	Flow    string `json:"flow,omitempty"`   // the flow's tree node, when the line is about one of its steps
	StepID  string `json:"stepId,omitempty"` // that step's id, to select it when the line is clicked
}

// LogSection is the lines of one send.
type LogSection struct {
	Title string    `json:"title"`
	Lines []LogLine `json:"lines"`
}

// ProblemRow is a row of the Problems panel.
type ProblemRow struct {
	Severity string `json:"severity"` // error or warning
	Code     string `json:"code"`
	Message  string `json:"message"`
	Where    string `json:"where"`
	Node     string `json:"node,omitempty"` // the row to open on click
	// Ignore says what the problem can be ignored by; absent for one that cannot be ignored (an error, or what a send
	// reported).
	Ignore *ProblemIgnore `json:"ignore,omitempty"`
}

// ProblemIgnore is what a problem can be ignored by: its file, its whole collection, or its host.
type ProblemIgnore struct {
	Collection string `json:"collection"`
	Name       string `json:"name"` // the collection's name
	File       string `json:"file"` // relative to the collection
	Kind       string `json:"kind"` // request, flow, description or file
	Host       string `json:"host,omitempty"`
}

// HistoryItem is an exchange of this session.
type HistoryItem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	At    string `json:"at"`
	Node  string `json:"node"` // the request it belongs to
	// Detail is how long it took and how big it was ("340 ms · 1.2 kB"), "" when the record does not say.
	Detail string `json:"detail"`
}

// Panels is the state of the footer panels: run log, problems, history.
type Panels struct {
	Log      []LogSection  `json:"log"`
	Problems []ProblemRow  `json:"problems"`
	Summary  string        `json:"summary"`
	History  []HistoryItem `json:"history"`
	// Opening says what went wrong when the workspace opened ("" when
	// nothing did); the rows are among Problems.
	Opening string `json:"opening"`
}

// toneName is the name the window knows a tone by ("" for one it does not). A switch, not a map built per log line.
func toneName(t vm.Tone) string {
	switch t {
	case vm.ToneNone:
		return "none"
	case vm.TonePending:
		return "pending"
	case vm.ToneSuccess:
		return "success"
	case vm.ToneRedirect:
		return "redirect"
	case vm.ToneClientError:
		return "client"
	case vm.ToneServerError:
		return "server"
	case vm.ToneCancelled:
		return "cancelled"
	}
	return ""
}

// PanelsService is the run log, the problems and the response history.
type PanelsService struct{ app *App }

// newPanelsService builds the service for the footer panels.
func newPanelsService(a *App) *PanelsService {
	s := &PanelsService{app: a}
	// The events carry the whole panel state: the panels are small, and a
	// run log of 5000 lines is cut to the newest sections.
	// Throttled to about 30 Hz, latest wins: every log line of a run changes the log.
	t := newThrottle(a.actor, panelsEmitEvery, func() { a.emit("panels", s.state()) })
	changed := t.Call
	a.log.OnChange(changed)
	a.history.OnChange(changed)
	a.problems.OnChange(changed)
	return s
}

// State is what the footer panels show now.
func (s *PanelsService) State() Panels {
	var p Panels
	s.app.actor.Do(func() { p = s.state() })
	return p
}

// RefreshProblems validates the workspace again.
func (s *PanelsService) RefreshProblems() { s.app.actor.Do(s.app.problems.Refresh) }

// IgnoreProblem stops a collection telling about a problem: every problem with code in the collection, or only in file
// (relative to the collection), or only about host. The workspace is read again so the lists follow at once.
func (s *PanelsService) IgnoreProblem(collection, code, file, host string) error {
	if err := s.app.backend.IgnoreProblem(model.ID(collection), flowi.IgnoreRule{Code: diag.Code(code), File: file, Host: host}); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.app.actor.Do(func() {
		s.app.problems.InvalidateIgnored()
		s.app.problems.DropRun(model.ID(collection), flowi.IgnoreRule{Code: diag.Code(code), File: file, Host: host})
		s.app.workspace.Load()
	})
	return nil
}

// ClearLog empties the run log.
func (s *PanelsService) ClearLog() { s.app.actor.Do(s.app.log.Clear) }

// ClearHistory forgets the responses of this session.
func (s *PanelsService) ClearHistory() { s.app.actor.Do(s.app.history.Clear) }

// DeleteHistory forgets one response of this session.
func (s *PanelsService) DeleteHistory(id int) { s.app.actor.Do(func() { s.app.history.Remove(id) }) }

// ClearProblems forgets what sends reported. Problems found in the files stay
// until the files are fixed.
func (s *PanelsService) ClearProblems() { s.app.actor.Do(s.app.problems.ClearRun) }

const (
	maxLogSections  = 30
	panelsEmitEvery = 33 * time.Millisecond
)

func (s *PanelsService) state() Panels {
	p := Panels{Log: []LogSection{}, Problems: []ProblemRow{}, History: []HistoryItem{}}
	sections := s.app.log.Sections()
	if len(sections) > maxLogSections {
		sections = sections[len(sections)-maxLogSections:]
	}
	for _, sec := range sections {
		out := LogSection{Title: sec.Title, Lines: []LogLine{}}
		for _, e := range sec.Entries {
			at := ""
			if !e.At.IsZero() {
				at = e.At.Format(time.TimeOnly)
			}
			out.Lines = append(out.Lines, LogLine{At: at, Level: e.Level, Step: e.Step, Message: e.Message, Tone: toneName(e.Tone), Flow: e.Ref.Flow, StepID: e.Ref.Step})
		}
		p.Log = append(p.Log, out)
	}
	for _, it := range s.app.problems.Items() {
		row := ProblemRow{Severity: it.Severity, Code: it.Code, Message: it.Message, Where: it.Where, Node: it.Node}
		if t := it.Ignore; t != nil {
			row.Ignore = &ProblemIgnore{Collection: t.Collection, Name: t.Name, File: t.File, Kind: t.Kind, Host: t.Host}
		}
		p.Problems = append(p.Problems, row)
	}
	p.Summary = s.app.problems.Summary()
	p.Opening = openingNotice(s.app.openProblems)
	for _, ex := range s.app.history.Items() {
		p.History = append(p.History, HistoryItem{ID: ex.ID, Title: ex.Title, At: ex.At.Format(time.TimeOnly), Node: requestNode(ex.Target), Detail: historyDetail(ex)})
	}
	return p
}

// historyDetail is the time a send took and the size of its body, for the history row.
func historyDetail(ex vm.Exchange) string {
	rec := ex.Result.Record
	if rec == nil {
		return ""
	}
	var parts []string
	if took := vm.TookText(rec.Timings.Total); took != "" {
		parts = append(parts, took)
	}
	if size := sizeOf(rec); size != "" {
		parts = append(parts, size)
	}
	return strings.Join(parts, " · ")
}

// openingNotice tells how many problems opening the workspace found.
func openingNotice(l diag.List) string {
	switch n := len(l); n {
	case 0:
		return ""
	case 1:
		return "1 problem was found while opening the workspace."
	default:
		return fmt.Sprintf("%d problems were found while opening the workspace.", n)
	}
}

func requestNode(t flowi.RequestTarget) string {
	return "r:" + string(t.Collection) + ":" + string(t.Request)
}
