// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/engine"
)

// maxFieldErrors is how many rejected fields one card lists: a form with fifty errors is read in the body.
const maxFieldErrors = 20

// diagnoseValidation reads a 400 or 422 body that lists the fields the server rejected. A 400 or 422 whose body is not
// one of the shapes below gets no diagnosis: "bad request" with no field named says nothing the response does not.
func diagnoseValidation(rec engine.Record) *Diagnosis {
	found, shape := fieldErrorsOf(rec.Body.Parsed())
	if len(found) == 0 {
		return nil
	}
	d := &Diagnosis{
		Kind: DiagValidation, Tone: "bad",
		Title: fmt.Sprintf("The server rejected %s", countWord(len(found), "field")),
		Sub:   "The request reached the server, and it says what is wrong with each of these.",
		Evidence: []string{
			fmt.Sprintf("The response body lists them as %s.", shape),
		},
	}
	for _, f := range found {
		fe := FieldError{Field: f.field, Message: f.message, Where: f.where, Path: f.path}
		if f.where == "body" {
			fe.Fix = boundFix(f, rec.Request.Body)
		}
		d.Fields = append(d.Fields, fe)
	}
	return d
}

func countWord(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// rawField is a rejected field as read from the body, before it is matched to the request.
type rawField struct {
	field, message, where string
	path                  []string
	ctx                   map[string]any
}

// fieldErrorsOf reads the common validation shapes and says which it found:
//
//	{"errors": [{"field": "a.b", "message": "…"}]}   (also path, param, name, pointer; message, msg, detail, title)
//	{"detail": [{"loc": ["body","a","b"], "msg": "…"}]}   (FastAPI, pydantic)
//	{"errors": {"a": ["…", "…"]}}   (Rails, Laravel)
func fieldErrorsOf(body any) ([]rawField, string) {
	obj, ok := body.(map[string]any)
	if !ok {
		return nil, ""
	}
	if list, ok := obj["detail"].([]any); ok {
		if out := fastAPIErrors(list); len(out) > 0 {
			return out, "detail[] with loc and msg"
		}
	}
	switch errs := obj["errors"].(type) {
	case []any:
		if out := listErrors(errs); len(out) > 0 {
			return out, "errors[] with a field and a message"
		}
	case map[string]any:
		if out := mapErrors(errs); len(out) > 0 {
			return out, "errors with a list of messages per field"
		}
	}
	return nil, ""
}

func fastAPIErrors(list []any) []rawField {
	var out []rawField
	for _, item := range list {
		e, ok := item.(map[string]any)
		if !ok {
			continue
		}
		msg, _ := e["msg"].(string)
		loc, _ := e["loc"].([]any)
		if msg == "" || len(loc) == 0 {
			continue
		}
		var segs []string
		for _, s := range loc {
			segs = append(segs, segmentText(s))
		}
		where, ctx := "body", map[string]any(nil)
		if c, ok := e["ctx"].(map[string]any); ok {
			ctx = c
		}
		if slices.Contains([]string{"body", "query", "path", "header", "cookie"}, segs[0]) {
			where, segs = segs[0], segs[1:]
		}
		out = append(out, rawField{field: strings.Join(segs, "."), message: msg, where: where, path: segs, ctx: boundCtx(e["type"], ctx)})
		if len(out) == maxFieldErrors {
			break
		}
	}
	return out
}

// boundCtx keeps pydantic's own bound (ge, le) so a fix needs no reading of the message.
func boundCtx(kind any, ctx map[string]any) map[string]any {
	t, _ := kind.(string)
	switch t {
	case "greater_than_equal":
		return map[string]any{"min": ctx["ge"]}
	case "less_than_equal":
		return map[string]any{"max": ctx["le"]}
	}
	return nil
}

func segmentText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatInt(int64(x), 10)
	case json.Number:
		return x.String()
	}
	return fmt.Sprint(v)
}

