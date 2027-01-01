// SPDX-License-Identifier: Apache-2.0

// Package fuzzcases makes bad inputs from a good one: the same body with one thing wrong at a time, in the way
// property-based API testers do. The order is fixed, so a case that broke a server can be found again.
package fuzzcases

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/formats"
)

// Case is a body with one thing wrong, and a name that says what.
type Case struct {
	Name  string // "owner.email: very long text": where and what, the way a failure is reported
	Path  string // where: owner.email, tags[0], or body for the whole body
	What  string // what is wrong there
	Shown string // a short look at the value put there: "aaaa…" (4096 characters), null, 12345
	Mine  bool   // from a value the person wrote, not from the built-in set
	Body  any
}

// Place steers where bad values go. Path is written the way a failure names it (owner.email, tags[0]; body is the whole
// body). Skip leaves the place and everything under it out. Values are the person's own bad values for it, each read by
// ParseValue; they come after the built-in ones, or instead of them with Only. A path the body does not have yet is added
// to its parent, so a field the request never sends can be tried too.
type Place struct {
	Path   string
	Values []string
	Only   bool
	Skip   bool
}

// Field is a place in the body bad values can go, with how many built-in ones it gets.
type Field struct {
	Path  string
	Kind  string // text, number, true/false, object, list or null
	Tries int
}

// Result is everything a fuzz would send, in the order it would send it, and the places it came from.
type Result struct {
	Fields []Field
	Cases  []Case
}

// Cases returns at most limit cases made from base (a decoded JSON body, numbers as json.Number). schema is the
// body's stored JSON Schema, or nil: it adds a case just past each bound it states. The cases are spread over
// the fields first, so a small limit still touches every field once before it touches any twice.
func Cases(base any, schema map[string]any, limit int) []Case {
	all, _ := Plan(base, schema, nil) // no places, so nothing in a plan can be wrong
	if len(all.Cases) > limit {
		return all.Cases[:limit]
	}
	return all.Cases
}

// Plan is every case for base, steered by places (none: the built-in cases for every field), spread over the places
// first like Cases. The error says which of the places cannot be used (a path that is no path, a value that is no template).
func Plan(base any, schema map[string]any, places []Place) (Result, error) {
	g := &groups{byKey: map[string]*group{}}
	walk(base, schema, nil, func(path []any, what, shown string, mutate func(any) (any, bool)) {
		if body, ok := editAt(base, path, mutate); ok {
			g.add(path, Case{What: what, Shown: shown, Body: body})
		}
	})
	if _, isObject := base.(map[string]any); isObject {
		extra := deepCopy(base).(map[string]any)
		extra["__flowi_unknown__"] = json.Number("1")
		g.add(nil, Case{What: "an unknown field", Shown: `{"__flowi_unknown__": 1}`, Body: extra})
	}
	out := Result{}
	for _, key := range g.order {
		out.Fields = append(out.Fields, Field{Path: key, Kind: kindOf(base, g.byKey[key].path), Tries: len(g.byKey[key].cases)})
	}
	for _, pl := range places {
		if pl.Skip {
			path, err := ParsePath(pl.Path)
			if err != nil {
				return Result{}, err
			}
			g.drop(pathText(path))
		}
	}
	for _, pl := range places {
		if err := g.addMine(base, pl); err != nil {
			return Result{}, err
		}
	}
	out.Cases = interleave(g.order, g.byKey, int(^uint(0)>>1))
	return out, nil
}

// group is the cases of one place in the body.
type group struct {
	path  []any
	cases []Case
}

// groups keeps the places in the order they were first met.
type groups struct {
	order []string
	byKey map[string]*group
}

func (g *groups) of(path []any) *group {
	key := pathText(path)
	if _, seen := g.byKey[key]; !seen {
		g.order = append(g.order, key)
		g.byKey[key] = &group{path: path}
	}
	return g.byKey[key]
}

