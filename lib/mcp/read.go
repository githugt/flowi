// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/theory/jsonpath"
)

// ReadOptions pick a slice of a payload. Path is a JSON Pointer ("/items/3/id") or a JSONPath ("$.items[?@.ok==false]"),
// for a JSON payload. Offset and Limit page through an array or the lines of a text. Grep keeps the lines holding a word,
// with Context lines around each.
type ReadOptions struct {
	Path    string
	Offset  int
	Limit   int
	Grep    string
	Context int
}

// Slice is what a read returns. Exactly one of Value, Lines and Text carries the data.
type Slice struct {
	Handle string `json:"handle"`
	Label  string `json:"label,omitempty"`
	Path   string `json:"path,omitempty"`
	Value  any    `json:"value,omitempty"`
	Text   string `json:"text,omitempty"`
	// Total is how many items or lines there were before paging; Offset and NextOffset page through them.
	Total      int    `json:"total,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	NextOffset int    `json:"next_offset,omitempty"`
	Note       string `json:"note,omitempty"`
	// Outline is given instead of a value too large for the budget, so the model can narrow its path.
	Outline any `json:"outline,omitempty"`
}

// Read returns the slice of the blob that o asks for, within budget bytes of text.
func (b *Blob) Read(o ReadOptions, budget int) (Slice, *Failure) {
	s := Slice{Handle: b.Handle, Label: b.Label, Path: o.Path}
	if !utf8.Valid(b.Data) {
		return s, Fail(CodeInvalidArguments, "%s is binary (%s, %d bytes) and cannot be read as text", b.Handle, b.ContentType, len(b.Data))
	}
	var doc any
	isJSON := json.Unmarshal(b.Data, &doc) == nil
	if isJSON && o.Grep == "" {
		return readJSON(s, doc, o, budget)
	}
	return readText(s, string(b.Data), o, budget), nil
}

func readJSON(s Slice, doc any, o ReadOptions, budget int) (Slice, *Failure) {
	value := doc
	if o.Path != "" {
		v, f := selectPath(doc, o.Path)
		if f != nil {
			return s, f
		}
		value = v
	}
	if arr, ok := value.([]any); ok && (o.Offset > 0 || o.Limit > 0 || tooBig(value, budget)) {
		return pageArray(s, arr, o, budget), nil
	}
	if str, ok := value.(string); ok && len(str) > budget {
		return readText(s, str, ReadOptions{Offset: o.Offset, Limit: o.Limit}, budget), nil
	}
	if tooBig(value, budget) {
		s.Outline = outline(value, 0)
		s.Note = fmt.Sprintf("the value is %d bytes, over the %d byte budget: narrow Path to one of the keys shown", len(compactJSON(value)), budget)
		return s, nil
	}
	s.Value = value
	return s, nil
}

func tooBig(v any, budget int) bool { return len(compactJSON(v)) > budget }

// pageArray returns the items from Offset on, as many as o.Limit allows and the budget holds.
func pageArray(s Slice, arr []any, o ReadOptions, budget int) Slice {
	s.Total, s.Offset = len(arr), min(max(o.Offset, 0), len(arr))
	rest := arr[s.Offset:]
	if o.Limit > 0 && o.Limit < len(rest) {
		rest = rest[:o.Limit]
	}
	n := len(rest)
	for n > 1 && tooBig(rest[:n], budget) {
		n = n * 3 / 4
		if n < 1 {
			n = 1
		}
	}
	rest = rest[:n]
	if len(rest) == 1 && tooBig(rest, budget) {
		s.Outline = outline(rest[0], 0)
		s.Note = fmt.Sprintf("item %d alone is over the budget: narrow Path to look inside it", s.Offset)
		s.NextOffset = s.Offset + 1
		return s
	}
	s.Value = rest
	if end := s.Offset + len(rest); end < s.Total {
		s.NextOffset = end
		s.Note = fmt.Sprintf("items %d to %d of %d; read again with offset %d for the rest", s.Offset, end-1, s.Total, end)
	}
	return s
}

func readText(s Slice, text string, o ReadOptions, budget int) Slice {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if o.Grep != "" {
		lines, s = grepLines(s, lines, o)
	}
	s.Total = len(lines)
	s.Offset = min(max(o.Offset, 0), len(lines))
	rest := lines[s.Offset:]
	if o.Limit > 0 && o.Limit < len(rest) {
		rest = rest[:o.Limit]
	}
	var b strings.Builder
	taken := 0
	for _, l := range rest {
		if b.Len()+len(l)+1 > budget {
			if taken == 0 { // one line alone is over the budget: give its start
				b.WriteString(strings.ToValidUTF8(l[:min(len(l), budget)], ""))
				taken = 1
				s.Note = fmt.Sprintf("line %d is %d bytes and was cut at %d", s.Offset, len(l), budget)
			}
			break
		}
		b.WriteString(l + "\n")
		taken++
	}
	s.Text = strings.TrimRight(b.String(), "\n")
	if end := s.Offset + taken; end < s.Total {
		s.NextOffset = end
		if s.Note == "" {
			s.Note = fmt.Sprintf("lines %d to %d of %d; read again with offset %d for the rest", s.Offset, end-1, s.Total, end)
		}
	}
	return s
}

// grepLines keeps the lines holding o.Grep (case-insensitive) and Context lines around them, marking gaps.
func grepLines(s Slice, lines []string, o ReadOptions) ([]string, Slice) {
	needle := strings.ToLower(o.Grep)
	keep := make([]bool, len(lines))
	hits := 0
	for i, l := range lines {
		if strings.Contains(strings.ToLower(l), needle) {
			hits++
			for j := max(0, i-o.Context); j <= min(len(lines)-1, i+o.Context); j++ {
				keep[j] = true
			}
		}
	}
	var out []string
	gap := false
	for i, l := range lines {
		if !keep[i] {
			gap = true
			continue
		}
		if gap && len(out) > 0 {
			out = append(out, "--")
		}
		gap = false
		out = append(out, strconv.Itoa(i+1)+": "+l)
	}
	if hits == 0 {
		s.Note = fmt.Sprintf("no line holds %q", o.Grep)
	}
	return out, s
}

// selectPath evaluates a JSON Pointer or a JSONPath against doc. A path that matches nothing is not_found, with the keys
// that are there to pick from.
func selectPath(doc any, path string) (any, *Failure) {
	if strings.HasPrefix(path, "$") {
		p, err := jsonpath.Parse(path)
		if err != nil {
			return nil, Fail(CodeInvalidArguments, "the path %q is not a valid JSONPath: %s", path, firstLine(err.Error())).
				With("examples", []string{"$.items[0].id", "$.items[?@.status=='failed']", "/items/0/id"})
		}
		nodes := p.Select(doc)
		switch len(nodes) {
		case 0:
			return nil, Fail(CodeNotFound, "the path %q matches nothing", path).With("top_level", keysOf(doc))
		case 1:
			if !strings.ContainsAny(path, "*?:") && !strings.Contains(path, "..") {
				return nodes[0], nil
			}
		}
		return []any(nodes), nil
	}
	if !strings.HasPrefix(path, "/") {
		return nil, Fail(CodeInvalidArguments, "the path %q must start with / (JSON Pointer) or $ (JSONPath)", path)
	}
	cur := doc
	for i, raw := range strings.Split(path[1:], "/") {
		key := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		switch t := cur.(type) {
		case map[string]any:
			next, ok := t[key]
			if !ok {
				return nil, notFoundKey(path, i, key, keysOf(t))
			}
			cur = next
		case []any:
			n, err := strconv.Atoi(key)
			if err != nil || n < 0 || n >= len(t) {
				return nil, Fail(CodeNotFound, "%q is not an index of the array at %s (length %d)", key, prefix(path, i), len(t))
			}
			cur = t[n]
		default:
			return nil, Fail(CodeNotFound, "%s is a value, with nothing under %q", prefix(path, i), key)
		}
	}
	return cur, nil
}

func notFoundKey(path string, at int, key string, keys []string) *Failure {
	f := Fail(CodeNotFound, "there is no key %q at %s", key, prefix(path, at)).With("keys", keys)
	if near := Closest(key, keys, 3); len(near) > 0 {
		f = f.Suggesting(near...)
	}
	return f
}

// prefix is the part of path before its i-th segment, "/" for the root.
func prefix(path string, i int) string {
	parts := strings.Split(path[1:], "/")
	return "/" + strings.Join(parts[:i], "/")
}

func keysOf(v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if len(keys) > 20 {
		keys = append(keys[:20], fmt.Sprintf("… +%d more", len(keys)-20))
	}
	return keys
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
