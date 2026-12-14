// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

// maxSavedBody bounds the request body a report keeps: enough to compare what two runs sent, not a file upload.
const maxSavedBody = 64 << 10

// maxSavedVarText bounds one text variable in the variables a report keeps at a step.
const maxSavedVarText = 2000

// maxSavedVars bounds how many variables a report keeps at one step.
const maxSavedVars = 100

// recordCaptured keeps what the request node's call sent, for a saved run to lay against another's. The record is
// already masked; on top of that a header or field named like a credential loses its value, because a report is a file
// that stays on disk and a token typed into a header is not a secret the run knows to mask.
func (b *reportBuilder) recordCaptured(e RecordCaptured) {
	bn, ok := b.nodes[e.Path]
	if !ok || e.Depth != bn.depth() {
		return // a request inside a hook flow belongs to its own node
	}
	bn.node.Request = savedRequest(e.Record.Request)
}

// savedRequest is the part of a sent request a report keeps; nil when there is nothing to keep.
func savedRequest(r SentRequest) *report.SentRequest {
	out := &report.SentRequest{}
	for _, h := range r.Header {
		out.Headers = append(out.Headers, report.Header{Name: h.Name, Value: redactedHeaderValue(h)})
	}
	if r.Body != nil {
		out.Body, out.BodyNote = savedBody(*r.Body)
	}
	if len(out.Headers) == 0 && out.Body == "" && out.BodyNote == "" {
		return nil
	}
	return out
}

// redactedHeaderValue is the header's value, or report.Redacted for a credential-named header whose value is not
// already masked.
func redactedHeaderValue(h Header) string {
	if LooksLikeCredential(h.Name) && !strings.Contains(h.Value, vault.Mask) {
		return report.Redacted
	}
	return h.Value
}

// savedBody is a request body as text for a report, with credential-named JSON fields and form fields redacted, and a
// note for what it cannot hold.
func savedBody(body Body) (text, note string) {
	switch {
	case body.Parsed() != nil:
		clean, _ := importers.RedactJSON(body.Parsed())
		if pretty, err := json.MarshalIndent(clean, "", "  "); err == nil {
			text = string(pretty)
		}
	case body.Text != "":
		text = redactForm(body.Text, body.ContentType)
	case body.Base64 != "" || body.File != "" || body.Size > 0:
		return "", fmt.Sprintf("binary, %d bytes", body.Size)
	}
	if len(text) > maxSavedBody {
		n := maxSavedBody
		for n > 0 && !utf8.RuneStart(text[n]) {
			n--
		}
		return text[:n], fmt.Sprintf("cut at %d KiB of %d KiB", maxSavedBody>>10, (len(text)+1023)>>10)
	}
	return text, ""
}

// redactForm replaces the value of every credential-named field of a form-encoded text body; other text is as it is.
func redactForm(text, contentType string) string {
	if !strings.Contains(contentType, "x-www-form-urlencoded") {
		return text
	}
	parts := strings.Split(text, "&")
	for i, p := range parts {
		name, value, has := strings.Cut(p, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			decoded = name
		}
		if has && value != "" && LooksLikeCredential(decoded) && !strings.Contains(value, vault.Mask) {
			parts[i] = name + "=" + report.Redacted
		}
	}
	return strings.Join(parts, "&")
}

// stepVars is the flow's top-level variables as a step leaves them, masked and bounded for the report.
func (r *runner) stepVars() map[string]any {
	vars := r.finalVars()
	if len(vars) == 0 {
		return nil
	}
	if len(vars) > maxSavedVars {
		kept := map[string]any{}
		for _, name := range slices.Sorted(maps.Keys(vars))[:maxSavedVars] {
			kept[name] = vars[name]
		}
		vars = kept
	}
	for name, v := range vars {
		if text, ok := v.(string); ok && len(text) > maxSavedVarText {
			n := maxSavedVarText
			for n > 0 && !utf8.RuneStart(text[n]) {
				n--
			}
			vars[name] = text[:n] + "…"
		}
	}
	return vars
}
