// SPDX-License-Identifier: Apache-2.0

package bugreport

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
)

// bundleFormat names the shape of a run bundle, so a reader can tell it from other JSON.
const bundleFormat = "flowi-run-bundle/1"

// maxBundleBody is how many bytes of each body a bundle keeps: it is a file for a person or a tool to read, so it
// holds more than a message does.
const maxBundleBody = 64 << 10

type bundle struct {
	Format     string         `json:"format"`
	Flow       string         `json:"flow,omitempty"`
	RunID      string         `json:"run_id"`
	Env        string         `json:"env,omitempty"`
	Status     string         `json:"status"`
	Baseline   string         `json:"compared_with,omitempty"`
	Failure    string         `json:"failure,omitempty"`
	First      string         `json:"first_difference,omitempty"`
	FirstLines []string       `json:"first_difference_lines,omitempty"`
	Steps      []bundleStep   `json:"steps"`
	Vars       map[string]any `json:"variables,omitempty"`
	Masked     []string       `json:"masked,omitempty"`
}

type bundleStep struct {
	ID       string          `json:"id"`
	Status   string          `json:"status"`
	Changed  bool            `json:"differs_from_baseline,omitempty"`
	Sent     string          `json:"sent,omitempty"`
	Request  *bundleRequest  `json:"request,omitempty"`
	Received string          `json:"received,omitempty"`
	Checks   []bundleCheck   `json:"checks,omitempty"`
	Problems []string        `json:"problems,omitempty"`
	Diff     *bundleStepDiff `json:"diff,omitempty"`
}

type bundleRequest struct {
	Headers []engine.Header `json:"headers,omitempty"`
	Body    string          `json:"body,omitempty"`
	Note    string          `json:"body_note,omitempty"`
}

type bundleCheck struct {
	Line    string `json:"line"`
	Verdict string `json:"verdict"`
	Note    string `json:"note,omitempty"`
}

type bundleStepDiff struct {
	Sent     []string `json:"sent,omitempty"`
	Received []string `json:"received,omitempty"`
}

// BuildBundle writes the run as one JSON file: every step with what it sent and got, its checks and problems, how it
// differs from the baseline, and the variables the flow ended with. It is masked as BuildRun is, and lists what it
// masked in the file itself. It is a record to read or attach, not a recording to replay.
func BuildBundle(in RunInput) ([]byte, []string, error) {
	b := &builder{o: Options{MaxBody: maxBundleBody, MaxHeaders: 1 << 10}}
	out := bundle{Format: bundleFormat, Flow: in.Flow, RunID: in.RunID, Env: in.Env, Status: in.Status, Baseline: in.Baseline,
		Failure: b.text(in.Failure), First: b.text(in.First), FirstLines: b.diffLines(in.FirstLines), Steps: []bundleStep{}}
	for _, st := range in.Steps {
		out.Steps = append(out.Steps, b.bundleStepOf(st))
	}
	if len(in.Vars) > 0 {
		out.Vars = map[string]any{}
		for name, v := range in.Vars {
			out.Vars[name] = b.variable(name, v)
		}
	}
	out.Masked = b.masked
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return nil, nil, fmt.Errorf("writing the run bundle: %w", err)
	}
	return append(data, '\n'), b.masked, nil
}

func (b *builder) bundleStepOf(st RunStep) bundleStep {
	out := bundleStep{ID: st.ID, Status: st.Status, Changed: st.Changed}
	if st.Sent != "" {
		method, raw, _ := strings.Cut(st.Sent, " ")
		out.Sent = method + " " + b.url(raw)
	}
	if r := st.Request; r != nil {
		hs := make([]engine.Header, len(r.Headers))
		for i, h := range r.Headers {
			hs[i] = engine.Header{Name: h.Name, Value: h.Value}
		}
		req := &bundleRequest{Headers: b.headers(hs, "request"), Note: r.BodyNote}
		if r.Body != "" {
			body := engine.Body{Text: r.Body}
			var parsed any
			if json.Unmarshal([]byte(r.Body), &parsed) == nil {
				body.JSON = parsed
			}
			req.Body, _ = b.bodyText(body, "request")
		}
		out.Request = req
	}
	if len(st.Outputs) > 0 {
		out.Received, _ = b.bodyText(engine.Body{JSON: dropTime(st.Outputs)}, "response")
	}
	for _, c := range st.Checks {
		out.Checks = append(out.Checks, bundleCheck{Line: b.text(c.Line), Verdict: c.Verdict, Note: b.text(c.Note)})
	}
	for _, p := range st.Problems {
		out.Problems = append(out.Problems, b.text(p))
	}
	if len(st.SentDiff)+len(st.ReceivedDiff) > 0 {
		out.Diff = &bundleStepDiff{Sent: b.diffLines(st.SentDiff), Received: b.diffLines(st.ReceivedDiff)}
	}
	return out
}

