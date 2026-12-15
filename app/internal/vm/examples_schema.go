// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/schemainfer"
)

// SchemaRow is one field of a schema, as the Schema panel lists it: its path (a.b, or items[].id for an array's
// elements), its types ("string | null"), its format, and how often the examples have it.
type SchemaRow struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Format   string `json:"format,omitempty"`
	Seen     int    `json:"seen"`
	Total    int    `json:"total"`
	Required bool   `json:"required"`
}

// SchemaChange is one difference an edit makes to an inferred schema.
type SchemaChange struct {
	Kind   string `json:"kind"` // add, del, type, loose or tight
	Path   string `json:"path"`
	Detail string `json:"detail"`
}

// The kinds of SchemaChange.
const (
	ChangeAdd   = "add"   // a field the schema did not have
	ChangeDel   = "del"   // a field no example has any more
	ChangeType  = "type"  // a field whose type changes
	ChangeLoose = "loose" // a required field that becomes optional
	ChangeTight = "tight" // an optional field that becomes required
)

type exampleField struct{ typ, format string }

// exampleFields are the fields of one body, by path.
type exampleFields struct {
	from    string
	name    string // the file's name
	version string // of a saved response
	saved   bool
	order   []string
	by      map[string]exampleField
}

var (
	exampleUUIDText = regexp.MustCompile(`^\{\{\s*uuid\s*\}\}$|^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-`)
	exampleTimeText = regexp.MustCompile(`^\{\{\s*now\s*\}\}$|^\d{4}-\d\d-\d\dT`)
)

// fieldsOf flattens a decoded JSON body: every key at every depth, an array's elements through its first element. A
// body that is an array of objects (rows) lists the columns of its first row.
func exampleFieldsOf(body any) exampleFields {
	f := exampleFields{by: map[string]exampleField{}}
	if rows, ok := body.([]any); ok {
		if len(rows) == 0 {
			return f
		}
		body = rows[0]
	}
	f.walk(body, "")
	return f
}

func (f *exampleFields) walk(v any, prefix string) {
	m, ok := v.(map[string]any)
	if !ok {
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		x, path := m[k], prefix+k
		info := exampleField{typ: exampleTypeNameOf(x)}
		if s, ok := x.(string); ok {
			switch {
			case exampleUUIDText.MatchString(s):
				info.format = "uuid"
			case exampleTimeText.MatchString(s):
				info.format = "date-time"
			}
		}
		f.order = append(f.order, path)
		f.by[path] = info
		switch t := x.(type) {
		case map[string]any:
			f.walk(t, path+".")
		case []any:
			if len(t) > 0 {
				f.walk(t[0], path+"[].")
			}
		}
	}
}

func exampleTypeNameOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case json.Number:
		if strings.ContainsAny(string(x), ".eE") {
			return "number"
		}
		return "integer"
	case float64:
		if x == float64(int64(x)) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "string"
}

// inferExampleRows is the schema the bodies teach: each field with the types seen, how many bodies have it, and whether all
// do (it is then required). The rows keep the order the fields were first seen.
func inferExampleRows(samples []exampleFields) []SchemaRow {
	var rows []SchemaRow
	index := map[string]int{}
	types := map[string][]string{}
	for _, s := range samples {
		for _, p := range s.order {
			i, ok := index[p]
			if !ok {
				i = len(rows)
				index[p] = i
				rows = append(rows, SchemaRow{Path: p, Total: len(samples)})
			}
			rows[i].Seen++
			info := s.by[p]
			if !slices.Contains(types[p], info.typ) {
				types[p] = append(types[p], info.typ)
			}
			if info.format != "" {
				rows[i].Format = info.format
			}
		}
	}
	for i := range rows {
		rows[i].Type = strings.Join(types[rows[i].Path], " | ")
		rows[i].Required = rows[i].Seen == rows[i].Total
	}
	return rows
}

