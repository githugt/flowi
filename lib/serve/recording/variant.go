// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// What can be done with a request that is another look at an endpoint the recording or the collection already has.
const (
	ActionSeparate  = "separate"  // keep it as a request of its own
	ActionExample   = "example"   // keep its answers as examples of the base
	ActionOverwrite = "overwrite" // replace what the base sends with what it sent
	ActionVersion   = "version"   // add it to the base as another version
	ActionScenario  = "scenario"  // lay what differs over the base as a scenario
	ActionLeave     = "leave"     // do not keep it
)

// Actions lists the actions, the order the review offers them in.
func Actions() []string {
	return []string{ActionLeave, ActionSeparate, ActionExample, ActionVersion, ActionScenario, ActionOverwrite}
}

// ValidAction says whether a is an action, or blank (the proposal stands).
func ValidAction(a string) bool { return a == "" || slices.Contains(Actions(), a) }

// shape is what a call asks for, as comparing two calls reads it: the JSON body (or its text) and the query.
type shape struct {
	body  any    // the decoded JSON body; nil when there is none or it is not JSON
	text  string // a body that is not JSON, as sent
	query url.Values
}

func shapeOfCall(c *Call) shape {
	s := shape{}
	if len(c.ReqBody) > 0 {
		var v any
		dec := json.NewDecoder(strings.NewReader(string(c.ReqBody)))
		dec.UseNumber()
		if err := dec.Decode(&v); err == nil {
			s.body = v
		} else {
			s.text = string(c.ReqBody)
		}
	}
	s.query, _ = url.ParseQuery(c.Query)
	return s
}

// shapeOfSaved is the shape of the version a request in the collection has.
func shapeOfSaved(r SavedRef) shape {
	s := shape{query: url.Values{}}
	if t := strings.TrimSpace(r.Body); t != "" {
		var v any
		dec := json.NewDecoder(strings.NewReader(t))
		dec.UseNumber()
		if err := dec.Decode(&v); err == nil {
			s.body = v
		} else {
			s.text = r.Body
		}
	}
	for k, v := range r.Query {
		s.query.Set(k, v)
	}
	return s
}