// variable is a variable's value for a bundle: redacted when its name says credential, else with Flowi's masks named.
func (b *builder) variable(name string, v any) any {
	if importers.SensitiveHeader(name) {
		b.note(name + " variable")
		return importers.Redacted
	}
	clean, n := importers.RedactJSON(v)
	if n > 0 {
		b.note(fmt.Sprintf("%d field%s named like a credential (variable %s)", n, plural(n), name))
	}
	if s, ok := clean.(string); ok {
		return b.text(s)
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return importers.Redacted
	}
	return json.RawMessage(b.text(string(data)))
}

var (
	jsonKeyLine = regexp.MustCompile(`^(\s*)"([^"]+)":\s*(.*)$`)
	headerLine  = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9-]*):\s(.*)$`)
)

// diffLines masks lines of a diff or a body shown as lines, each beginning with its two-character mark ("+ ", "- ",
// "  "): the value of a JSON key or header named like a credential is replaced, and a whole object or list under such a
// key goes with it; the address on a request line loses credential query parameters; Flowi's secrets read <secret>.
// The lines of a diff come from the run's outputs as they were saved, not from a redaction, so they need this.
func (b *builder) diffLines(lines []string) []string {
	out := make([]string, 0, len(lines))
	skipIndent := -1 // inside an object under a credential key: the indent of the key, -1 when not
	for _, l := range lines {
		mark, body := splitMark(l)
		indent := len(body) - len(strings.TrimLeft(body, " "))
		if skipIndent >= 0 {
			if indent > skipIndent || (indent == skipIndent && (strings.HasPrefix(strings.TrimSpace(body), "}") || strings.HasPrefix(strings.TrimSpace(body), "]"))) {
				if indent == skipIndent {
					skipIndent = -1
				}
				continue
			}
			skipIndent = -1
		}
		if m := jsonKeyLine.FindStringSubmatch(body); m != nil && importers.SensitiveHeader(m[2]) && !importers.HasVar(m[3]) && !strings.Contains(m[3], "••") {
			b.note("JSON field named like a credential (in a difference)")
			comma := ""
			if strings.HasSuffix(m[3], ",") {
				comma = ","
			}
			if strings.HasPrefix(m[3], "{") || strings.HasPrefix(m[3], "[") {
				if !strings.HasSuffix(strings.TrimSuffix(m[3], ","), "}") && !strings.HasSuffix(strings.TrimSuffix(m[3], ","), "]") {
					skipIndent = len(m[1])
				}
			}
			out = append(out, mark+m[1]+`"`+m[2]+`": "`+importers.Redacted+`"`+comma)
			continue
		}
		if m := headerLine.FindStringSubmatch(body); m != nil && importers.SensitiveHeader(m[1]) && !strings.Contains(m[2], "••") {
			b.note(m[1] + " header (in a difference)")
			out = append(out, mark+m[1]+": "+importers.Redacted)
			continue
		}
		if method, rest, ok := strings.Cut(body, " "); ok && isMethod(method) {
			url, tail, _ := strings.Cut(rest, " ")
			body = method + " " + b.url(url)
			if tail != "" {
				body += " " + tail
			}
		}
		out = append(out, mark+b.text(body))
	}
	return out
}

func splitMark(l string) (mark, body string) {
	if len(l) >= 2 && (l[:2] == "+ " || l[:2] == "- " || l[:2] == "  ") {
		return l[:2], l[2:]
	}
	return "", l
}

func isMethod(s string) bool {
	switch s {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions:
		return true
	}
	return false
}