// diffRows says what changes when a schema of before becomes the one of after.
func diffExampleRows(before, after []SchemaRow) []SchemaChange {
	was := map[string]SchemaRow{}
	for _, r := range before {
		was[r.Path] = r
	}
	now := map[string]bool{}
	var out []SchemaChange
	for _, r := range after {
		now[r.Path] = true
		old, ok := was[r.Path]
		switch {
		case !ok:
			out = append(out, SchemaChange{Kind: ChangeAdd, Path: r.Path, Detail: exampleRequiredWord(r.Required)})
		default:
			if old.Type != r.Type {
				out = append(out, SchemaChange{Kind: ChangeType, Path: r.Path, Detail: old.Type + " → " + r.Type})
			}
			if old.Required && !r.Required {
				out = append(out, SchemaChange{Kind: ChangeLoose, Path: r.Path})
			}
			if !old.Required && r.Required {
				out = append(out, SchemaChange{Kind: ChangeTight, Path: r.Path})
			}
		}
	}
	for _, r := range before {
		if !now[r.Path] {
			out = append(out, SchemaChange{Kind: ChangeDel, Path: r.Path, Detail: "was " + exampleRequiredWord(r.Required)})
		}
	}
	return out
}

func exampleRequiredWord(required bool) string {
	if required {
		return "required"
	}
	return "optional"
}

// SchemaProblem is one way a body does not fit a specified schema.
type SchemaProblem struct {
	From    string `json:"from"`
	Message string `json:"message"`
	Saved   bool   `json:"saved,omitempty"`
	// Name and Version find the example or saved response the problem is in.
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	// Unknown is set for a field the schema does not list, which "Add the new fields" can fix.
	Unknown string `json:"unknown,omitempty"`
}

// problemsOf checks a body against a specified schema's rows.
func exampleProblemsOf(s exampleFields, rows []SchemaRow) []SchemaProblem {
	var out []SchemaProblem
	add := func(msg, unknown string) {
		out = append(out, SchemaProblem{From: s.from, Saved: s.saved, Name: s.name, Version: s.version, Message: msg, Unknown: unknown})
	}
	listed := map[string]bool{}
	for _, r := range rows {
		listed[r.Path] = true
		got, ok := s.by[r.Path]
		switch {
		case !ok:
			if r.Required && !hasMissingExampleParent(s, r.Path) {
				add(fmt.Sprintf("“%s” is required but missing", r.Path), "")
			}
		case !exampleTypeFits(r.Type, got.typ):
			add(fmt.Sprintf("“%s” should be %s, is %s", r.Path, r.Type, got.typ), "")
		}
	}
	for _, p := range s.order {
		if !listed[p] {
			add(fmt.Sprintf("“%s” is not in the schema", p), p)
		}
	}
	return out
}

// hasMissingParent is true when the parent of path (a for a.b and for a[].b) is itself missing: only the parent is
// reported then.
func hasMissingExampleParent(s exampleFields, path string) bool {
	i := strings.LastIndex(path, ".")
	if i < 0 {
		return false
	}
	_, ok := s.by[strings.TrimSuffix(path[:i], "[]")]
	return !ok
}

func exampleTypeFits(allowed, got string) bool {
	return slices.ContainsFunc(strings.Split(allowed, " | "), func(t string) bool {
		return t == got || (t == "number" && got == "integer")
	})
}

// schemaOfRows is the JSON Schema a list of rows stands for (a list of rows of it when asRows). Dotted paths nest, "[]" steps into an array's items, and
// a field is required when its row says so.
func schemaOfRows(rows []SchemaRow, asRows bool) schemainfer.Schema {
	root := schemainfer.Schema{"type": "object"}
	for _, r := range rows {
		node := ensureExampleObject(root)
		parts := splitExamplePath(r.Path)
		for i, part := range parts {
			last := i == len(parts)-1
			props := node["properties"].(map[string]any) //nolint:forcetypeassert // ensureObject made it
			child, _ := props[part.name].(schemainfer.Schema)
			if child == nil {
				child = schemainfer.Schema{}
				props[part.name] = child
			}
			if last {
				applyExampleRow(child, r)
				if r.Required {
					addExampleRequired(node, part.name)
				}
				break
			}
			if part.array {
				child["type"] = "array"
				items, _ := child["items"].(schemainfer.Schema)
				if items == nil {
					items = schemainfer.Schema{}
					child["items"] = items
				}
				node = ensureExampleObject(items)
			} else {
				child["type"] = "object"
				node = ensureExampleObject(child)
			}
		}
	}
	if asRows {
		return schemainfer.Schema{"type": "array", "items": root}
	}
	return root
}

type examplePathPart struct {
	name  string
	array bool // the next step goes into this field's items
}

