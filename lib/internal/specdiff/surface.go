// SPDX-License-Identifier: Apache-2.0

// Package specdiff says what changed between two versions of an OpenAPI description, in terms a person who calls the API
// cares about, and whether each change breaks a caller.
//
// A description is first reduced to its Surface: every operation with its parameters, the fields of its request body and
// of each response, and how it is secured, with $refs resolved and allOf merged. Two surfaces are compared by Diff, which
// gives one Change for each thing that differs; Apply makes a surface from another and its changes, so that applying the
// changes of a diff gives the other surface back (the property the tests rely on). Nothing here reads a collection or a
// file: it compares what it is given.
package specdiff

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

// ErrNotOpenAPI is returned for a document that is not an OpenAPI 3 description.
var ErrNotOpenAPI = errors.New("not an OpenAPI 3 description")

// Surface is what a caller of the API can see.
type Surface struct {
	// Operations are keyed by "METHOD /path/{param}".
	Operations map[string]Operation
}

// Operation is one method on one path.
type Operation struct {
	Method     string
	Path       string
	ID         string // the operationId; "" when it has none
	Deprecated bool
	Params     map[string]Param // keyed "in:name"
	Body       *Body
	Responses  map[string]Response // keyed by status: "200", "2XX", "default"
	Security   []string            // one entry for each way in: scheme names joined with "+", sorted
}

// Param is a path, query, header or cookie parameter.
type Param struct {
	In       string
	Name     string
	Required bool
	Type     string
	Enum     []string
}

// Body is the request body.
type Body struct {
	Required bool
	Media    []string
	Fields   map[string]Field
}

// Response is one response of an operation.
type Response struct {
	Media  []string
	Fields map[string]Field
}

// Field is one property of a body, at a path like "items[].price".
type Field struct {
	Type     string
	Required bool
	Nullable bool
	Enum     []string
}

// httpMethods are the keys of a path item that are operations.
func httpMethods() []string {
	return []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}
}

// maxDepth bounds how deep a schema is followed, so a recursive one ends.
const maxDepth = 8

// Parse reduces an OpenAPI 3 description (YAML or JSON) to its surface. Any other document, a Swagger 2.0 one included, is
// ErrNotOpenAPI: openapi.ToOpenAPI3 converts a Swagger one first.
func Parse(data []byte) (Surface, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return Surface{}, fmt.Errorf("reading the description: %w", err)
	}
	version, _ := doc["openapi"].(string)
	if !strings.HasPrefix(version, "3.") {
		return Surface{}, ErrNotOpenAPI
	}
	r := resolver{root: doc}
	s := Surface{Operations: map[string]Operation{}}
	paths, _ := doc["paths"].(map[string]any)
	for path, raw := range paths {
		item, _ := r.deref(raw).(map[string]any)
		for _, method := range httpMethods() {
			opRaw, ok := item[method]
			if !ok {
				continue
			}
			opMap, ok := r.deref(opRaw).(map[string]any)
			if !ok {
				continue
			}
			op := r.operation(strings.ToUpper(method), path, item, opMap, doc)
			s.Operations[op.Method+" "+op.Path] = op
		}
	}
	return s, nil
}

// resolver follows local $refs ("#/components/...") in one document.
type resolver struct{ root map[string]any }

// deref follows a reference chain of at most maxDepth links; anything else (a remote ref, a cycle) comes back unchanged.
func (r resolver) deref(v any) any {
	for i := 0; i < maxDepth; i++ {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		ref, ok := m["$ref"].(string)
		if !ok || !strings.HasPrefix(ref, "#/") {
			return v
		}
		next, found := r.lookup(ref)
		if !found {
			return v
		}
		v = next
	}
	return v
}

func (r resolver) lookup(ref string) (any, bool) {
	var cur any = r.root
	for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}
	return cur, true
}

