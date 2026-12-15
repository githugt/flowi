// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"cmp"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// minSharedFields is how many properties an object needs before the same names in two places say anything: two objects
// that both have {id, name} are common and unrelated.
const minSharedFields = 3

// Where a stored schema came from. The values are those of the library's schema sources.
const (
	SchemaFromOpenAPI = "openapi"
	SchemaFromUser    = "user"
)

// StoredSchema is one schema stored for a request, as the inventory reads it.
type StoredSchema struct {
	Request string         // the request's path
	Node    string         // the tree row that opens it
	Kind    string         // "request", "response" or "message"
	Status  int            // for a response
	Source  string         // inferred, openapi or user
	Schema  map[string]any // the schema itself
}

// SchemaPlace is a place in one request's schemas: which request, which part, and where in it.
type SchemaPlace struct {
	Request string
	Node    string
	Kind    string // the part: request, response or message
	Status  int    // for a response
	Where   string // $ for the whole body, then .field and [] for the items of a list
}

// SchemaPart is one stored schema of a request.
type SchemaPart struct {
	Kind   string
	Status int
	Source string
	Fields int // properties at the top
}

// SchemaRequest is a request and the schemas stored for it.
type SchemaRequest struct {
	Request string
	Node    string
	Parts   []SchemaPart
}

// SchemaRef is a request, named by its path.
type SchemaRef struct {
	Name string
	Node string
}

// SchemaShape is a set of field names that several requests share: the same object, in all likelihood.
type SchemaShape struct {
	Name     string   // after where it sits most often
	Fields   []string // sorted
	Requests int
	Where    []SchemaPlace
}

// SchemaVariant is one type a field has, and where.
type SchemaVariant struct {
	Type  string
	Where []SchemaPlace
}

// SchemaConflict is a field name that is one type in some places and another in others.
type SchemaConflict struct {
	Field    string
	Variants []SchemaVariant
}

// SchemaInventory is what the schemas stored for a collection add up to. These are facts about what was seen, not
// decisions: nothing here says two shapes are the same thing.
type SchemaInventory struct {
	Total, Inferred, Document, Edited int
	Requests                          []SchemaRequest // with at least one schema
	Without                           []SchemaRef     // requests with none yet
	Shapes                            []SchemaShape   // seen in more than one request
	Conflicts                         []SchemaConflict
}

// InventoryOfSchemas takes stock of the stored schemas: which requests have them and where they came from, the objects
// that several requests share (same field names), and the fields that are one type here and another there.
func InventoryOfSchemas(c model.Collection, in []StoredSchema) SchemaInventory {
	out := SchemaInventory{Requests: []SchemaRequest{}, Without: []SchemaRef{}, Shapes: []SchemaShape{}, Conflicts: []SchemaConflict{}}
	byRequest := map[string]int{}
	shapes := map[string][]SchemaPlace{}
	fieldTypes := map[string]map[string][]SchemaPlace{}
	for _, s := range in {
		out.Total++
		switch s.Source {
		case SchemaFromOpenAPI:
			out.Document++
		case SchemaFromUser:
			out.Edited++
		default:
			out.Inferred++
		}
		idx, ok := byRequest[s.Request]
		if !ok {
			idx = len(out.Requests)
			byRequest[s.Request] = idx
			out.Requests = append(out.Requests, SchemaRequest{Request: s.Request, Node: s.Node, Parts: []SchemaPart{}})
		}
		out.Requests[idx].Parts = append(out.Requests[idx].Parts, SchemaPart{Kind: s.Kind, Status: s.Status, Source: s.Source, Fields: topFields(s.Schema)})
		walkSchema(s.Schema, "$", func(path string, node map[string]any) {
			where := SchemaPlace{Request: s.Request, Node: s.Node, Kind: s.Kind, Status: s.Status, Where: path}
			props, _ := node["properties"].(map[string]any)
			if len(props) >= minSharedFields {
				key := strings.Join(slices.Sorted(maps.Keys(props)), "\x00")
				shapes[key] = append(shapes[key], where)
			}
			for name, v := range props {
				sub, _ := v.(map[string]any)
				t := typeKey(sub)
				if t == "" {
					continue
				}
				if fieldTypes[name] == nil {
					fieldTypes[name] = map[string][]SchemaPlace{}
				}
				place := where
				place.Where = path + "." + name
				fieldTypes[name][t] = append(fieldTypes[name][t], place)
			}
		})
	}
	for _, r := range c.Requests {
		if _, ok := byRequest[r.Path]; !ok {
			out.Without = append(out.Without, SchemaRef{Name: r.Path, Node: RequestNode(c, r)})
		}
	}
	slices.SortFunc(out.Without, func(a, b SchemaRef) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(out.Requests, func(a, b SchemaRequest) int { return strings.Compare(a.Request, b.Request) })
	out.Shapes = sharedShapes(shapes)
	out.Conflicts = conflictingFields(fieldTypes)
	return out
}

// sharedShapes keeps the shapes that more than one request has, the most shared first.
func sharedShapes(shapes map[string][]SchemaPlace) []SchemaShape {
	out := []SchemaShape{}
	for key, where := range shapes {
		where = dedupePlaces(where)
		requests := distinctRequests(where)
		if requests < 2 {
			continue
		}
		out = append(out, SchemaShape{Name: shapeName(where), Fields: strings.Split(key, "\x00"), Requests: requests, Where: where})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Requests != b.Requests {
			return a.Requests > b.Requests
		}
		return strings.Join(a.Fields, ",") < strings.Join(b.Fields, ",")
	})
	return out
}