// splitPath cuts "a.b[].c" into a, b (array) and c.
func splitExamplePath(path string) []examplePathPart {
	var out []examplePathPart
	for _, seg := range strings.Split(path, ".") {
		name, array := strings.CutSuffix(seg, "[]")
		out = append(out, examplePathPart{name: name, array: array})
	}
	return out
}

func ensureExampleObject(s schemainfer.Schema) schemainfer.Schema {
	if _, ok := s["properties"].(map[string]any); !ok {
		s["properties"] = map[string]any{}
	}
	if s["type"] == nil {
		s["type"] = "object"
	}
	return s
}

func applyExampleRow(s schemainfer.Schema, r SchemaRow) {
	types := strings.Split(r.Type, " | ")
	switch {
	case len(types) == 1 && types[0] != "":
		s["type"] = types[0]
	case len(types) > 1:
		out := make([]any, len(types))
		for i, t := range types {
			out[i] = t
		}
		s["type"] = out
	}
	if r.Format != "" {
		s["format"] = r.Format
	}
}

func addExampleRequired(node schemainfer.Schema, name string) {
	req, _ := node["required"].([]any)
	for _, x := range req {
		if x == name {
			return
		}
	}
	node["required"] = append(req, name)
}

// rowsOfSchema reads a stored JSON Schema back into rows: what the Schema panel shows of a specified schema.
func rowsOfSchema(s schemainfer.Schema) []SchemaRow {
	var rows []SchemaRow
	var walk func(node schemainfer.Schema, prefix string)
	walk = func(node schemainfer.Schema, prefix string) {
		props, _ := node["properties"].(map[string]any)
		if props == nil {
			props, _ = node["properties"].(schemainfer.Schema)
		}
		names := make([]string, 0, len(props))
		for n := range props {
			names = append(names, n)
		}
		sort.Strings(names)
		required := exampleRequiredSet(node)
		for _, n := range names {
			child, _ := props[n].(map[string]any)
			row := SchemaRow{Path: prefix + n, Type: exampleTypeText(child), Required: required[n]}
			row.Format, _ = child["format"].(string)
			rows = append(rows, row)
			switch {
			case row.Type == "object" || strings.HasPrefix(row.Type, "object |"):
				walk(child, row.Path+".")
			case row.Type == "array":
				if items, ok := child["items"].(map[string]any); ok {
					walk(items, row.Path+"[].")
				}
			}
		}
	}
	walk(unwrapExampleRoot(s), "")
	return rows
}

// unwrapRoot lets a schema whose body is an array of rows list the columns of its items.
func unwrapExampleRoot(s schemainfer.Schema) schemainfer.Schema {
	if items, ok := s["items"].(map[string]any); ok && s["type"] == "array" {
		return items
	}
	return s
}

func exampleRequiredSet(node schemainfer.Schema) map[string]bool {
	out := map[string]bool{}
	switch r := node["required"].(type) {
	case []any:
		for _, x := range r {
			if s, ok := x.(string); ok {
				out[s] = true
			}
		}
	case []string:
		for _, s := range r {
			out[s] = true
		}
	}
	return out
}

func exampleTypeText(s map[string]any) string {
	switch t := s["type"].(type) {
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, x := range t {
			if str, ok := x.(string); ok {
				parts = append(parts, str)
			}
		}
		return strings.Join(parts, " | ")
	}
	return ""
}

// sampleBodyOf is a body that fits the rows: the top-level fields with a plain value of each type, {{uuid}} for an id
// and {{now}} for a time. asRows says the body is a list of rows (a dataset), so it is a one-row array.
func sampleBodyOf(rows []SchemaRow, asRows bool) string {
	o := map[string]any{}
	for _, r := range rows {
		if strings.ContainsAny(r.Path, ".[") {
			continue
		}
		first := strings.Split(r.Type, " | ")[0]
		switch {
		case r.Format == "uuid":
			o[r.Path] = "{{uuid}}"
		case r.Format == "date-time":
			o[r.Path] = "{{now}}"
		case first == "string":
			o[r.Path] = "string"
		case first == "integer" || first == "number":
			o[r.Path] = 0
		case first == "boolean":
			o[r.Path] = true
		case first == "array":
			o[r.Path] = []any{}
		case first == "object":
			o[r.Path] = map[string]any{}
		default:
			o[r.Path] = nil
		}
	}
	var v any = o
	if asRows {
		v = []any{o}
	}
	out, _ := json.MarshalIndent(v, "", "  ") // plain maps always encode
	return string(out)
}
