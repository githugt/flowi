// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// evidencePoints is what a value seen in both places is worth: more than any name fit, because a name can match by
// chance and a long value cannot.
const evidencePoints = 4

// recordedValues holds, for each request and response field, the values the stored responses had there. They are only
// ever compared and are never shown: a stored response can hold a token.
type recordedValues map[[2]string]map[string]bool

// valuesOf reads the success responses (2xx) among the stored records: the values of each scalar field of each request,
// and the fields themselves, so an input can be traced to a field of a request whose schema was never stored.
func storedValuesOf(records []engine.Record) (recordedValues, []sourceField) {
	values := recordedValues{}
	var fields []sourceField
	for _, rec := range records {
		if rec.Kind != "" || rec.Status < 200 || rec.Status > 299 || rec.Body.JSON == nil {
			continue
		}
		walkValues(rec.Body.JSON, "$", "", func(path, name string, v any) {
			key := [2]string{rec.RequestPath, path}
			if values[key] == nil {
				values[key] = map[string]bool{}
				typ := "string"
				if _, isNumber := v.(float64); isNumber {
					typ = "number"
				}
				fields = append(fields, sourceField{request: rec.RequestPath, field: path, name: name, typ: typ})
			}
			if s := scalarText(v); distinctive(s) {
				values[key][s] = true
			}
		})
	}
	return values, fields
}

// walkValues visits every string and number in a decoded JSON value with its path ($.a.b, [] for the items of a list)
// and the name of the field it sits in.
func walkValues(v any, path, name string, visit func(path, name string, v any)) {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			walkValues(x[k], path+"."+k, k, visit)
		}
	case []any:
		for _, e := range x {
			walkValues(e, path+"[]", name, visit)
		}
	case string, float64:
		if path != "$" {
			visit(path, name, x)
		}
	}
}

// scalarText writes a decoded JSON scalar as text, a whole number without a decimal point.
func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

// distinctive says whether a value is rare enough to say something when it turns up twice: a short word or a small
// number would turn up by chance, and a masked secret is no value at all.
func distinctive(s string) bool {
	if s == vault.Mask || len(s) < 4 {
		return false
	}
	letters, digits := 0, 0
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			letters++
		case unicode.IsDigit(r):
			digits++
		}
	}
	switch {
	case letters+digits == 0:
		return false
	case letters == 0:
		return len(s) >= 5
	}
	return len(s) >= 6 || digits > 0
}

// sentValues are the values a request was sent with at the places it reads an input: the part of the path, the query
// parameter, the header, or the body field that the template reads it in.
func sentValues(rec engine.Record, target model.Request, in PageLinkInput) map[string]bool {
	out := map[string]bool{}
	if len(target.Versions) == 0 {
		return out
	}
	v := target.Versions[pageDefaultVersion(target)]
	sent, _ := url.Parse(rec.Request.URL)
	add := func(s string) {
		if distinctive(s) {
			out[s] = true
		}
	}
	for _, where := range in.Where {
		kind, key, _ := strings.Cut(where, " ")
		switch kind {
		case "url":
			if sent == nil {
				continue
			}
			template := strings.Split(pageURLPath(v.URL), "/")
			got := strings.Split(sent.Path, "/")
			if len(template) != len(got) {
				continue
			}
			for i, seg := range template {
				if strings.ContainsAny(seg, "{:") && strings.Contains(strings.ToLower(seg), strings.ToLower(in.Name)) {
					add(got[i])
				}
			}
		case "query":
			if sent != nil {
				add(sent.Query().Get(key))
			}
		case "header":
			for _, h := range rec.Request.Header {
				if strings.EqualFold(h.Name, key) {
					add(h.Value)
				}
			}
		case "body":
			if rec.Request.Body != nil {
				for _, s := range bodySent(v.Body.JSON, rec.Request.Body.JSON, in.Name) {
					add(s)
				}
			}
		}
	}
	return out
}

// bodySent finds where a JSON body template reads name (a string holding {{…name…}}) and returns what the body that was
// sent holds at the same place. A template that is not JSON on its own (an unquoted {{n}}) says nothing.
func bodySent(template string, sent any, name string) []string {
	var tpl any
	if template == "" || json.Unmarshal([]byte(template), &tpl) != nil {
		return nil
	}
	var out []string
	var walk func(t, s any)
	walk = func(t, s any) {
		switch x := t.(type) {
		case map[string]any:
			got, _ := s.(map[string]any)
			for k, sub := range x {
				walk(sub, got[k])
			}
		case []any:
			got, _ := s.([]any)
			for i, sub := range x {
				if i < len(got) {
					walk(sub, got[i])
				}
			}
		case string:
			if strings.Contains(x, "{{") && strings.Contains(strings.ToLower(x), strings.ToLower(name)) && s != nil {
				out = append(out, scalarText(s))
			}
		}
	}
	walk(tpl, sent)
	return out
}

// evidenceFor says which fields of other requests had, in a stored response, a value this input was sent with. The
// request's own stored sends are the other half; with none, nothing is known.
func evidenceFor(records []engine.Record, values recordedValues, target model.Request, in PageLinkInput) map[[2]string]bool {
	sentSet := map[string]bool{}
	for _, rec := range records {
		if rec.Kind == "" && rec.RequestPath == target.Path {
			for s := range sentValues(rec, target, in) {
				sentSet[s] = true
			}
		}
	}
	out := map[[2]string]bool{}
	if len(sentSet) == 0 {
		return out
	}
	for key, seen := range values {
		if key[0] == target.Path {
			continue
		}
		for s := range sentSet {
			if seen[s] {
				out[key] = true
				break
			}
		}
	}
	return out
}

// withRecordedFields adds to the schema-based sources the fields only a stored response shows, so a request whose
// schema was never learned (schemas.infer off) can still be traced to.
func withRecordedFields(c model.Collection, sources, recorded []sourceField) []sourceField {
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	for _, f := range recorded {
		r, ok := byPath[f.request]
		if !ok || slices.ContainsFunc(sources, func(s sourceField) bool { return s.request == f.request && s.field == f.field }) {
			continue
		}
		f.node = linkRequestNode(c, r)
		sources = append(sources, f)
	}
	return sources
}
