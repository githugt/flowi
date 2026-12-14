// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"

	"github.com/githugt/flowi/lib/diag"
)

// ConformanceFinding is what the response check (validate_responses, lib/docs/response-conformance.md) said about one
// response: a documented status, content type or body that it did not meet. The screens show these apart from the
// other notes on a step.
type ConformanceFinding struct {
	Code string `json:"code"` // FLW-CONF-001 to 004
	// Severity is "failure" (validate_responses: error, the step failed), "warning" (warn) or "notice" (the request
	// has no documentation to check against, which never fails).
	Severity string `json:"severity"`
	Label    string `json:"label"` // what kind of mismatch: "Undocumented status"
	Text     string `json:"text"`
}

// conformanceLabel names the kind of mismatch of a conformance code; ok is false for any other code.
func conformanceLabel(c diag.Code) (label string, ok bool) {
	switch c {
	case diag.CodeConformStatus:
		return "Undocumented status", true
	case diag.CodeConformContentType:
		return "Content type not documented", true
	case diag.CodeConformBody:
		return "Body does not match the schema", true
	case diag.CodeConformNoDocs:
		return "No documentation to check against", true
	}
	return "", false
}

// SplitConformance takes the response-conformance diagnostics out of a list: rest is what is left for the ordinary notes.
func SplitConformance(l diag.List) (rest diag.List, found []ConformanceFinding) {
	for _, d := range l {
		label, ok := conformanceLabel(d.Code)
		if !ok {
			rest = append(rest, d)
			continue
		}
		severity := "warning"
		switch {
		case d.Code == diag.CodeConformNoDocs:
			severity = "notice"
		case d.Severity == diag.SeverityError:
			severity = "failure"
		}
		found = append(found, ConformanceFinding{Code: string(d.Code), Severity: severity, Label: label, Text: strings.TrimSpace(diag.Text(d))})
	}
	return rest, found
}
