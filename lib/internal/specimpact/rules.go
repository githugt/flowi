// SPDX-License-Identifier: Apache-2.0

package specimpact

import (
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/specdiff"
	"github.com/githugt/flowi/lib/model"
)

// isRequestSide says the change is about what the API takes (so a flow that runs the request is caught with it), or the
// operation itself; a change of what it gives is looked for in what is read.
func isRequestSide(c specdiff.Change) bool {
	return c.Part != specdiff.PartResponse
}

// own looks at what the request version sends against a change of what the API takes.
func own(c specdiff.Change, v model.RequestVersion, at Hit) []Hit {
	hit := func(via string, certain bool) []Hit {
		h := at
		h.Via, h.Certain = via, certain
		return []Hit{h}
	}
	switch c.Part {
	case specdiff.PartOperation:
		if c.Kind == specdiff.OperationRemoved || c.Kind == specdiff.OperationMoved {
			return hit("calls "+oldKey(c)+", which is "+whatHappened(c), true)
		}
		return nil // a deprecation breaks nothing
	case specdiff.PartSecurity:
		if (c.Kind == specdiff.SecurityAdded || c.Kind == specdiff.SecurityChanged) && v.Auth == nil && !hasHeader(v, "Authorization") {
			return hit("sends no authentication, and the operation now needs "+c.To, false)
		}
		return nil
	case specdiff.PartParam:
		return paramHits(c, v, hit)
	case specdiff.PartBody:
		return bodyHits(c, v, hit)
	case specdiff.PartResponse:
		if c.Kind == specdiff.ResponseRemoved && isSuccessStatus(c.Name) {
			return hit("relies on the "+c.Name+" response, which is gone", true)
		}
	}
	return nil
}

func oldKey(c specdiff.Change) string {
	if c.Kind == specdiff.OperationMoved {
		return c.From
	}
	return c.Operation
}

func whatHappened(c specdiff.Change) string {
	if c.Kind == specdiff.OperationMoved {
		return "now " + c.To
	}
	return "gone"
}

func isSuccessStatus(s string) bool { return strings.HasPrefix(s, "2") }

func hasHeader(v model.RequestVersion, name string) bool {
	_, ok := row(v.Headers, name, strings.EqualFold)
	return ok
}

// row finds the enabled row with the key.
func row(rows []model.KeyValue, key string, eq func(a, b string) bool) (model.KeyValue, bool) {
	for _, kv := range rows {
		if !kv.Disabled && eq(kv.Key, key) {
			return kv, true
		}
	}
	return model.KeyValue{}, false
}

// sent finds what the version sends for a parameter named "in:name"; a path parameter is always sent.
func sent(v model.RequestVersion, name string) (model.KeyValue, bool, bool) {
	in, key, _ := strings.Cut(name, ":")
	switch in {
	case "query":
		kv, ok := row(v.Query, key, func(a, b string) bool { return a == b })
		return kv, ok, true
	case "header":
		kv, ok := row(v.Headers, key, strings.EqualFold)
		return kv, ok, true
	}
	return model.KeyValue{}, false, false // a path or cookie parameter: not told apart here
}

func paramHits(c specdiff.Change, v model.RequestVersion, hit func(string, bool) []Hit) []Hit {
	kv, sends, known := sent(v, c.Name)
	if !known {
		return nil
	}
	label := strings.Replace(c.Name, ":", " ", 1)
	switch c.Kind {
	case specdiff.ParamAddedRequired, specdiff.ParamNowRequired:
		if !sends {
			return hit("does not send "+label+", which is now required", true)
		}
	case specdiff.ParamRemoved:
		if sends {
			return hit("sends "+label+", which is gone", true)
		}
	case specdiff.ParamTypeChanged:
		if sends && !literalFits(kv.Value, c.To) {
			return hit("sends "+label+" as "+kv.Value+", which is not "+c.To, true)
		}
	case specdiff.ParamEnumRemoved:
		if sends && kv.Value == c.From {
			return hit("sends "+label+" "+c.From+", which is no longer taken", true)
		}
		if sends && strings.Contains(kv.Value, "{{") {
			return hit("sends "+label+" from "+kv.Value+", which may be "+c.From, false)
		}
	}
	return nil
}

// mediaOf is the media type the version's body is sent as, "" for none.
func mediaOf(v model.RequestVersion) string {
	b := v.Body
	switch {
	case b.Empty():
		return ""
	case b.JSON != "" || b.GraphQL != nil:
		return "application/json"
	case len(b.Form) > 0:
		return "application/x-www-form-urlencoded"
	case len(b.Multipart) > 0:
		return "multipart/form-data"
	}
	return "text/plain"
}

