// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
)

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

// OnlyJudged reports that a send was answered and that all that went wrong is a verdict on the answer: a check, a
// schema, or a value that was not found in it. Such a send did go through, and the response says what failed.
//
// Before: a 404 was headed "This send did not go through" because its checks failed.
func OnlyJudged(rec *engine.Record, diags diag.List) bool {
	if rec == nil || (rec.Status == 0 && rec.GRPCCode == "") {
		return false
	}
	return !slices.ContainsFunc(diags, func(d diag.Diagnostic) bool {
		switch d.Code {
		case diag.CodeRunAssertFailed, diag.CodeRunAssertWarning, diag.CodeRunAssertNoSchema, diag.CodeRunExtractEmpty,
			diag.CodeRunExtractNoResp, diag.CodeSchemaResponse, diag.CodeContractBroken:
			return false
		}
		return d.Severity == diag.SeverityError
	})
}

// ProblemOf is what went wrong with the send of ex, as a request says it over the response: "" when it went through.
// It is for an exchange opened from the history, whose problem is its own and not the latest send's.
func ProblemOf(ex Exchange) string {
	if len(ex.Result.Diags) == 0 || OnlyJudged(ex.Result.Record, ex.Result.Diags) {
		return ""
	}
	return diagsText(ex.Result.Diags)
}
