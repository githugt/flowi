// SPDX-License-Identifier: Apache-2.0

// Package respdiff compares two responses of a request: the status, the headers and the body, the body by path when
// both are JSON ($.items[3].price 4.5 → 5) and by line when they are text.
//
// Before: to see what a response changed the person copied both bodies into another tool; the pane had no
// comparison, and a line diff of a large body is quadratic.
//
// Values that look like credentials are not compared (a token that changes on every send is not news) and never
// shown: headers and JSON fields named like a credential read (redacted) on both sides, and the number of them is
// reported.
package respdiff

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
)

// Kind says how a value differs.
type Kind string

// The kinds of change.
const (
	Added   Kind = "added"
	Removed Kind = "removed"
	Changed Kind = "changed"
	// Equal is listed only when Tree is asked for everything.
	Equal Kind = "same"
)

// Change is one difference. Path is a JSON path for a JSON body ($.items[3].price), "line 12" for a text body and a
// header's name for a header. Old and New are the values as short text; the one that is absent is "".
type Change struct {
	Path string
	Kind Kind
	Old  string
	New  string
	// Ignore is the pattern that leaves this place out next time, every list position as [*]; "" where none can.
	Ignore string
}

// Diff is the comparison of an older response with a newer one.
type Diff struct {
	OldStatus, NewStatus int
	Headers              []Change
	Body                 []Change
	// BodyMode is "json", "text", "binary" (compared by digest and size only) or "" when both have no body.
	BodyMode string
	// Truncated counts changes found beyond the limit and not listed.
	Truncated int
	// Hidden counts credential-named values left out of the comparison, and Volatile the headers that change on
	// every send (Date, a request id) and were skipped.
	Hidden, Volatile int
	// Ignored counts the changes of a JSON body left out because their path is ignored (Options.Ignore).
	Ignored int
}

// Same reports whether the two responses do not differ in anything compared.
func (d Diff) Same() bool {
	return d.OldStatus == d.NewStatus && len(d.Headers) == 0 && len(d.Body) == 0 && d.Truncated == 0
}

// Options sizes the comparison.
type Options struct {
	// MaxChanges is how many changes of the body are listed; 0 means 200.
	MaxChanges int
	// Ignore are the places of a JSON body to leave out (see Pattern); text that is not a pattern is skipped. A
	// change at an ignored path is not listed and is counted in Diff.Ignored.
	Ignore []string
}

const (
	defaultMaxChanges = 200
	maxShown          = 80
	// lcsCells bounds the line comparison: a body of two lists whose product is bigger is compared as one changed
	// block between its common start and end.
	lcsCells = 1_000_000
)

// Volatile reports whether a (lower-case) header changes on every response, so a difference in it means nothing.
func Volatile(k string) bool {
	switch k {
	case "date", "age", "x-request-id", "x-correlation-id", "x-trace-id", "traceparent",
		"server-timing", "cf-ray", "x-amzn-requestid", "x-amz-request-id", "x-runtime":
		return true
	}
	return false
}

// Compare compares older with newer.
func Compare(older, newer engine.Record, o Options) Diff {
	if o.MaxChanges <= 0 {
		o.MaxChanges = defaultMaxChanges
	}
	d := Diff{OldStatus: older.Status, NewStatus: newer.Status}
	d.Headers = compareHeaders(older.Header, newer.Header, &d)
	ignore, _ := ParsePatterns(o.Ignore)
	compareBodies(older.Body, newer.Body, o.MaxChanges, ignore, &d)
	return d
}

func compareHeaders(a, b []engine.Header, d *Diff) []Change {
	index := func(hs []engine.Header) (map[string]string, []string) {
		m, order := map[string]string{}, []string{}
		for _, h := range hs {
			k := strings.ToLower(h.Name)
			if Volatile(k) {
				d.Volatile++
				continue
			}
			if importers.SensitiveHeader(h.Name) {
				d.Hidden++
				continue
			}
			if _, seen := m[k]; seen {
				m[k] += ", " + h.Value
				continue
			}
			m[k] = h.Value
			order = append(order, k)
		}
		return m, order
	}
	am, aOrder := index(a)
	bm, bOrder := index(b)
	var out []Change
	for _, k := range aOrder {
		switch nv, ok := bm[k]; {
		case !ok:
			out = append(out, Change{Path: k, Kind: Removed, Old: short(am[k])})
		case nv != am[k]:
			out = append(out, Change{Path: k, Kind: Changed, Old: short(am[k]), New: short(nv)})
		}
	}
	for _, k := range bOrder {
		if _, ok := am[k]; !ok {
			out = append(out, Change{Path: k, Kind: Added, New: short(bm[k])})
		}
	}
	return out
}

