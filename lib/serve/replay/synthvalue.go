// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/internal/jsonschema"
)

// maxSynthDepth bounds the nesting of a synthesized body (a recursive schema would never end).
const maxSynthDepth = 6

const (
	synthStringLen = 8  // the length of a string with no bounds
	synthMaxItems  = 10 // the most items one array gets, whatever its schema allows
	synthMinItems  = 1  // an array with no bound gets one item, so the shape shows
)

// rng is splitmix64: tiny, fast and the same on every platform, which is what a deterministic body needs
// (math/rand's sequences are not promised to stay the same between Go versions).
type rng struct{ state uint64 }

func newRNG(seed uint64) *rng { return &rng{state: seed} }

func (r *rng) next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// intn is a number in [0, n).
func (r *rng) intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.next() % uint64(n)) //nolint:gosec // n is positive and small: the result is below n
}

// generator builds a JSON value from a schema.
type generator struct{ rng *rng }

// normalizeSchema turns OpenAPI 3.0 spellings into JSON Schema ones where a generator reads them: nullable becomes a
// type list, a boolean exclusiveMinimum/Maximum becomes the bound itself. The input is not changed.
func normalizeSchema(v any) map[string]any {
	m, _ := normalizeValue(v).(map[string]any)
	return m
}

func normalizeValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = normalizeValue(item)
		}
		normalizeKeywords(out)
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = normalizeValue(item)
		}
		return out
	}
	return v
}

func normalizeKeywords(m map[string]any) {
	if n, _ := m["nullable"].(bool); n {
		if t, ok := m["type"].(string); ok {
			m["type"] = []any{t, "null"}
		}
	}
	delete(m, "nullable")
	for _, k := range []struct{ flag, bound string }{{"exclusiveMinimum", "minimum"}, {"exclusiveMaximum", "maximum"}} {
		if on, ok := m[k.flag].(bool); ok {
			delete(m, k.flag)
			if bound, has := m[k.bound]; on && has {
				m[k.flag] = bound
				delete(m, k.bound)
			}
		}
	}
}

// value makes a value that fits schema s. What it cannot honour (a regular expression "pattern", conditional
// schemas) it leaves out, so those constraints may not hold.
func (g *generator) value(s map[string]any, depth int) any {
	if s == nil || depth > maxSynthDepth {
		return nil
	}
	if c, ok := s["const"]; ok {
		return plain(c)
	}
	if list, _ := s["enum"].([]any); len(list) > 0 {
		return plain(list[g.rng.intn(len(list))])
	}
	if ex, ok := s["example"]; ok {
		return plain(ex)
	}
	if list, _ := s["examples"].([]any); len(list) > 0 {
		return plain(list[0])
	}
	if d, ok := s["default"]; ok {
		return plain(d)
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if list, _ := s[key].([]any); len(list) > 0 {
			branch, _ := list[0].(map[string]any)
			return g.value(mergeOuter(s, branch, key), depth+1)
		}
	}
	s = jsonschema.MergeAllOf(s)
	switch jsonschema.Type(s) {
	case "object":
		return g.object(s, depth)
	case "array":
		return g.array(s, depth)
	case "string":
		return g.text(s)
	case "integer":
		return g.integer(s)
	case "number":
		return g.number(s)
	case "boolean":
		return g.rng.intn(2) == 1
	}
	return nil
}

// mergeOuter lays the keys of schema s, but its alternatives, under the chosen branch.
func mergeOuter(s, branch map[string]any, alternatives string) map[string]any {
	out := map[string]any{}
	for k, v := range s {
		if k != alternatives {
			out[k] = v
		}
	}
	for k, v := range branch {
		out[k] = v
	}
	return out
}

// plain turns the json.Number values of a decoded schema into numbers a body can hold: an integer stays one.
func plain(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = plain(item)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = plain(item)
		}
		return out
	}
	return v
}

func (g *generator) object(s map[string]any, depth int) any {
	props, _ := s["properties"].(map[string]any)
	out := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(props)) {
		p, _ := props[k].(map[string]any)
		if w, _ := p["writeOnly"].(bool); w {
			continue
		}
		out[k] = g.value(p, depth+1)
	}
	// A required property with no schema of its own is still required: give it a value.
	for _, k := range stringsOf(s["required"]) {
		if _, ok := out[k]; !ok {
			out[k] = nil
		}
	}
	return out
}