func bodyHits(c specdiff.Change, v model.RequestVersion, hit func(string, bool) []Hit) []Hit {
	media := mediaOf(v)
	switch c.Kind {
	case specdiff.BodyAddedRequired, specdiff.BodyNowRequired:
		if media == "" {
			return hit("sends no body, which is now required", true)
		}
		return nil
	case specdiff.BodyRemoved:
		if media != "" {
			return hit("sends a body, which the operation no longer takes", true)
		}
		return nil
	case specdiff.BodyMediaRemoved:
		if media == c.From {
			return hit("sends "+media+", which is no longer taken", true)
		}
		return nil
	}
	if c.Field == "" {
		return nil
	}
	fields := sentFields(v)
	if fields == nil {
		return nil // no body, or not JSON: nothing says what it writes
	}
	f, has := fields[c.Field]
	switch c.Kind {
	case specdiff.BodyFieldAddedRequired, specdiff.BodyFieldNowRequired:
		if !has {
			return hit("does not send "+c.Field+", which is now required", true)
		}
	case specdiff.BodyFieldRemoved:
		if has {
			return hit("sends "+c.Field+", which is gone", true)
		}
	case specdiff.BodyFieldTypeChanged:
		if has && !f.fits(c.To) {
			return hit("sends "+c.Field+" as a "+f.Type+", which is now "+c.To, true)
		}
	case specdiff.BodyFieldNotNullable:
		if has && f.Type == valNull {
			return hit("sends null for "+c.Field+", which can no longer be null", true)
		}
	case specdiff.BodyEnumRemoved:
		if has && f.Type == "string" && f.Literal == c.From {
			return hit("sends "+c.Field+" "+c.From+", which is no longer taken", true)
		}
		if has && f.Type == valTemplate {
			return hit("sends "+c.Field+" from a template, which may be "+c.From, false)
		}
	}
	return nil
}

// sentFields are the fields the version's body writes: a JSON body's, or the keys of a form.
func sentFields(v model.RequestVersion) map[string]value {
	switch {
	case v.Body.JSON != "":
		f, ok := bodyFields(v.Body.JSON)
		if !ok {
			return nil
		}
		return f
	case len(v.Body.Form) > 0:
		f := map[string]value{}
		for _, kv := range v.Body.Form {
			if !kv.Disabled {
				f[kv.Key] = value{Type: "string", Literal: kv.Value}
			}
		}
		return f
	}
	return nil
}

// reads looks at what the consumers of the request's response read against a change of what the API gives.
func reads(cs []model.Collection, home model.Collection, c specdiff.Change, r model.Request, v model.RequestVersion, at Hit) []Hit {
	if c.Part != specdiff.PartResponse || c.Field == "" {
		return nil
	}
	exactOnly, ok := readRule(c.Kind)
	if !ok {
		return nil
	}
	rep, _, err := analysis.Impact(cs, analysis.Target{Collection: home.Manifest.ID, Request: r.ID}, v.Label, noContracts{})
	if err != nil {
		return nil
	}
	certain := isSuccessStatus(c.Name)
	var out []Hit
	for _, vu := range rep.Versions {
		for _, cons := range vu.Consumers {
			for _, rd := range cons.Reads {
				if rd.Kind != analysis.ReadBody && rd.Kind != analysis.ReadJSONPath {
					continue
				}
				path := normalize(rd.Target)
				if !touches(path, c.Field, exactOnly) {
					continue
				}
				h := at
				h.Flow, h.Node, h.Hook = cons.Flow, cons.Node, cons.Hook
				h.Via, h.Certain = "reads "+rd.Target+", where "+c.Text, certain
				out = append(out, h)
			}
		}
	}
	return out
}

// readRule says whether a change of a response field reaches what reads it, and whether only a read of that very field
// (not of something under it) is reached.
func readRule(kind string) (exactOnly, ok bool) {
	switch kind {
	case specdiff.ResponseFieldRemoved, specdiff.ResponseFieldTypeChanged:
		return false, true
	case specdiff.ResponseFieldNowOptional, specdiff.ResponseFieldNowNullable, specdiff.ResponseEnumAdded:
		return true, true
	}
	return false, false
}

// touches says a read of path is reached by a change of field.
func touches(path, field string, exactOnly bool) bool {
	if path == field {
		return true
	}
	return !exactOnly && (strings.HasPrefix(path, field+".") || strings.HasPrefix(path, field+"[]"))
}

// normalize turns a read's JSONPath ($.items[0]['x-y'].price) into a field path (items[].x-y.price).
func normalize(target string) string {
	s := strings.TrimPrefix(target, "$")
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '[' && i+1 < len(s) && s[i+1] == '\'':
			end := strings.Index(s[i:], "']")
			if end < 0 {
				return b.String()
			}
			if b.Len() > 0 {
				b.WriteByte('.')
			}
			b.WriteString(strings.ReplaceAll(s[i+2:i+end], `\'`, `'`))
			i += end + 2
		case s[i] == '[':
			end := strings.IndexByte(s[i:], ']')
			if end < 0 {
				return b.String()
			}
			b.WriteString("[]")
			i += end + 1
		case s[i] == '.':
			i++
			if b.Len() > 0 {
				b.WriteByte('.')
			}
		default:
			b.WriteByte(s[i])
			i++
		}
	}
	return b.String()
}

// noContracts judges nothing: the reads are what is wanted, not their status.
type noContracts struct{}

func (noContracts) Contract(model.Collection, model.Request, string) (analysis.Contract, diag.List) {
	return analysis.Contract{}, nil
}
