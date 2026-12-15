// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// TraceChecksView is the Trace section of an HTTP request: its `trace:` entries and, when the personal trace settings
// are empty, a note that points to Settings.
type TraceChecksView struct {
	Rows []vm.TraceRow `json:"rows"`
	// Note is "" when trace.url is set; else it says the checks cannot run and where to set it.
	Note string `json:"note"`
}

// TraceChecks lists the trace entries of the selected version of an open request.
func (s *RequestService) TraceChecks(node string) TraceChecksView {
	out := TraceChecksView{Rows: []vm.TraceRow{}}
	s.with(node, func(o *openRequest) { out.Rows = vm.TraceRowsOf(o.req.Current().Trace) })
	// The note reads the personal settings, which is a library call: not on the UI goroutine.
	// Before: it was read inside the actor's function, and the app logged "library call Settings on the UI goroutine".
	out.Note = vm.TraceSetupNote(s.app.backend)
	return out
}

// SetTraceChecks replaces the trace entries with the rows of the editor, and says what is wrong with each row ("" for a
// good one). A row with a problem is kept, so a half-written entry is not lost; the send reports it.
func (s *RequestService) SetTraceChecks(node string, rows []vm.TraceRow) []string {
	checks, problems := vm.TraceChecksOf(rows)
	s.with(node, func(o *openRequest) { o.req.Edit(func(v *model.RequestVersion) { v.Trace = checks }) })
	return problems
}