func (g *groups) add(path []any, c Case) {
	key := pathText(path)
	c.Path, c.Name = key, key+": "+c.What
	grp := g.of(path)
	grp.cases = append(grp.cases, c)
}

// drop leaves out the place and what is under it. The whole body is every place.
func (g *groups) drop(key string) {
	g.order = slices.DeleteFunc(g.order, func(k string) bool {
		gone := key == "body" || k == key || strings.HasPrefix(k, key+".") || strings.HasPrefix(k, key+"[")
		if gone {
			delete(g.byKey, k)
		}
		return gone
	})
}

// addMine puts the person's own values for the place after its built-in cases (or instead of them).
func (g *groups) addMine(base any, pl Place) error {
	if pl.Skip || len(pl.Values) == 0 {
		return nil
	}
	path, err := ParsePath(pl.Path)
	if err != nil {
		return err
	}
	key := pathText(path)
	if pl.Only {
		if grp, ok := g.byKey[key]; ok {
			grp.cases = nil
		}
	}
	for _, text := range pl.Values {
		if text == "" {
			continue // an empty line is no value; "" written out is the empty text
		}
		v, err := ParseValue(text)
		if err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		body, ok := editAt(base, path, func(any) (any, bool) { return v, true })
		if !ok {
			return fmt.Errorf("%s: this place is not in the body, and its parent is not either, so there is nowhere to put %s", key, text)
		}
		g.add(path, Case{What: "your value", Shown: showValue(v), Mine: true, Body: body})
	}
	return nil
}

// kindOf is what the value at path is, in words a person uses.
func kindOf(base any, path []any) string {
	v := base
	for _, step := range path {
		v = child(v, step)
	}
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "list"
	case string:
		return "text"
	case json.Number, float64, int, int64:
		return "number"
	case bool:
		return "true/false"
	}
	return "null"
}

// interleave takes one case from each path in turn until limit cases are taken or none are left.
func interleave(order []string, byKey map[string]*group, limit int) []Case {
	var out []Case
	for round := 0; len(out) < limit; round++ {
		took := false
		for _, key := range order {
			if cs := byKey[key].cases; round < len(cs) && len(out) < limit {
				out = append(out, cs[round])
				took = true
			}
		}
		if !took {
			break
		}
	}
	return out
}

// walk proposes mutations for every value under v. add is called with the value's path, a description and the
// edit, and records the case when the edit applies.
func walk(v any, schema map[string]any, path []any, add func(path []any, what, shown string, mutate func(any) (any, bool))) {
	set := func(what string, value any) {
		add(path, what, showValue(value), func(any) (any, bool) { return value, true })
	}
	switch x := v.(type) {
	case map[string]any:
		if len(path) > 0 {
			set("null", nil)
			set("a list instead of an object", []any{})
			set("empty object", map[string]any{})
		}
		props, _ := schema["properties"].(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(x)) {
			child, _ := props[key].(map[string]any)
			walk(x[key], child, append(slices.Clone(path), key), add)
			childPath := append(slices.Clone(path), key)
			add(childPath, "removed", "(left out)", func(any) (any, bool) { return removeMarker{}, true })
		}
	case []any:
		set("null", nil)
		set("an object instead of a list", map[string]any{})
		set("empty list", []any{})
		if len(x) > 0 {
			items, _ := schema["items"].(map[string]any)
			walk(x[0], items, append(slices.Clone(path), 0), add)
		}
	case string:
		stringCases(set, schema)
	case json.Number, float64, int, int64:
		numberCases(set, schema)
	case bool:
		set("null", nil)
		set("text instead of true or false", "true")
	case nil:
		set("a value where null was", "x")
	}
}

