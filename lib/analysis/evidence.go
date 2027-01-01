// SPDX-License-Identifier: Apache-2.0

package analysis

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
	"github.com/githugt/flowi/lib/template"
	"github.com/githugt/flowi/lib/vault"
)

// SourceField is a scalar field of a response that a request's input could be filled from.
type SourceField struct {
	Request string
	Node    string
	Field   string // $.a.b
	Name    string // the last part, as written
	Type    string
	// Format, Enum and Schema are what the schema says about the field, when it says: "uuid", the allowed values, and the
	// title of the object the field sits in. They are how a suggestion is ruled out (a uuid is not a date) or backed.
	Format string
	Enum   []string
	Schema string
}

// HeaderPrefix starts the Field of a source that is a response header, not a body field: "header:location". Header names
// are lower case here, whatever case a flow reads them in: a step's headers are keyed as the server sent them, so the
// flow says {{nodes.create.headers.Location}}.
const HeaderPrefix = "header:"

// LocationField is the source field of a response's Location header: where a created thing can be found.
const LocationField = HeaderPrefix + "location"

// HeaderSourcesOf lists the Location headers the stored successful responses carry, one per request. A POST that answers
// 201 with no body still says what it made, in its Location: /orders/o_17.
func HeaderSourcesOf(records []engine.Record) []SourceField {
	var out []SourceField
	for _, rec := range records {
		if rec.Kind != "" || rec.Status < 200 || rec.Status > 299 || rec.RequestPath == "" {
			continue
		}
		has := slices.ContainsFunc(rec.Header, func(h engine.Header) bool {
			return strings.EqualFold(h.Name, "location") && strings.TrimSpace(h.Value) != ""
		})
		if has && !slices.ContainsFunc(out, func(f SourceField) bool { return f.Request == rec.RequestPath }) {
			out = append(out, SourceField{Request: rec.RequestPath, Field: LocationField, Name: "Location", Type: "string"})
		}
	}
	return out
}

// RequestNode is the node id of a request in a collection ("r:<collection>:<request>").
func RequestNode(c model.Collection, r model.Request) string {
	return "r:" + string(c.Manifest.ID) + ":" + string(r.ID)
}

// DefaultVersion is the position of the request's default version among its versions, 0 when it names none.
func DefaultVersion(r model.Request) int {
	if i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return v.Label == r.Default }); i >= 0 {
		return i
	}
	return 0
}

// URLPath is the path of a request's URL without its host, its template base ({{env.base_url}}) or its query.
func URLPath(u string) string {
	u, _, _ = template.CutOutside(u, '?')
	if strings.HasPrefix(u, "{{") {
		if _, rest, ok := strings.Cut(u, "}}"); ok {
			u = rest
		}
	}
	if _, rest, ok := strings.Cut(u, "://"); ok {
		_, path, found := strings.Cut(rest, "/")
		u = "/" + path
		if !found {
			u = "/"
		}
	}
	if !strings.HasPrefix(u, "/") {
		u = "/" + u
	}
	return u
}

// EvidencePoints is what a value seen in both places is worth: more than any name fit, because a name can match by
// chance and a long value cannot.
const EvidencePoints = 4

// RecordedValues holds, for each request and response field, the values the stored responses had there. They are only
// ever compared and are never shown: a stored response can hold a token.
type RecordedValues map[[2]string]map[string]bool

// StoredValuesOf reads the success responses (2xx) among the stored records: the values of each scalar field of each request,
// and the fields themselves, so an input can be traced to a field of a request whose schema was never stored.
func StoredValuesOf(records []engine.Record) (RecordedValues, []SourceField) {
	values := RecordedValues{}
	var fields []SourceField
	for _, rec := range records {
		if rec.Kind != "" || rec.Status < 200 || rec.Status > 299 || rec.Body.Parsed() == nil {
			continue
		}
		WalkValues(rec.Body.Parsed(), "$", "", func(path, name string, v any) {
			key := [2]string{rec.RequestPath, path}
			if values[key] == nil {
				values[key] = map[string]bool{}
				typ := "string"
				if _, isNumber := v.(float64); isNumber {
					typ = "number"
				}
				fields = append(fields, SourceField{Request: rec.RequestPath, Field: path, Name: name, Type: typ})
			}
			if s := ScalarText(v); Distinctive(s) {
				values[key][s] = true
			}
		})
	}
	return values, fields
}

// WalkValues visits every string and number in a decoded JSON value with its path ($.a.b, [] for the items of a list)
// and the name of the field it sits in.
func WalkValues(v any, path, name string, visit func(path, name string, v any)) {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(x)) {
			WalkValues(x[k], path+"."+k, k, visit)
		}
	case []any:
		for _, e := range x {
			WalkValues(e, path+"[]", name, visit)
		}
	case string, float64:
		if path != "$" {
			visit(path, name, x)
		}
	}
}

// ScalarText writes a decoded JSON scalar as text, a whole number without a decimal point.
func ScalarText(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return ""
}

// Distinctive says whether a value is rare enough to say something when it turns up twice: a short word or a small
// number would turn up by chance, and a masked secret is no value at all.
func Distinctive(s string) bool {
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

// SentValues are the values a request was sent with at the places it reads an input: the part of the path, the query
// parameter, the header, or the body field that the template reads it in.
func SentValues(rec engine.Record, target model.Request, name string, where []string) map[string]bool {
	out := map[string]bool{}
	if len(target.Versions) == 0 {
		return out
	}
	v := target.Versions[DefaultVersion(target)]
	sent, _ := url.Parse(rec.Request.URL)
	add := func(s string) {
		if Distinctive(s) {
			out[s] = true
		}
	}
	for _, where := range where {
		kind, key, _ := strings.Cut(where, " ")
		switch kind {
		case "url":
			if sent == nil {
				continue
			}
			template := strings.Split(URLPath(v.URL), "/")
			got := strings.Split(sent.Path, "/")
			if len(template) != len(got) {
				continue
			}
			for i, seg := range template {
				if strings.ContainsAny(seg, "{:") && strings.Contains(strings.ToLower(seg), strings.ToLower(name)) {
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
				for _, s := range bodySent(v.Body.JSON, rec.Request.Body.Parsed(), name) {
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
				out = append(out, ScalarText(s))
			}
		}
	}
	walk(tpl, sent)
	return out
}

// EvidenceFor says which fields of other requests had, in a stored response, a value this input was sent with. The
// request's own stored sends are the other half; with none, nothing is known.
func EvidenceFor(records []engine.Record, values RecordedValues, target model.Request, name string, where []string) map[[2]string]bool {
	sentSet := map[string]bool{}
	for _, rec := range records {
		if rec.Kind == "" && rec.RequestPath == target.Path {
			for s := range SentValues(rec, target, name, where) {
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

// WithRecordedFields adds to the schema-based sources the fields only a stored response shows, so a request whose
// schema was never learned (schemas.infer off) can still be traced to.
func WithRecordedFields(c model.Collection, sources, recorded []SourceField) []SourceField {
	byPath := map[string]model.Request{}
	for _, r := range c.Requests {
		byPath[r.Path] = r
	}
	for _, f := range recorded {
		r, ok := byPath[f.Request]
		if !ok || slices.ContainsFunc(sources, func(s SourceField) bool { return s.Request == f.Request && s.Field == f.Field }) {
			continue
		}
		f.Node = RequestNode(c, r)
		sources = append(sources, f)
	}
	return sources
}
