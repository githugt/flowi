// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strconv"
	"strings"

	"github.com/theory/jsonpath"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// What reads a value of the body (BodyRead.Kind).
const (
	ReadExtract = "extract"
	ReadCheck   = "check"
	ReadOutcome = "outcome"
)

// maxReadsPerRule bounds the values one extraction (a wildcard over a long list) marks: past it a body is not
// going to be read by looking at the marks.
const maxReadsPerRule = 100

// BodyRead says that something a request does with its answer reads one value of the JSON body: an extraction takes
// it, a check looks at it, or an outcome's rule decides by it. The response tree marks such a value, so a person sees
// which of the values in front of them the request depends on.
type BodyRead struct {
	// Path is the value's place as a normalized JSON path ($['items'][0]['sku']).
	Path string
	Kind string // ReadExtract, ReadCheck or ReadOutcome
	// By names the reader: the variable an extraction sets, the check as written, the outcome's name.
	By string
}

// BodyReads lists which values of the JSON body in rec the request's extractions, checks and outcome rules read, in
// that order. A reader that reads a place the body does not have marks nothing; a reader that reads a whole branch
// (body.items, then calls len on it) marks the branch. A body that is not JSON has no values to mark.
func BodyReads(rec Record, v model.RequestVersion) []BodyRead {
	if rec.Body.Parsed() == nil {
		return nil
	}
	body := responseOf(rec).Body
	var out []BodyRead
	for _, x := range v.Extract {
		for _, p := range extractedPaths(body, x) {
			out = append(out, BodyRead{Path: p, Kind: ReadExtract, By: x.Name})
		}
	}
	for _, line := range v.Assert {
		for _, p := range expressionPaths(body, line) {
			out = append(out, BodyRead{Path: p, Kind: ReadCheck, By: line})
		}
	}
	for _, o := range v.EffectiveOutcomes() {
		if o.Disabled || o.When == "" {
			continue
		}
		for _, p := range expressionPaths(body, o.When) {
			out = append(out, BodyRead{Path: p, Kind: ReadOutcome, By: o.Name})
		}
	}
	return out
}

// extractedPaths are the places a JSONPath extraction takes its value from; none for a regex, a header, a cookie, an
// XML path or a path that does not parse or match.
func extractedPaths(body any, x model.Extraction) []string {
	if x.From != "body" || x.Regex != "" || !strings.HasPrefix(x.Path, "$") {
		return nil
	}
	p, err := jsonpath.Parse(x.Path)
	if err != nil {
		return nil // the extraction itself reports the bad path
	}
	var out []string
	for _, n := range p.SelectLocated(body) {
		if len(out) == maxReadsPerRule {
			break
		}
		out = append(out, n.Path.String())
	}
	return out
}

// expressionPaths are the body values an expression (a check or an outcome rule) reads, found by walking each
// reference it makes into the body.
func expressionPaths(body any, src string) []string {
	refs, err := template.References(src, true)
	if err != nil {
		return nil // a rule that cannot be read is reported where it is judged
	}
	var out []string
	for _, ref := range refs {
		if p, ok := walkBody(body, bodySteps(ref.Path)); ok && p != "$" {
			out = append(out, p)
		}
	}
	return out
}

// bodySteps are the steps after body in a reference ("body.items.0.sku" or "response.body.items.0.sku"); nil for a
// reference to anything else.
func bodySteps(path []string) []string {
	if len(path) > 1 && path[0] == "response" && path[1] == "body" {
		path = path[1:]
	}
	if len(path) == 0 || path[0] != "body" {
		return nil
	}
	return path[1:]
}

// walkBody follows steps into value and returns the normalized path of where they end; false when the body does not
// have that place. A step on a list is its position; on an object its key.
func walkBody(value any, steps []string) (string, bool) {
	if steps == nil {
		return "", false
	}
	var b strings.Builder
	b.WriteByte('$')
	for _, s := range steps {
		switch cur := value.(type) {
		case map[string]any:
			next, ok := cur[s]
			if !ok {
				return "", false
			}
			b.WriteString("['" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "']")
			value = next
		case []any:
			i, err := strconv.Atoi(s)
			if err != nil || i < 0 || i >= len(cur) {
				return "", false
			}
			b.WriteString("[" + s + "]")
			value = cur[i]
		default:
			return "", false
		}
	}
	return b.String(), true
}