func listErrors(list []any) []rawField {
	var out []rawField
	for _, item := range list {
		e, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := firstString(e, "field", "path", "param", "name", "property", "key")
		if name == "" {
			if src, ok := e["source"].(map[string]any); ok { // JSON:API
				name = firstString(src, "pointer", "parameter")
			}
		}
		msg := firstString(e, "message", "msg", "detail", "title", "error", "description")
		if name == "" || msg == "" {
			continue
		}
		where, path := "body", splitFieldPath(name)
		if src, ok := e["source"].(map[string]any); ok && firstString(src, "parameter") != "" && firstString(src, "pointer") == "" {
			where, path = "query", nil
		}
		out = append(out, rawField{field: name, message: msg, where: where, path: path})
		if len(out) == maxFieldErrors {
			break
		}
	}
	return out
}

func mapErrors(m map[string]any) []rawField {
	var out []rawField
	for _, name := range slices.Sorted(mapKeys(m)) {
		msg := ""
		switch v := m[name].(type) {
		case string:
			msg = v
		case []any:
			var parts []string
			for _, x := range v {
				if s, ok := x.(string); ok {
					parts = append(parts, s)
				}
			}
			msg = strings.Join(parts, "; ")
		}
		if msg == "" {
			continue
		}
		out = append(out, rawField{field: name, message: msg, where: "body", path: splitFieldPath(name)})
		if len(out) == maxFieldErrors {
			break
		}
	}
	return out
}

func mapKeys(m map[string]any) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

var indexSegment = regexp.MustCompile(`\[(\d+)\]`)

// splitFieldPath reads the ways a server names a field into keys and indexes: "items[0].qty", "items.0.qty",
// "$.items[0].qty" and the JSON pointer "/items/0/qty" all give ["items","0","qty"]. A name with no structure
// ("customer id") is one key.
func splitFieldPath(name string) []string {
	name = strings.TrimSpace(name)
	if strings.HasPrefix(name, "/") {
		var out []string
		for _, s := range strings.Split(name[1:], "/") {
			out = append(out, strings.NewReplacer("~1", "/", "~0", "~").Replace(s))
		}
		return out
	}
	name = strings.TrimPrefix(strings.TrimPrefix(name, "$."), "$")
	name = indexSegment.ReplaceAllString(name, ".$1")
	var out []string
	for _, s := range strings.Split(name, ".") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// --- the one fix Flowi can be sure of: a number outside the bounds the server states ---

var (
	atLeast = regexp.MustCompile(`(?i)(?:at least|minimum(?: value)?(?: of| is|:)?|greater than or equal to|>=|≥)\s*(-?\d+(?:\.\d+)?)`)
	atMost  = regexp.MustCompile(`(?i)(?:at most|maximum(?: value)?(?: of| is|:)?|less than or equal to|<=|≤)\s*(-?\d+(?:\.\d+)?)`)
)

// boundFix offers "set to N" when the server states a bound for a number and the number sent is outside it. Both are
// read from the evidence: the bound from the server's own bound (pydantic's ge and le) or its message, the number from
// the body as sent. Anything else (a string length, an enum, a strict bound) is left as a message.
func boundFix(f rawField, sent *engine.Body) *Fix {
	if sent == nil || len(f.path) == 0 {
		return nil
	}
	have, ok := numberAt(sent.Parsed(), f.path)
	if !ok {
		return nil
	}
	if lo, ok := boundOf(f, "min", atLeast); ok && have < lo {
		return numberFix(lo)
	}
	if hi, ok := boundOf(f, "max", atMost); ok && have > hi {
		return numberFix(hi)
	}
	return nil
}

func numberFix(to float64) *Fix {
	text := strconv.FormatFloat(to, 'f', -1, 64)
	return &Fix{Kind: FixSetValue, Value: text, Label: "Set to " + text + " and send", Note: "the bound the server states"}
}

func boundOf(f rawField, key string, re *regexp.Regexp) (float64, bool) {
	if v, ok := toNumber(f.ctx[key]); ok {
		return v, true
	}
	if m := re.FindStringSubmatch(f.message); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

func numberAt(root any, path []string) (float64, bool) {
	cur := root
	for _, seg := range path {
		switch c := cur.(type) {
		case map[string]any:
			cur = c[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(c) {
				return 0, false
			}
			cur = c[i]
		default:
			return 0, false
		}
	}
	return toNumber(cur)
}

func toNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, !math.IsNaN(x)
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	}
	return 0, false
}