func compareBodies(a, b engine.Body, limit int, ignore []Pattern, d *Diff) {
	switch {
	case a.Parsed() != nil && b.Parsed() != nil:
		d.BodyMode = "json"
		ra, na := importers.RedactJSONShared(a.Parsed()) // only read below
		rb, nb := importers.RedactJSONShared(b.Parsed())
		d.Hidden += max(na, nb)
		var c collector
		c.max, c.ignore = limit, ignore
		walk(&c, "$", "$", ra, rb)
		d.Body, d.Truncated, d.Ignored = c.out, c.over, c.ignored
	case textOf(a) != "" || textOf(b) != "":
		d.BodyMode = "text"
		d.Body, d.Truncated = lineChanges(textOf(a), textOf(b), limit)
	case a.SHA256 != "" || b.SHA256 != "" || a.Size > 0 || b.Size > 0:
		d.BodyMode = "binary"
		if a.SHA256 != b.SHA256 || a.Size != b.Size {
			d.Body = []Change{{Path: "body", Kind: Changed, Old: fmt.Sprintf("%d bytes", a.Size), New: fmt.Sprintf("%d bytes", b.Size)}}
		}
	}
}

func textOf(b engine.Body) string {
	if b.Text != "" {
		return b.Text
	}
	if b.Parsed() != nil {
		if p, err := json.MarshalIndent(b.Parsed(), "", "  "); err == nil {
			return string(p)
		}
	}
	return ""
}

type collector struct {
	out  []Change
	over int
	max  int
	// key matches list items by this field; all also lists what is the same.
	key string
	all bool
	// ignore are the paths left out, and ignored how many changes were.
	ignore  []Pattern
	ignored int
}

func (c *collector) add(ch Change) {
	if len(c.out) >= c.max {
		c.over++
		return
	}
	c.out = append(c.out, ch)
}

// skip reports that the change at path need not be written out: it is ignored, or beyond the limit (and counted).
func (c *collector) skip(path string) bool {
	for _, p := range c.ignore {
		if p.Matches(path) {
			c.ignored++
			return true
		}
	}
	if len(c.out) < c.max {
		return false
	}
	c.over++
	return true
}

// walk lists where a and b differ. Arrays are compared by position: a change of order shows as the values that
// moved, and an item added in the middle shows as every item after it changing. With a list key, arrays of objects
// that all carry it are compared item by item of the same key instead. path is how a place is written for the
// reader and at how a Pattern names it; they differ only for an item matched by key.
func walk(c *collector, path, at string, a, b any) {
	switch x := a.(type) {
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			walkObject(c, path, at, x, y)
			return
		}
	case []any:
		if y, ok := b.([]any); ok {
			if !walkKeyed(c, path, at, x, y) {
				walkByPosition(c, path, at, x, y)
			}
			return
		}
	}
	switch {
	case !same(a, b):
		if !c.skip(at) {
			c.add(Change{Path: path, Kind: Changed, Old: show(a), New: show(b), Ignore: ignoring(at)})
		}
	case c.all:
		if !c.skip(at) {
			c.add(Change{Path: path, Kind: Equal, Old: show(a), New: show(b), Ignore: ignoring(at)})
		}
	}
}

func walkObject(c *collector, path, at string, x, y map[string]any) {
	for _, k := range slices.Sorted(maps.Keys(x)) {
		p := keyPath(k)
		if yv, has := y[k]; has {
			walk(c, path+p, at+p, x[k], yv)
		} else if !c.skip(at + p) {
			c.add(Change{Path: path + p, Kind: Removed, Old: show(x[k]), Ignore: ignoring(at + p)})
		}
	}
	for _, k := range slices.Sorted(maps.Keys(y)) {
		p := keyPath(k)
		if _, has := x[k]; !has && !c.skip(at+p) {
			c.add(Change{Path: path + p, Kind: Added, New: show(y[k]), Ignore: ignoring(at + p)})
		}
	}
}