var (
	idKey     = regexp.MustCompile(`(?i)(^id$|_id$|Id$|^uuid$|^guid$|_at$|At$|^timestamp$|^created|^updated|^nonce$|^token$)`)
	uuidLike  = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	hexLike   = regexp.MustCompile(`^[0-9a-fA-F]{16,}$`)
	timeLike  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}([T ]\d{2}:\d{2}(:\d{2})?)?`)
	longDigit = regexp.MustCompile(`^\d{9,}$`)
)

// dataLike says whether a value is the kind that is different every time and says nothing about which variant a call is:
// an id, a time, a token, or a placeholder the importer wrote.
func dataLike(key string, v any) bool {
	if idKey.MatchString(key) {
		return true
	}
	switch x := v.(type) {
	case string:
		return uuidLike.MatchString(x) || hexLike.MatchString(x) || timeLike.MatchString(x) || longDigit.MatchString(x) || strings.Contains(x, "{{") || x == "(redacted)"
	case json.Number:
		return longDigit.MatchString(x.String())
	}
	return false
}

// leaves flattens a JSON value into path → value, the paths written a.b[0].c.
func leaves(v any, path string, out map[string]any) {
	switch x := v.(type) {
	case map[string]any:
		if len(x) == 0 {
			out[path] = "{}"
		}
		for k, c := range x {
			p := k
			if path != "" {
				p = path + "." + k
			}
			leaves(c, p, out)
		}
	case []any:
		if len(x) == 0 {
			out[path] = "[]"
		}
		for i, c := range x {
			leaves(c, fmt.Sprintf("%s[%d]", path, i), out)
		}
	default:
		out[path] = v
	}
}

func lastKey(path string) string {
	if i := strings.LastIndexAny(path, ".["); i >= 0 {
		return strings.TrimSuffix(path[i+1:], "]")
	}
	return path
}

func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case json.Number, float64:
		return "number"
	case bool:
		return "boolean"
	}
	return "other"
}

// Fingerprint is what makes one look at an endpoint differ from another: the shape of what is sent and every value that is
// not data. Two calls that differ only by an id or a time have the same one.
func (s shape) fingerprint() string {
	flat := map[string]any{}
	if s.body != nil {
		leaves(s.body, "", flat)
	}
	paths := make([]string, 0, len(flat))
	for p := range flat {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		v := flat[p]
		if dataLike(lastKey(p), v) {
			fmt.Fprintf(&b, "%s:%s;", p, kind(v))
		} else {
			fmt.Fprintf(&b, "%s=%v;", p, v)
		}
	}
	b.WriteString("|" + s.text + "|")
	keys := make([]string, 0, len(s.query))
	for k := range s.query {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := s.query.Get(k)
		if dataLike(k, v) {
			fmt.Fprintf(&b, "%s?;", k)
		} else {
			fmt.Fprintf(&b, "%s=%s;", k, v)
		}
	}
	return b.String()
}

// difference is how one shape differs from a base.
type difference struct {
	shaped  []string // fields that one has and the other does not, or of another type, as written in words
	valued  []string // fields whose value differs: "priority: normal → vip"
	changes int      // how many fields differ, of either kind
}

func (d difference) none() bool { return d.changes == 0 }

// differ compares what a member sends with what the base sends. A field that holds a placeholder in the base ({{id}}) or
// is data (an id, a time) is not a difference.
func differ(base, member shape) difference {
	var d difference
	bf, mf := map[string]any{}, map[string]any{}
	if base.body != nil {
		leaves(base.body, "", bf)
	}
	if member.body != nil {
		leaves(member.body, "", mf)
	}
	paths := map[string]bool{}
	for p := range bf {
		paths[p] = true
	}
	for p := range mf {
		paths[p] = true
	}
	sorted := make([]string, 0, len(paths))
	for p := range paths {
		sorted = append(sorted, p)
	}
	sort.Strings(sorted)
	for _, p := range sorted {
		bv, inBase := bf[p]
		mv, inMember := mf[p]
		switch {
		case !inBase:
			d.shaped = append(d.shaped, "adds "+p)
		case !inMember:
			d.shaped = append(d.shaped, "drops "+p)
		case kind(bv) != kind(mv):
			d.shaped = append(d.shaped, p+" is "+kind(mv)+" instead of "+kind(bv))
		case dataLike(lastKey(p), bv) || dataLike(lastKey(p), mv):
		case fmt.Sprint(bv) != fmt.Sprint(mv):
			d.valued = append(d.valued, fmt.Sprintf("%s: %v → %v", p, bv, mv))
		}
	}
	if base.text != member.text {
		d.shaped = append(d.shaped, "sends a different body")
	}
	for _, k := range unionKeys(base.query, member.query) {
		bv, inBase := base.query[k]
		mv, inMember := member.query[k]
		switch {
		case !inBase:
			d.shaped = append(d.shaped, "adds ?"+k)
		case !inMember:
			d.shaped = append(d.shaped, "drops ?"+k)
		case dataLike(k, first(bv)) || dataLike(k, first(mv)):
		case first(bv) != first(mv):
			d.valued = append(d.valued, fmt.Sprintf("?%s: %s → %s", k, first(bv), first(mv)))
		}
	}
	d.changes = len(d.shaped) + len(d.valued)
	return d
}

func first(v []string) string {
	if len(v) == 0 {
		return ""
	}
	return v[0]
}

func unionKeys(a, b url.Values) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range []url.Values{a, b} {
		for k := range m {
			if !seen[k] {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	sort.Strings(out)
	return out
}

// maxScenarioFields is how many values may differ for the difference to be offered as a scenario: a scenario is a small
// change laid over a request; a call that differs in more is another request, which a version holds whole.
const maxScenarioFields = 6

// Proposal says which action fits a member of a set best, and why in words: the member sends nothing the base does not
// (its answers are examples), differs in a few values (a scenario), or differs in shape or in many values (a version).
func Proposal(base, member shape) (action, why string) {
	d := differ(base, member)
	switch {
	case d.none():
		return ActionExample, "sends what the base sends"
	case len(d.shaped) > 0 || len(d.valued) > maxScenarioFields:
		return ActionVersion, strings.Join(firstN(append(slices.Clone(d.shaped), d.valued...), 3), "; ")
	}
	return ActionScenario, strings.Join(firstN(d.valued, 3), "; ")
}

// ProposalSaved is Proposal for two requests the collection has or is about to have, read from what they send, when
// nothing was recorded: the base the collection has and one that came in (an imported request).
func ProposalSaved(base, incoming SavedRef) (action, why string) {
	return Proposal(shapeOfSaved(base), shapeOfSaved(incoming))
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return append(slices.Clone(s[:n]), fmt.Sprintf("and %d more", len(s)-n))
	}
	return s
}
