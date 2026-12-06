// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

// minSharedFields is how many properties an object needs before the same names in two places say anything: two objects
// that both have {id, name} are common and unrelated.
const minSharedFields = 3

// schemaInput is one stored schema as the page reads it.
type schemaInput struct {
	Request string // the request's path
	Node    string // the tree row that opens it
	Part    flowi.SchemaPart
	Source  flowi.SchemaSource
	Schema  schemainfer.Schema
}

// PageWhere is a place in one request's schemas: which request, which part, and where in it.
type PageWhere struct {
	Request string `json:"request"`
	Node    string `json:"node"`
	Part    string `json:"part"`  // request body, response 200 …
	Where   string `json:"where"` // $ for the whole body, then .field and [] for the items of a list
}

// PageSchemaPart is one stored schema of a request.
type PageSchemaPart struct {
	Label  string `json:"label"`
	Source string `json:"source"` // inferred, openapi or user
	Fields int    `json:"fields"` // properties at the top
}

// PageSchemaRequest is a request and the schemas stored for it.
type PageSchemaRequest struct {
	Request string           `json:"request"`
	Node    string           `json:"node"`
	Parts   []PageSchemaPart `json:"parts"`
}

// PageRef is a request, named.
type PageRef struct {
	Name string `json:"name"`
	Node string `json:"node"`
}

// PageShape is a set of field names that several requests share: the same object, in all likelihood.
type PageShape struct {
	Name     string      `json:"name"`   // after where it sits most often
	Fields   []string    `json:"fields"` // sorted
	Requests int         `json:"requests"`
	Where    []PageWhere `json:"where"`
}

// PageVariant is one type a field has, and where.
type PageVariant struct {
	Type  string      `json:"type"`
	Where []PageWhere `json:"where"`
}

// PageConflict is a field name that is one type in some places and another in others.
type PageConflict struct {
	Field    string        `json:"field"`
	Variants []PageVariant `json:"variants"`
}

// PageSchemas is what the schemas stored for a collection add up to. These are facts about what was seen, not
// decisions: nothing here says two shapes are the same thing.
type PageSchemas struct {
	Total     int                 `json:"total"`
	Inferred  int                 `json:"inferred"`  // learned from sends
	Document  int                 `json:"document"`  // from an API document
	Edited    int                 `json:"edited"`    // written by hand
	Requests  []PageSchemaRequest `json:"requests"`  // with at least one schema
	Without   []PageRef           `json:"without"`   // with none yet
	Shapes    []PageShape         `json:"shapes"`    // seen in more than one request
	Conflicts []PageConflict      `json:"conflicts"` // fields whose type differs between places
	Links     PageLinks           `json:"links"`     // where the inputs of the requests could come from
}

