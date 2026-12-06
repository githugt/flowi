// SPDX-License-Identifier: Apache-2.0

package bugreport

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/report"
)

// RunStep is one step of a saved run, as the report needs it.
type RunStep struct {
	ID     string
	Status string
	// Sent is "METHOD url"; Request holds the rest of what was sent, as a saved run keeps it.
	Sent    string
	Request *report.SentRequest
	// Outputs are what the step produced (status, headers, body, extracted values), as the report saved them.
	Outputs  map[string]any
	Checks   []report.Check
	Problems []string
	// Detailed says the step gets a section of its own (the one that failed, the first that differs); the others are
	// one line in the list.
	Detailed bool
	// Changed says the step differs from the baseline's; SentDiff and ReceivedDiff are the lines of how, "+ " for this
	// run, "- " for the baseline and "  " for the rest (a bundle holds them, a bug report does not).
	Changed                bool
	SentDiff, ReceivedDiff []string
}

// RunInput is a saved run, as much as a bug report about it needs.
type RunInput struct {
	Flow, RunID, Env, Status string
	// Failure and First are the run inspector's plain-word verdict and first difference; either may be empty.
	Failure, First string
	// FirstLines are the changed lines of the first difference, "+ " for this run and "- " for the baseline.
	FirstLines []string
	Steps      []RunStep
	// Baseline names the run this one was read against ("last green run 14:03"); "" when it was read against none.
	Baseline string
	// Vars are the flow's variables as the run ended, for a bundle: a variable named like a credential is redacted.
	Vars map[string]any
}

// BuildRun writes the run as Markdown: how it ended, the first difference from the run that passed, the steps, and for
// the ones that matter their request, response, checks and problems. Every header, query parameter and JSON field named
// like a credential is masked as Build does, and Flowi's own secrets read <secret>.
func BuildRun(in RunInput, o Options) Report {
	if o.MaxBody <= 0 {
		o.MaxBody = defaultMaxBody
	}
	if o.MaxHeaders <= 0 {
		o.MaxHeaders = defaultMaxHeaders
	}
	b := &builder{o: o}
	title := strings.TrimSpace(fmt.Sprintf("%s run %s", in.Flow, in.RunID))
	fmt.Fprintf(&b.sb, "### %s: %s\n\n", b.text(title), in.Status)
	if in.Env != "" {
		b.sb.WriteString("Environment " + b.text(in.Env) + "\n\n")
	}
	if in.Failure != "" {
		b.sb.WriteString("**What failed**\n\n" + b.text(in.Failure) + "\n\n")
	}
	if in.First != "" {
		b.sb.WriteString(b.text(in.First) + "\n\n")
		if len(in.FirstLines) > 0 {
			b.sb.WriteString(fence(strings.Join(b.diffLines(in.FirstLines), "\n"), "diff") + "\n")
		}
	}
	b.sb.WriteString("**Steps**\n\n")
	for _, st := range in.Steps {
		fmt.Fprintf(&b.sb, "- %s: %s\n", st.ID, firstNonEmpty(st.Status, "not run"))
	}
	b.sb.WriteString("\n")
	for _, st := range in.Steps {
		if st.Detailed {
			b.step(st)
		}
	}
	if len(b.masked) > 0 {
		fmt.Fprintf(&b.sb, "> Masked before copying: %s. Read the text before you share it: a secret in a field with an ordinary name is not masked.\n", strings.Join(b.masked, ", "))
	} else {
		b.sb.WriteString("> Nothing here looked like a credential. Read the text before you share it.\n")
	}
	return Report{Markdown: b.sb.String(), Masked: b.masked}
}

// step writes one step's section.
func (b *builder) step(st RunStep) {
	fmt.Fprintf(&b.sb, "#### %s (%s)\n\n", st.ID, firstNonEmpty(st.Status, "not run"))
	if st.Sent != "" {
		method, raw, _ := strings.Cut(st.Sent, " ")
		b.sb.WriteString("**Sent** `" + method + " " + b.url(raw) + "`\n\n")
	}
	if st.Request != nil {
		hs := make([]engine.Header, len(st.Request.Headers))
		for i, h := range st.Request.Headers {
			hs[i] = engine.Header{Name: h.Name, Value: h.Value}
		}
		b.headerBlock("Request headers", b.headers(hs, "request"))
		switch {
		case st.Request.Body != "":
			body := engine.Body{Text: st.Request.Body}
			var parsed any
			if json.Unmarshal([]byte(st.Request.Body), &parsed) == nil {
				body.JSON = parsed // a JSON body goes through the same field-name masking as a response
			}
			b.bodyBlock("Request body", body, "request")
		case st.Request.BodyNote != "":
			b.sb.WriteString("_Request body: " + st.Request.BodyNote + "._\n\n")
		}
	}
	if len(st.Outputs) > 0 {
		b.bodyBlock("Received", engine.Body{JSON: dropTime(st.Outputs)}, "response")
	}
	for _, c := range st.Checks {
		line := "- check " + b.text(c.Line) + ": " + c.Verdict
		if c.Note != "" {
			line += " (" + b.text(c.Note) + ")"
		}
		b.sb.WriteString(line + "\n")
	}
	for _, p := range st.Problems {
		b.sb.WriteString("- " + b.text(p) + "\n")
	}
	if len(st.Checks)+len(st.Problems) > 0 {
		b.sb.WriteString("\n")
	}
}

// dropTime is outputs without the time the step took, which says nothing about what it got.
func dropTime(outputs map[string]any) map[string]any {
	out := make(map[string]any, len(outputs))
	for k, v := range outputs {
		if k != "time" {
			out[k] = v
		}
	}
	return out
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
