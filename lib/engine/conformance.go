// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// Values of the validate_responses setting.
const (
	ConformOff   = "off"
	ConformWarn  = "warn"
	ConformError = "error"
)

// conformanceLine is the check a step shows when validate_responses is error, so the report says the response was
// judged against the description and how it went.
const conformanceLine = "response conforms to its OpenAPI description"

// ConformanceChecker is an optional part of a SchemaChecker: it judges a response against the OpenAPI description
// its request came from (status, content type, body). Its diagnostics are warnings; the engine decides whether they
// fail the step. It returns nothing for a request that has no description.
type ConformanceChecker interface {
	Conformance(c model.Collection, r model.Request, version string, rec Record) diag.List
}

// conformanceMode is what this run does about responses that stray from their description: the run's own choice
// (--validate-responses) when it made one, else the validate_responses setting.
func (x *execution) conformanceMode() string {
	if m := x.r.deps.ValidateResponses; m != "" {
		return m
	}
	return x.cfg.validateResponses
}

// checkConformance judges the response against its OpenAPI description. warn adds the problems to the step as
// warnings; error fails the step with them and records the check. A flowi overlay is often a deliberately odd request
// (a bad token), so its responses are not judged, as they do not teach schemas.
func (x *execution) checkConformance() {
	mode := x.conformanceMode()
	checker, ok := x.r.deps.Schemas.(ConformanceChecker)
	if !ok || mode == "" || mode == ConformOff || x.record == nil || x.c.overlay != nil {
		return
	}
	problems := checker.Conformance(x.c.collection, x.c.request, x.version.Label, *x.record)
	failing := slices.DeleteFunc(slices.Clone(problems), func(d diag.Diagnostic) bool { return d.Code == diag.CodeConformNoDocs })
	if mode != ConformError {
		x.mu.Lock()
		defer x.mu.Unlock()
		x.diags = append(x.diags, problems...)
		return
	}
	if len(failing) == 0 {
		x.recordCheck(CheckEval{Line: conformanceLine, Verdict: CheckPassed})
		x.mu.Lock()
		defer x.mu.Unlock()
		x.diags = append(x.diags, problems...) // the note that nothing is kept to check against stays a warning
		return
	}
	for i := range failing {
		failing[i].Severity = diag.SeverityError
	}
	x.recordCheck(CheckEval{Line: conformanceLine, Verdict: CheckFailed, Note: firstMessage(failing)})
	x.fail(StatusFailed, failing)
}