// schemasOf takes stock of the stored schemas: which requests have them and where they came from, the objects that
// several requests share (same field names), and the fields that are one type here and another there.
func schemasOf(c model.Collection, in []schemaInput) PageSchemas {
	out := PageSchemas{Requests: []PageSchemaRequest{}, Without: []PageRef{}, Shapes: []PageShape{}, Conflicts: []PageConflict{}}
	byRequest := map[string]int{}
	shapes := map[string][]PageWhere{}
	fieldTypes := map[string]map[string][]PageWhere{}
	for _, s := range in {
		out.Total++
		switch s.Source {
		case flowi.SchemaOpenAPI:
			out.Document++
		case flowi.SchemaUser:
			out.Edited++
		default:
			out.Inferred++
		}
		idx, ok := byRequest[s.Request]
		if !ok {
			idx = len(out.Requests)
			byRequest[s.Request] = idx
			out.Requests = append(out.Requests, PageSchemaRequest{Request: s.Request, Node: s.Node, Parts: []PageSchemaPart{}})
		}
		label := schemaPartLabel(s.Part)
		out.Requests[idx].Parts = append(out.Requests[idx].Parts, PageSchemaPart{Label: label, Source: string(s.Source), Fields: topFields(s.Schema)})
		walkSchema(s.Schema, "$", func(path string, node map[string]any) {
			where := PageWhere{Request: s.Request, Node: s.Node, Part: label, Where: path}
			props, _ := node["properties"].(map[string]any)
			if len(props) >= minSharedFields {
				key := strings.Join(sortedKeys(props), "\x00")
				shapes[key] = append(shapes[key], where)
			}
			for name, v := range props {
				sub, _ := v.(map[string]any)
				t := typeKey(sub)
				if t == "" {
					continue
				}
				if fieldTypes[name] == nil {
					fieldTypes[name] = map[string][]PageWhere{}
				}
				fieldTypes[name][t] = append(fieldTypes[name][t], PageWhere{Request: s.Request, Node: s.Node, Part: label, Where: path + "." + name})
			}
		})
	}
	for _, r := range c.Requests {
		if _, ok := byRequest[r.Path]; !ok {
			out.Without = append(out.Without, PageRef{Name: r.Path, Node: "r:" + string(c.Manifest.ID) + ":" + string(r.ID)})
		}
	}
	slices.SortFunc(out.Without, func(a, b PageRef) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(out.Requests, func(a, b PageSchemaRequest) int { return strings.Compare(a.Request, b.Request) })

	for key, where := range shapes {
		where = dedupeWhere(where)
		requests := distinctRequests(where)
		if requests < 2 {
			continue
		}
		out.Shapes = append(out.Shapes, PageShape{Name: shapeName(where), Fields: strings.Split(key, "\x00"), Requests: requests, Where: where})
	}
	sort.Slice(out.Shapes, func(i, j int) bool {
		a, b := out.Shapes[i], out.Shapes[j]
		if a.Requests != b.Requests {
			return a.Requests > b.Requests
		}
		return strings.Join(a.Fields, ",") < strings.Join(b.Fields, ",")
	})
	for name, types := range fieldTypes {
		if len(types) < 2 {
			continue
		}
		cf := PageConflict{Field: name}
		for t, where := range types {
			cf.Variants = append(cf.Variants, PageVariant{Type: t, Where: dedupeWhere(where)})
		}
		slices.SortFunc(cf.Variants, func(a, b PageVariant) int {
			if len(a.Where) != len(b.Where) {
				return len(b.Where) - len(a.Where)
			}
			return strings.Compare(a.Type, b.Type)
		})
		out.Conflicts = append(out.Conflicts, cf)
	}
	sort.Slice(out.Conflicts, func(i, j int) bool {
		a, b := out.Conflicts[i], out.Conflicts[j]
		if na, nb := conflictSize(a), conflictSize(b); na != nb {
			return na > nb
		}
		return a.Field < b.Field
	})
	return out
}

func conflictSize(c PageConflict) int {
	n := 0
	for _, v := range c.Variants {
		n += len(v.Where)
	}
	return n
}

func schemaPartLabel(p flowi.SchemaPart) string {
	switch p.Kind {
	case "response":
		return "response " + strconv.Itoa(p.Status)
	case "message":
		return "received messages"
	}
	return "request body"
}

// topFields counts the properties at the top of a schema, looking through a list to its items.
func topFields(s map[string]any) int {
	if items, ok := s["items"].(map[string]any); ok {
		return topFields(items)
	}
	props, _ := s["properties"].(map[string]any)
	return len(props)
}

// walkSchema visits every object schema in s, with the path to it: $ is the whole body, .field goes into a property and
// [] into the items of a list.
func walkSchema(s map[string]any, path string, visit func(path string, node map[string]any)) {
	if s == nil {
		return
	}
	if props, ok := s["properties"].(map[string]any); ok {
		visit(path, s)
		for _, name := range sortedKeys(props) {
			if sub, ok := props[name].(map[string]any); ok {
				walkSchema(sub, path+"."+name, visit)
			}
		}
	}
	if items, ok := s["items"].(map[string]any); ok {
		walkSchema(items, path+"[]", visit)
	}
}

// typeKey names a schema's type for comparing: "string", "number" (integers and numbers are one), "object", "array",
// several joined with "|" and null left out. "" when it says none.
func typeKey(s map[string]any) string {
	var ts []string
	switch t := s["type"].(type) {
	case string:
		ts = []string{t}
	case []any:
		for _, x := range t {
			if str, ok := x.(string); ok {
				ts = append(ts, str)
			}
		}
	}
	var kept []string
	for _, t := range ts {
		switch t {
		case "null":
			continue
		case "integer":
			t = "number"
		}
		if !slices.Contains(kept, t) {
			kept = append(kept, t)
		}
	}
	slices.Sort(kept)
	return strings.Join(kept, "|")
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// dedupeWhere drops a place listed twice and puts them in a steady order.
func dedupeWhere(in []PageWhere) []PageWhere {
	out := slices.Clone(in)
	slices.SortFunc(out, func(a, b PageWhere) int {
		return strings.Compare(a.Request+"\x00"+a.Part+"\x00"+a.Where, b.Request+"\x00"+b.Part+"\x00"+b.Where)
	})
	return slices.CompactFunc(out, func(a, b PageWhere) bool { return a == b })
}

func distinctRequests(where []PageWhere) int {
	seen := map[string]bool{}
	for _, w := range where {
		seen[w.Request] = true
	}
	return len(seen)
}

// shapeName names a shape after the field it most often sits under ("user" for $.user and $.items[].user), or "body"
// when it is mostly the whole body.
func shapeName(where []PageWhere) string {
	counts := map[string]int{}
	for _, w := range where {
		name := "body"
		if i := strings.LastIndex(w.Where, "."); i >= 0 {
			name = strings.TrimSuffix(w.Where[i+1:], "[]")
		}
		counts[name]++
	}
	best, n := "body", 0
	for _, name := range sortedKeysInt(counts) {
		if counts[name] > n {
			best, n = name, counts[name]
		}
	}
	return best
}

func sortedKeysInt(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