// conflictingFields keeps the field names that have more than one type, the most widespread first.
func conflictingFields(fieldTypes map[string]map[string][]SchemaPlace) []SchemaConflict {
	out := []SchemaConflict{}
	for name, types := range fieldTypes {
		if len(types) < 2 {
			continue
		}
		cf := SchemaConflict{Field: name}
		for t, where := range types {
			cf.Variants = append(cf.Variants, SchemaVariant{Type: t, Where: dedupePlaces(where)})
		}
		slices.SortFunc(cf.Variants, func(a, b SchemaVariant) int {
			if len(a.Where) != len(b.Where) {
				return len(b.Where) - len(a.Where)
			}
			return strings.Compare(a.Type, b.Type)
		})
		out = append(out, cf)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if na, nb := conflictSize(a), conflictSize(b); na != nb {
			return na > nb
		}
		return a.Field < b.Field
	})
	return out
}

func conflictSize(c SchemaConflict) int {
	n := 0
	for _, v := range c.Variants {
		n += len(v.Where)
	}
	return n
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
		for _, name := range slices.Sorted(maps.Keys(props)) {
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

// placeOrder is the order places are listed in: by request, then part, then where in it.
func placeOrder(a, b SchemaPlace) int {
	return cmp.Or(strings.Compare(a.Request, b.Request), strings.Compare(a.Kind, b.Kind), cmp.Compare(a.Status, b.Status), strings.Compare(a.Where, b.Where))
}

// dedupePlaces drops a place listed twice and puts them in a steady order.
func dedupePlaces(in []SchemaPlace) []SchemaPlace {
	out := slices.Clone(in)
	slices.SortFunc(out, placeOrder)
	return slices.CompactFunc(out, func(a, b SchemaPlace) bool { return a == b })
}

func distinctRequests(where []SchemaPlace) int {
	seen := map[string]bool{}
	for _, w := range where {
		seen[w.Request] = true
	}
	return len(seen)
}

// shapeName names a shape after the field it most often sits under ("user" for $.user and $.items[].user), or "body"
// when it is mostly the whole body.
func shapeName(where []SchemaPlace) string {
	counts := map[string]int{}
	for _, w := range where {
		name := "body"
		if i := strings.LastIndex(w.Where, "."); i >= 0 {
			name = strings.TrimSuffix(w.Where[i+1:], "[]")
		}
		counts[name]++
	}
	best, n := "body", 0
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		if counts[name] > n {
			best, n = name, counts[name]
		}
	}
	return best
}