func walkByPosition(c *collector, path, at string, x, y []any) {
	for i := 0; i < len(x) || i < len(y); i++ {
		p := "[" + strconv.Itoa(i) + "]"
		switch {
		case i < len(x) && i < len(y):
			walk(c, path+p, at+p, x[i], y[i])
		case c.skip(at + p):
		case i < len(x):
			c.add(Change{Path: path + p, Kind: Removed, Old: show(x[i]), Ignore: ignoring(at + p)})
		default:
			c.add(Change{Path: path + p, Kind: Added, New: show(y[i]), Ignore: ignoring(at + p)})
		}
	}
}

// walkKeyed compares two lists item by item of the same key. It says no, having done nothing, unless every item of
// both lists is an object with a value of its own for the key.
func walkKeyed(c *collector, path, at string, x, y []any) bool {
	if c.key == "" {
		return false
	}
	xk, okX := keysOf(x, c.key)
	yk, okY := keysOf(y, c.key)
	if !okX || !okY {
		return false
	}
	other := make(map[string]int, len(yk))
	for i, k := range yk {
		other[k] = i
	}
	name := func(k string) string { return "[" + c.key + "=" + k + "]" }
	matched := map[string]bool{}
	for i, k := range xk {
		p := "[" + strconv.Itoa(i) + "]"
		if j, has := other[k]; has {
			matched[k] = true
			walk(c, path+name(k), at+p, x[i], y[j])
		} else if !c.skip(at + p) {
			c.add(Change{Path: path + name(k), Kind: Removed, Old: show(x[i])})
		}
	}
	for j, k := range yk {
		p := "[" + strconv.Itoa(j) + "]"
		if !matched[k] && !c.skip(at+p) {
			c.add(Change{Path: path + name(k), Kind: Added, New: show(y[j])})
		}
	}
	return true
}

// keysOf reads each item's value of key, or says no when an item has none, it is not a plain value, or two share it.
func keysOf(list []any, key string) ([]string, bool) {
	out := make([]string, len(list))
	seen := map[string]bool{}
	for i, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		switch v := m[key].(type) {
		case string:
			out[i] = v
		case float64, int, int64, json.Number:
			out[i] = text(v)
		default:
			return nil, false
		}
		if seen[out[i]] {
			return nil, false
		}
		seen[out[i]] = true
	}
	return out, true
}

// ignoring is the pattern that leaves the place out, "" for a place no pattern names.
func ignoring(at string) string {
	p, err := PatternOf(at)
	if err != nil || p == "$" {
		return ""
	}
	return p
}

func kindOf(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "bool"
	case string:
		return "string"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	}
	return "number"
}

