// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "github.com/githugt/flowi/lib/engine"

// NoReply reports whether a send that did not pass left a record with nothing of an answer in it: no status, no
// headers, no body, no messages and no timing phases (a refused dataset path, an address that could not be read, a
// connection that could not be opened). The window then shows why it failed and leaves out the result card, the
// timings and the body toolbar, which would all be empty.
//
// Before: such a send showed a result card "error · 134 µs", "Timings total 0s" and empty Pretty/Tree/Text/Raw buttons.
func NoReply(rec *engine.Record, status engine.Status) bool {
	if rec == nil || status == engine.StatusPassed {
		return false
	}
	b := rec.Body
	hasBody := b.Size > 0 || b.Text != "" || b.Base64 != "" || b.Parsed() != nil || b.File != ""
	return rec.Status == 0 && rec.GRPCCode == "" && len(rec.Header) == 0 && len(rec.Trailers) == 0 && len(rec.Messages) == 0 &&
		!hasBody && len(Waterfall(rec.Timings, "")) == 0
}
