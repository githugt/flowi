// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/respdiff"
)

const compareMax = 2000 // rows listed

// ComparePosition is the choice to match list items by where they stand instead of by a field.
const ComparePosition = "position"

// CompareSide is one of the two things compared. A saved response has a status and headers; an environment, a saved
// run and pasted text have only a value or a text.
type CompareSide struct {
	Title   string
	Sub     string
	Root    string // what the paths of the value start with: "body", "vars", "steps" or ""
	Status  string // "200 OK"; "" when the side is not a response
	Headers []engine.Header
	Value   any    // decoded JSON
	Text    string // what is not JSON
}

// CompareOptions shape a comparison.
type CompareOptions struct {
	Key    string   `json:"key"` // the field list items are matched by; "" chooses, ComparePosition matches by position
	Ignore []string `json:"ignore"`
	All    bool     `json:"all"` // also list what is the same
}

// CompareRow is one place. Kind is changed, added (only in B), removed (only in A) or same.
type CompareRow struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Old    string `json:"old"`
	New    string `json:"new"`
	Ignore string `json:"ignore,omitempty"` // what to add to CompareOptions.Ignore to leave it out
}

// CompareIgnored names a place that is being left out.
type CompareIgnored struct {
	Pattern string `json:"pattern"`
	Name    string `json:"name"`
}

// CompareView is the comparison of two sides.
type CompareView struct {
	Rows     []CompareRow     `json:"rows"`
	Changed  int              `json:"changed"`
	OnlyA    int              `json:"onlyA"`
	OnlyB    int              `json:"onlyB"`
	Ignored  int              `json:"ignored"`
	Left     []CompareIgnored `json:"left"`
	More     int              `json:"more"`
	List     string           `json:"list,omitempty"` // the list whose items are matched
	Keys     []string         `json:"keys"`           // the fields they can be matched by
	Key      string           `json:"key"`
	Markdown string           `json:"markdown"`
}

// CompareSides compares a with b.
func CompareSides(a, b CompareSide, o CompareOptions) CompareView {
	v := CompareView{Rows: []CompareRow{}, Keys: []string{}, Left: ignoredNames(o.Ignore, rootOf(a, b))}
	if a.Status != "" && b.Status != "" {
		kind := "same"
		if a.Status != b.Status {
			kind = "changed"
		}
		if !slices.Contains(o.Ignore, "status") {
			v.Rows = append(v.Rows, CompareRow{Path: "status", Kind: kind, Old: a.Status, New: b.Status, Ignore: "status"})
		} else if kind != "same" {
			v.Ignored++
		}
		v.compareHeaders(a.Headers, b.Headers, o)
	}
	if a.Value != nil && b.Value != nil {
		v.compareValues(a.Value, b.Value, rootOf(a, b), o)
	} else {
		v.compareTexts(textSide(a), textSide(b), rootOf(a, b))
	}
	for _, r := range v.Rows {
		switch r.Kind {
		case "changed":
			v.Changed++
		case "added":
			v.OnlyB++
		case "removed":
			v.OnlyA++
		}
	}
	v.Markdown = compareMarkdown(a, b, v.Rows)
	return v
}

// rootOf is what paths start with when both sides agree, else "".
func rootOf(a, b CompareSide) string {
	if a.Root == b.Root {
		return a.Root
	}
	return ""
}

func (v *CompareView) compareHeaders(a, b []engine.Header, o CompareOptions) {
	ignored := map[string]bool{}
	for _, p := range o.Ignore {
		if name, ok := strings.CutPrefix(p, "header:"); ok {
			ignored[name] = true
		}
	}
	x, y := headerValues(a), headerValues(b)
	names := map[string]bool{}
	for k := range x {
		names[k] = true
	}
	for k := range y {
		names[k] = true
	}
	sorted := make([]string, 0, len(names))
	for k := range names {
		sorted = append(sorted, k)
	}
	slices.Sort(sorted)
	for _, k := range sorted {
		row := CompareRow{Path: "headers." + k, Kind: "same", Old: x[k], New: y[k], Ignore: "header:" + k}
		_, inA := x[k]
		_, inB := y[k]
		switch {
		case !inA:
			row.Kind = "added"
		case !inB:
			row.Kind = "removed"
		case x[k] != y[k]:
			row.Kind = "changed"
		}
		switch {
		case row.Kind == "same" && !o.All:
		case ignored[k]:
			if row.Kind != "same" {
				v.Ignored++
			}
		default:
			v.Rows = append(v.Rows, row)
		}
	}
}