// keyPath writes a key as .name, or as ["any key"] when it is not a plain name.
func keyPath(k string) string {
	if k != "" && strings.IndexFunc(k, func(r rune) bool {
		return r != '_' && r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) < 0 {
		return "." + k
	}
	q, _ := json.Marshal(k)
	return "[" + string(q) + "]"
}

// same reports whether two values that are not both objects or both lists read the same. Plainly equal ones are
// not written out. Before: every value of both bodies was written out to compare it, and only the 80 characters
// shown were compared, so a long value that differed further on read as unchanged.
func same(a, b any) bool {
	switch a.(type) {
	case nil, bool, string, float64, int, int64, json.Number: // types == cannot panic on
		if a == b {
			return true
		}
	}
	return kindOf(a) == kindOf(b) && text(a) == text(b)
}

// show is a value as short text: text cut at 80 characters.
func show(v any) string { return short(text(v)) }

// text is a value written out: a string as written, an object or array as JSON.
func text(v any) string {
	if s, ok := v.(string); ok {
		return strconv.Quote(s)
	}
	p, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(p)
}

func short(s string) string {
	if utf8.RuneCountInString(s) <= maxShown {
		return s
	}
	return string([]rune(s)[:maxShown-1]) + "…"
}

// lineChanges compares two texts by line. The common start and end are set aside; what is between is compared
// with a longest-common-subsequence table when it is small and reported as one changed block when it is not, so a
// large body is never refused and never takes quadratic time.
func lineChanges(a, b string, limit int) ([]Change, int) {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	start := 0
	for start < len(al) && start < len(bl) && al[start] == bl[start] {
		start++
	}
	endA, endB := len(al), len(bl)
	for endA > start && endB > start && al[endA-1] == bl[endB-1] {
		endA--
		endB--
	}
	am, bm := al[start:endA], bl[start:endB]
	c := collector{max: limit}
	if len(am) == 0 && len(bm) == 0 {
		return nil, 0
	}
	if len(am)*len(bm) > lcsCells {
		c.add(Change{Path: fmt.Sprintf("lines %d–%d", start+1, max(endA, endB)), Kind: Changed, Old: fmt.Sprintf("%d lines", len(am)), New: fmt.Sprintf("%d lines", len(bm))})
		return c.out, 0
	}
	// lcs[i][j] is the length of the common subsequence of am[i:] and bm[j:].
	lcs := make([][]int32, len(am)+1)
	for i := range lcs {
		lcs[i] = make([]int32, len(bm)+1)
	}
	for i := len(am) - 1; i >= 0; i-- {
		for j := len(bm) - 1; j >= 0; j-- {
			if am[i] == bm[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(am) || j < len(bm) {
		switch {
		case i < len(am) && j < len(bm) && am[i] == bm[j]:
			i++
			j++
		case j < len(bm) && (i == len(am) || lcs[i][j+1] >= lcs[i+1][j]):
			c.add(Change{Path: fmt.Sprintf("line %d", start+j+1), Kind: Added, New: short(bm[j])})
			j++
		default:
			c.add(Change{Path: fmt.Sprintf("line %d", start+i+1), Kind: Removed, Old: short(am[i])})
			i++
		}
	}
	return c.out, c.over
}

// Values lists where two decoded JSON values differ, by path, at most limit of them; more is how many further changes
// were found and not listed. It is the comparison a body gets, for callers that compare something else.
func Values(a, b any, limit int) (changes []Change, more int) {
	c := &collector{max: limit}
	walk(c, "$", "$", a, b)
	return c.out, c.over
}

// TreeOptions size and shape a comparison of two decoded JSON values.
type TreeOptions struct {
	Max     int      // how many places are listed; 0 means 200
	Ignore  []string // places to leave out (see Pattern)
	ListKey string   // the field list items are matched by; "" matches them by position
	All     bool     // also list what is the same
}

// Tree is Values for a person comparing two things: ignored places are left out and counted, list items can be
// matched by a field, and what is the same can be listed too. Credential-named values are replaced on both sides.
func Tree(a, b any, o TreeOptions) (changes []Change, more, ignored int) {
	if o.Max <= 0 {
		o.Max = defaultMaxChanges
	}
	ignore, _ := ParsePatterns(o.Ignore)
	c := &collector{max: o.Max, ignore: ignore, key: o.ListKey, all: o.All}
	ra, _ := importers.RedactJSONShared(a) // only read below
	rb, _ := importers.RedactJSONShared(b)
	walk(c, "$", "$", ra, rb)
	return c.out, c.over, c.ignored
}

// Lines compares two texts by line.
func Lines(a, b string, limit int) (changes []Change, more int) {
	if limit <= 0 {
		limit = defaultMaxChanges
	}
	return lineChanges(a, b, limit)
}

// ListKeys finds the first list of objects both values hold at the same place, and the fields its items could be
// matched by: "id" first, at most three. list is the list's own name, "" when there is none.
func ListKeys(a, b any) (list string, keys []string) {
	name, x, y := firstList("", a, b)
	if x == nil {
		return "", nil
	}
	m, ok := x[0].(map[string]any)
	if !ok {
		return "", nil
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		_, inX := keysOf(x, k)
		_, inY := keysOf(y, k)
		if !inX || !inY {
			continue
		}
		if k == "id" {
			keys = append([]string{k}, keys...)
		} else {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", nil
	}
	return name, keys[:min(len(keys), 3)]
}

// firstList walks both values together, fields in order, to the first place where each holds a list of objects.
func firstList(name string, a, b any) (string, []any, []any) {
	switch x := a.(type) {
	case []any:
		if y, ok := b.([]any); ok && len(x) > 0 && len(y) > 0 {
			if _, object := x[0].(map[string]any); object {
				return name, x, y
			}
		}
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok {
			break
		}
		for _, k := range slices.Sorted(maps.Keys(x)) {
			if n, xs, ys := firstList(k, x[k], y[k]); xs != nil {
				return n, xs, ys
			}
		}
	}
	return "", nil, nil
}
