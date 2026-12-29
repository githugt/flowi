// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// Limits of a shape summary: enough to see what is in a payload, never enough to fill the context.
const (
	shapeDepth   = 3
	shapeKeys    = 10
	shapeSample  = 2
	shapeString  = 40
	shapeLines   = 5
	shapeLineLen = 120
)

// Shape describes a payload without holding it: its kind, its size, and an outline of what is inside.
type Shape struct {
	Kind        string `json:"kind"` // json, text or binary
	ContentType string `json:"content_type,omitempty"`
	Bytes       int    `json:"bytes"`
	Lines       int    `json:"lines,omitempty"`
	// Outline is, for JSON, the structure with example values; for text, its first lines.
	Outline any `json:"outline,omitempty"`
}

// Summarize returns the shape of data. contentType is the one the payload was served with, when it is known.
func Summarize(data []byte, contentType string) Shape {
	sh := Shape{ContentType: contentType, Bytes: len(data)}
	if !utf8.Valid(data) {
		sh.Kind = "binary"
		return sh
	}
	var v any
	if err := json.Unmarshal(data, &v); err == nil {
		sh.Kind = "json"
		sh.Outline = outline(v, 0)
		return sh
	}
	sh.Kind = "text"
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	sh.Lines = len(lines)
	first := make([]string, 0, shapeLines)
	for _, l := range lines[:min(len(lines), shapeLines)] {
		first = append(first, clip(l, shapeLineLen))
	}
	sh.Outline = first
	return sh
}

// outline is v with long things cut: scalars show a short example, objects their first keys, arrays their length and the
// outline of their first items.
func outline(v any, depth int) any {
	switch t := v.(type) {
	case map[string]any:
		if depth >= shapeDepth {
			return fmt.Sprintf("{%d keys}", len(t))
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out := map[string]any{}
		for _, k := range keys[:min(len(keys), shapeKeys)] {
			out[k] = outline(t[k], depth+1)
		}
		if len(keys) > shapeKeys {
			out["…"] = fmt.Sprintf("+%d more keys", len(keys)-shapeKeys)
		}
		return out
	case []any:
		out := map[string]any{"array": len(t)}
		if len(t) > 0 && depth < shapeDepth {
			sample := make([]any, 0, shapeSample)
			for _, it := range t[:min(len(t), shapeSample)] {
				sample = append(sample, outline(it, depth+1))
			}
			out["first"] = sample
		}
		return out
	case string:
		return clip(t, shapeString)
	default:
		return t
	}
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n]) + "…"
}