func stringsOf(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func (g *generator) array(s map[string]any, depth int) any {
	lo, hi := intBound(s["minItems"], synthMinItems), intBound(s["maxItems"], synthMaxItems)
	n := min(max(lo, 0), synthMaxItems)
	if hi >= 0 {
		n = min(n, hi)
	}
	items, _ := s["items"].(map[string]any)
	out := make([]any, 0, n)
	unique, _ := s["uniqueItems"].(bool)
	for i := 0; len(out) < n && i < n*4; i++ {
		v := g.value(items, depth+1)
		if unique && containsValue(out, v) {
			continue
		}
		out = append(out, v)
	}
	return out
}

func containsValue(list []any, v any) bool {
	want, _ := json.Marshal(v)
	return slices.ContainsFunc(list, func(x any) bool {
		got, _ := json.Marshal(x)
		return string(got) == string(want)
	})
}

// intBound reads a whole-number keyword, or def when it is not there.
func intBound(v any, def int) int {
	if f, ok := floatOf(v); ok {
		return int(f)
	}
	return def
}

func floatOf(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case int:
		return float64(x), true
	}
	return 0, false
}

// numberRange is the closed interval a number may be drawn from: the bounds the schema gives, and a span of 100
// from the one it has when only one is there. Exclusive bounds move one step in.
func numberRange(s map[string]any, step float64) (lo, hi float64) {
	loV, hasLo := floatOf(s["minimum"])
	hiV, hasHi := floatOf(s["maximum"])
	if v, ok := floatOf(s["exclusiveMinimum"]); ok {
		loV, hasLo = v+step, true
	}
	if v, ok := floatOf(s["exclusiveMaximum"]); ok {
		hiV, hasHi = v-step, true
	}
	const span = 100
	switch {
	case hasLo && hasHi:
		return loV, max(loV, hiV)
	case hasLo:
		return loV, loV + span
	case hasHi:
		return hiV - span, hiV
	}
	return 0, span
}

func (g *generator) integer(s map[string]any) any {
	lo, hi := numberRange(s, 1)
	lo, hi = math.Ceil(lo), math.Floor(hi)
	if m, ok := floatOf(s["multipleOf"]); ok && m >= 1 {
		first := math.Ceil(lo/m) * m
		if first <= hi {
			return int64(first + m*float64(g.rng.intn(int((hi-first)/m)+1)))
		}
	}
	return int64(lo) + int64(g.rng.intn(int(hi-lo)+1))
}

func (g *generator) number(s map[string]any) any {
	lo, hi := numberRange(s, 0.01)
	if m, ok := floatOf(s["multipleOf"]); ok && m > 0 {
		first := math.Ceil(lo/m) * m
		if first <= hi {
			return first + m*float64(g.rng.intn(int((hi-first)/m)+1))
		}
	}
	const cents = 100
	v := lo + (hi-lo)*float64(g.rng.intn(cents+1))/cents
	return math.Round(v*cents) / cents
}

func (g *generator) text(s map[string]any) any {
	if f, _ := s["format"].(string); f != "" {
		if v, ok := g.formatted(f); ok {
			return v
		}
	}
	lo, hi := intBound(s["minLength"], 0), intBound(s["maxLength"], -1)
	n := synthStringLen
	if hi >= 0 {
		n = min(n, hi)
	}
	n = max(n, lo)
	return g.letters(n)
}

func (g *generator) letters(n int) string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz"
	var b strings.Builder
	for range n {
		b.WriteByte(alphabet[g.rng.intn(len(alphabet))])
	}
	return b.String()
}

func (g *generator) formatted(format string) (string, bool) {
	const day = 24 * time.Hour
	base := time.Date(2024, time.January, 1, 0, 0, 0, 0, time.UTC) // the formatted strings start here
	at := base.Add(time.Duration(g.rng.intn(365))*day + time.Duration(g.rng.intn(86400))*time.Second)
	switch format {
	case "date-time":
		return at.Format(time.RFC3339), true
	case "date":
		return at.Format(time.DateOnly), true
	case "time":
		return at.Format("15:04:05"), true
	case "email":
		return g.letters(6) + "@example.com", true
	case "uuid":
		var b [16]byte
		for i := range b {
			b[i] = byte(g.rng.next()) //nolint:gosec // the low byte is what is wanted
		}
		b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
		return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), true
	case "uri", "url", "iri":
		return "https://example.com/" + g.letters(6), true
	case "hostname":
		return g.letters(6) + ".example.com", true
	case "ipv4":
		return fmt.Sprintf("192.0.2.%d", g.rng.intn(254)+1), true // TEST-NET-1 (RFC 5737)
	case "ipv6":
		return fmt.Sprintf("2001:db8::%x", g.rng.intn(0xffff)+1), true // documentation range (RFC 3849)
	case "byte":
		return base64.StdEncoding.EncodeToString([]byte(g.letters(6))), true
	case "password":
		return g.letters(12), true
	}
	return "", false
}