// headerValues are the headers worth comparing by lower-case name: not the ones that change every time, and not
// credentials.
func headerValues(hs []engine.Header) map[string]string {
	out := map[string]string{}
	for _, h := range hs {
		k := strings.ToLower(h.Name)
		if respdiff.Volatile(k) || importers.SensitiveHeader(h.Name) {
			continue
		}
		if old, seen := out[k]; seen {
			out[k] = old + ", " + h.Value
			continue
		}
		out[k] = h.Value
	}
	return out
}

func (v *CompareView) compareValues(a, b any, root string, o CompareOptions) {
	list, keys := respdiff.ListKeys(a, b)
	if keys != nil {
		v.List, v.Keys = list, keys
		v.Key = o.Key
		if v.Key == "" {
			v.Key = ComparePosition
			if keys[0] == "id" {
				v.Key = "id"
			}
		}
	}
	key := v.Key
	if key == ComparePosition {
		key = ""
	}
	changes, more, ignored := respdiff.Tree(a, b, respdiff.TreeOptions{Max: compareMax, Ignore: o.Ignore, ListKey: key, All: o.All})
	v.More, v.Ignored = more, v.Ignored+ignored
	for _, c := range changes {
		row := CompareRow{Path: comparePath(c.Path, root), Kind: string(c.Kind), Old: c.Old, New: c.New, Ignore: c.Ignore}
		v.Rows = append(v.Rows, row)
	}
}

// comparePath writes $.orders[0].total as body.orders[0].total.
func comparePath(path, root string) string {
	rest := strings.TrimPrefix(path, "$")
	if root != "" {
		return root + rest
	}
	if rest = strings.TrimPrefix(rest, "."); rest != "" {
		return rest
	}
	return "value"
}

func textSide(s CompareSide) string {
	if s.Value == nil {
		return s.Text
	}
	b, err := json.MarshalIndent(s.Value, "", "  ")
	if err != nil {
		return fmt.Sprint(s.Value)
	}
	return string(b)
}

func (v *CompareView) compareTexts(a, b, root string) {
	a, _ = importers.RedactText(a, importers.Redacted)
	b, _ = importers.RedactText(b, importers.Redacted)
	changes, more := respdiff.Lines(a, b, compareMax)
	v.More = more
	if root != "" {
		root += " "
	}
	for _, c := range changes {
		v.Rows = append(v.Rows, CompareRow{Path: root + c.Path, Kind: string(c.Kind), Old: c.Old, New: c.New})
	}
}

func ignoredNames(patterns []string, root string) []CompareIgnored {
	out := []CompareIgnored{}
	for _, p := range patterns {
		name := comparePath(p, root)
		if h, ok := strings.CutPrefix(p, "header:"); ok {
			name = "headers." + h
		} else if p == "status" {
			name = "status"
		}
		out = append(out, CompareIgnored{Pattern: p, Name: name})
	}
	return out
}

// compareMarkdown is the differences as a table, for a ticket or a review.
func compareMarkdown(a, b CompareSide, rows []CompareRow) string {
	cell := func(s string) string { return strings.NewReplacer("|", `\|`, "\n", " ").Replace(s) }
	var out strings.Builder
	out.WriteString("**A**: " + a.Title + ", " + a.Sub + "\n**B**: " + b.Title + ", " + b.Sub + "\n\n")
	n := 0
	for _, r := range rows {
		if r.Kind == "same" {
			continue
		}
		if n == 0 {
			out.WriteString("| Where | A | B |\n|---|---|---|\n")
		}
		n++
		out.WriteString("| " + cell(r.Path) + " | " + cell(r.Old) + " | " + cell(r.New) + " |\n")
	}
	if n == 0 {
		out.WriteString("No differences.\n")
	}
	return out.String()
}

// PastedSide is text a person pasted: JSON is compared as values, anything else line by line.
func PastedSide(text string) CompareSide {
	lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1
	s := CompareSide{Title: "Pasted text", Sub: strconv.Itoa(lines) + " lines", Text: text}
	if lines == 1 {
		s.Sub = "1 line"
	}
	var value any
	if t := strings.TrimSpace(text); looksStructured(t) && json.Unmarshal([]byte(t), &value) == nil {
		s.Value = value
	}
	return s
}