func stringCases(set func(string, any), schema map[string]any) {
	set("null", nil)
	set("a number instead of text", json.Number("12345"))
	set("empty text", "")
	set("very long text", strings.Repeat("a", 4096))
	set("SQL quote", "x'; DROP TABLE users;--")
	set("markup", "<script>alert(1)</script>")
	set("path traversal", "../../../../etc/passwd")
	set("header injection", "a\r\nX-Injected: 1")
	set("odd unicode", "\u202e\U0001F4A9\x00 a b")
	if limit, ok := number(schema["maxLength"]); ok {
		set("longer than the maximum", strings.Repeat("a", int(limit)+1))
	}
	if enum, ok := schema["enum"].([]any); ok && len(enum) > 0 {
		set("not one of the allowed values", "__not_an_allowed_value__")
	}
	if name, _ := schema["format"].(string); name != "" {
		if sample, ok := formats.Invalid(name); ok {
			set("not a "+name, sample)
		}
	}
}

func numberCases(set func(string, any), schema map[string]any) {
	set("null", nil)
	set("text instead of a number", "abc")
	set("zero", json.Number("0"))
	set("negative", json.Number("-1"))
	set("past 32 bits", json.Number("4294967296"))
	if lowest, ok := number(schema["minimum"]); ok {
		set("below the minimum", json.Number(fmt.Sprint(int64(lowest)-1)))
	}
	if highest, ok := number(schema["maximum"]); ok {
		set("above the maximum", json.Number(fmt.Sprint(int64(highest)+1)))
	}
	if name, _ := schema["format"].(string); name != "" {
		if past, ok := pastFormatRange(name); ok {
			set("past the range of "+name, json.Number(past))
		}
	}
}

// pastFormatRange is the first integer outside the range of a registered integer format (int8, uint16 …).
func pastFormatRange(name string) (string, bool) {
	past := map[string]string{"int8": "128", "uint8": "256", "int16": "32768", "uint16": "65536", "int32": "2147483648", "uint32": "4294967296"}
	v, ok := past[name]
	return v, ok
}

func number(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case int:
		return float64(x), true
	}
	return 0, false
}

// removeMarker asks editAt to delete the value instead of replacing it.
type removeMarker struct{}

// editAt returns a copy of base with the value at path replaced by what mutate returns. ok is false when mutate
// is nil or the path is not there.
func editAt(base any, path []any, mutate func(any) (any, bool)) (any, bool) {
	if mutate == nil {
		return nil, false
	}
	if len(path) == 0 {
		v, ok := mutate(base)
		if _, remove := v.(removeMarker); remove {
			return nil, false
		}
		return v, ok
	}
	out := deepCopy(base)
	parent := out
	for _, step := range path[:len(path)-1] {
		parent = child(parent, step)
		if parent == nil {
			return nil, false
		}
	}
	last := path[len(path)-1]
	v, ok := mutate(child(parent, last))
	if !ok {
		return nil, false
	}
	switch p := parent.(type) {
	case map[string]any:
		key, isKey := last.(string)
		if !isKey {
			return nil, false
		}
		if _, remove := v.(removeMarker); remove {
			delete(p, key)
		} else {
			p[key] = v
		}
	case []any:
		i, isIndex := last.(int)
		if !isIndex || i >= len(p) {
			return nil, false // a list gets no new places: bad values go where the good body has a value
		}
		p[i] = v
	default:
		return nil, false // a text or a number has nothing under it
	}
	return out, true
}

func child(parent any, step any) any {
	switch p := parent.(type) {
	case map[string]any:
		if key, ok := step.(string); ok {
			return p[key]
		}
	case []any:
		if i, ok := step.(int); ok && i < len(p) {
			return p[i]
		}
	}
	return nil
}

func deepCopy(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = deepCopy(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = deepCopy(val)
		}
		return out
	}
	return v
}

// pathText writes a path the way a person reads it: owner.email, tags[0]. The whole body is "body".
func pathText(path []any) string {
	if len(path) == 0 {
		return "body"
	}
	var sb strings.Builder
	for i, step := range path {
		switch s := step.(type) {
		case string:
			if i > 0 {
				sb.WriteString(".")
			}
			sb.WriteString(s)
		case int:
			fmt.Fprintf(&sb, "[%d]", s)
		}
	}
	return sb.String()
}