func (r resolver) operation(method, path string, item, op, doc map[string]any) Operation {
	out := Operation{Method: method, Path: path, Params: map[string]Param{}, Responses: map[string]Response{}}
	out.ID, _ = op["operationId"].(string)
	out.Deprecated, _ = op["deprecated"].(bool)
	for _, list := range [][]any{asList(item["parameters"]), asList(op["parameters"])} { // the operation's override the path's
		for _, raw := range list {
			if p, ok := r.param(raw); ok {
				out.Params[p.In+":"+p.Name] = p
			}
		}
	}
	if body, ok := r.deref(op["requestBody"]).(map[string]any); ok {
		out.Body = r.body(body)
	}
	responses, _ := op["responses"].(map[string]any)
	for status, raw := range responses {
		if resp, ok := r.deref(raw).(map[string]any); ok {
			out.Responses[fmt.Sprint(status)] = r.response(resp)
		}
	}
	security, has := op["security"]
	if !has {
		security = doc["security"]
	}
	out.Security = securityOf(security)
	return out
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func (r resolver) param(raw any) (Param, bool) {
	m, ok := r.deref(raw).(map[string]any)
	if !ok {
		return Param{}, false
	}
	p := Param{}
	p.In, _ = m["in"].(string)
	p.Name, _ = m["name"].(string)
	p.Required, _ = m["required"].(bool)
	if p.In == "path" {
		p.Required = true // a path parameter always is
	}
	if p.Name == "" || p.In == "" {
		return Param{}, false
	}
	if schema, ok := r.deref(m["schema"]).(map[string]any); ok {
		f := r.scalarOf(schema)
		p.Type, p.Enum = f.Type, f.Enum
	}
	return p, true
}

// scalarOf is the type and enum a schema gives a parameter, an array as "array<type>".
func (r resolver) scalarOf(schema map[string]any) Field {
	merged := r.merge(schema, 0)
	f := Field{Type: typeOf(merged), Enum: enumOf(merged["enum"])}
	if f.Type == "array" {
		if items, ok := r.deref(merged["items"]).(map[string]any); ok {
			f.Type = "array<" + typeOf(r.merge(items, 0)) + ">"
		}
	}
	return f
}

func (r resolver) body(m map[string]any) *Body {
	b := &Body{Fields: map[string]Field{}}
	b.Required, _ = m["required"].(bool)
	b.Media, b.Fields = r.content(m["content"])
	return b
}

func (r resolver) response(m map[string]any) Response {
	media, fields := r.content(m["content"])
	return Response{Media: media, Fields: fields}
}

// content lists the media types and the fields of the schema of the first JSON one (or the first at all).
func (r resolver) content(raw any) ([]string, map[string]Field) {
	content, _ := r.deref(raw).(map[string]any)
	var media []string
	for k := range content {
		media = append(media, k)
	}
	slices.Sort(media)
	fields := map[string]Field{}
	pick := ""
	for _, k := range media {
		if strings.Contains(k, "json") {
			pick = k
			break
		}
	}
	if pick == "" && len(media) > 0 {
		pick = media[0]
	}
	if mt, ok := r.deref(content[pick]).(map[string]any); ok {
		if schema, ok := mt["schema"].(map[string]any); ok {
			r.flatten(schema, "", true, fields, nil, 0)
		}
	}
	return media, fields
}

// merge is a schema with its allOf parts folded in: their properties and required lists joined, the first type kept.
func (r resolver) merge(schema map[string]any, depth int) map[string]any {
	schema, _ = r.deref(schema).(map[string]any)
	parts := asList(schema["allOf"])
	if len(parts) == 0 || depth > maxDepth {
		return schema
	}
	out := map[string]any{}
	for k, v := range schema {
		if k != "allOf" {
			out[k] = v
		}
	}
	props := map[string]any{}
	var required []any
	for _, p := range append(parts, schema) {
		pm, ok := r.deref(p).(map[string]any)
		if !ok {
			continue
		}
		pm = r.merge(pm, depth+1)
		for k, v := range pm {
			switch k {
			case "properties":
				for name, prop := range v.(map[string]any) {
					props[name] = prop
				}
			case "required":
				required = append(required, asList(v)...)
			default:
				if _, set := out[k]; !set {
					out[k] = v
				}
			}
		}
	}
	if len(props) > 0 {
		out["properties"] = props
	}
	if len(required) > 0 {
		out["required"] = required
	}
	return out
}

// typeOf is a schema's type: its own, "object" when it has properties, "oneOf" for a choice. 3.1's ["string","null"] is
// string; nullability is read separately.
func typeOf(s map[string]any) string {
	switch t := s["type"].(type) {
	case string:
		return t
	case []any:
		for _, v := range t {
			if str, ok := v.(string); ok && str != "null" {
				return str
			}
		}
	}
	if len(asList(s["oneOf"]))+len(asList(s["anyOf"])) > 0 {
		return "oneOf"
	}
	if _, ok := s["properties"]; ok {
		return "object"
	}
	return "any"
}

func nullableOf(s map[string]any) bool {
	if n, ok := s["nullable"].(bool); ok && n {
		return true
	}
	if t, ok := s["type"].([]any); ok {
		for _, v := range t {
			if v == "null" {
				return true
			}
		}
	}
	return false
}

func enumOf(raw any) []string {
	var out []string
	for _, v := range asList(raw) {
		out = append(out, fmt.Sprint(v))
	}
	slices.Sort(out)
	return out
}

// flatten writes the fields of a schema, one for each property at its path: "address.city", "items[].price". schema is
// as the description writes it, so a $ref is seen: a schema that is already being followed (a Pet whose parent is a Pet)
// is one field without its inside, which is how its two sides stay equal however deep it goes.
func (r resolver) flatten(schema map[string]any, path string, required bool, out map[string]Field, stack []string, depth int) {
	if ref, ok := schema["$ref"].(string); ok {
		if slices.Contains(stack, ref) {
			if path != "" {
				out[path] = Field{Type: "object", Required: required}
			}
			return
		}
		stack = append(slices.Clone(stack), ref)
	}
	schema = r.merge(schema, 0)
	if schema == nil || depth > maxDepth {
		return
	}
	t := typeOf(schema)
	if path != "" {
		out[path] = Field{Type: t, Required: required, Nullable: nullableOf(schema), Enum: enumOf(schema["enum"])}
	}
	switch t {
	case "object":
		props, _ := schema["properties"].(map[string]any)
		req := map[string]bool{}
		for _, n := range asList(schema["required"]) {
			req[fmt.Sprint(n)] = true
		}
		names := make([]string, 0, len(props))
		for name := range props {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			child, _ := props[name].(map[string]any)
			childPath := name
			if path != "" {
				childPath = path + "." + name
			}
			r.flatten(child, childPath, req[name], out, stack, depth+1)
		}
	case "array":
		if items, ok := schema["items"].(map[string]any); ok {
			r.flatten(items, path+"[]", true, out, stack, depth+1)
		}
	}
}

// securityOf lists each way in: the requirement's schemes joined with +, sorted. No security is none.
func securityOf(raw any) []string {
	var out []string
	for _, req := range asList(raw) {
		m, _ := req.(map[string]any)
		names := make([]string, 0, len(m))
		for n := range m {
			names = append(names, n)
		}
		slices.Sort(names)
		out = append(out, strings.Join(names, "+"))
	}
	slices.Sort(out)
	return out
}
