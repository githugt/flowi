// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/jsonschema"
	"github.com/githugt/flowi/lib/internal/names"
)

// maxExampleDepth bounds how far a schema is followed, so a schema that contains itself ends.
const maxExampleDepth = 6

// responseExamples are the responses an operation group describes, as pinned examples a mock can serve: one for each
// exact status code, with the JSON the description gives as an example of it, else one made from its schema. A
// response with no JSON content is an example with no body (a 204). The names are the status, with the version's label
// after it when the request has several versions, so the examples of two versions do not meet.
func responseExamples(g []operation, res *resolver, path string) []importers.Example {
	var out []importers.Example
	for _, op := range g {
		responses, _ := op.op["responses"].(map[string]any)
		for _, code := range slices.Sorted(maps.Keys(responses)) {
			if !statusCode.MatchString(code) {
				continue
			}
			name := code
			if len(g) > 1 {
				name = code + "-" + strings.ToLower(op.label)
			}
			if !names.Valid(name) {
				continue
			}
			rm, _ := res.resolve(responses[code]).(map[string]any)
			ex := importers.Example{RequestPath: path, Name: name, Version: op.label, Status: atoi(code)}
			if body, ok := exampleBody(rm, res); ok {
				ex.Headers = []importers.Header{{Name: "Content-Type", Value: "application/json"}}
				ex.Body = body
			}
			out = append(out, ex)
		}
	}
	return out
}

func atoi(s string) int {
	n := 0
	for _, c := range s {
		n = n*10 + int(c-'0')
	}
	return n
}

// exampleBody is the JSON body of a response: the media type's example, else a named one, else one made from the schema.
func exampleBody(response map[string]any, res *resolver) (any, bool) {
	content, _ := response["content"].(map[string]any)
	for _, media := range slices.Sorted(maps.Keys(content)) {
		base, _, _ := strings.Cut(media, ";")
		base = strings.TrimSpace(strings.ToLower(base))
		if base != "application/json" && !strings.HasSuffix(base, "+json") {
			continue
		}
		mt, _ := content[media].(map[string]any)
		if ex, ok := mt["example"]; ok {
			return ex, true
		}
		if text, ok := namedExample(mt, res); ok {
			var v any
			if json.Unmarshal([]byte(text), &v) == nil {
				return v, true
			}
		}
		if mt["schema"] != nil {
			return exampleOf(mt["schema"], 0), true
		}
		return nil, true
	}
	return nil, false
}

// exampleOf is a JSON value that fits schema, made the same way every time: what the schema gives as an example,
// default, constant or first enum value, else a value of its type that looks like the format it names.
func exampleOf(schema any, depth int) any {
	s, _ := schema.(map[string]any)
	if s == nil {
		return nil
	}
	for _, key := range []string{"example", "default", "const"} {
		if v, ok := s[key]; ok {
			return v
		}
	}
	if enum, _ := s["enum"].([]any); len(enum) > 0 {
		return enum[0]
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if alts, _ := s[key].([]any); len(alts) > 0 {
			return exampleOf(alts[0], depth)
		}
	}
	s = jsonschema.MergeAllOf(s)
	props, _ := s["properties"].(map[string]any)
	switch t := jsonschema.Type(s); {
	case t == "object" || (t == "" && props != nil):
		if depth >= maxExampleDepth {
			return map[string]any{}
		}
		out := map[string]any{}
		required := stringList(s["required"])
		for _, k := range slices.Sorted(maps.Keys(props)) {
			if p, _ := props[k].(map[string]any); p != nil && p["writeOnly"] == true && !slices.Contains(required, k) {
				continue
			}
			out[k] = exampleOf(props[k], depth+1)
		}
		return out
	case t == "array":
		if depth >= maxExampleDepth {
			return []any{}
		}
		return []any{exampleOf(s["items"], depth+1)}
	case t == "integer":
		return numberAt(s, 1)
	case t == "number":
		return numberAt(s, 1.5)
	case t == "boolean":
		return true
	case t == "null":
		return nil
	}
	return stringExample(s)
}

// numberAt is a number that respects the schema's bounds, else def.
func numberAt(s map[string]any, def float64) any {
	v := def
	if lo, ok := number(s["minimum"]); ok && v < lo {
		v = lo
	}
	if hi, ok := number(s["maximum"]); ok && v > hi {
		v = hi
	}
	if jsonschema.Type(s) == "integer" {
		return int64(v)
	}
	return v
}

// stringExample is a string that looks like the format the schema names, long enough for its minLength.
func stringExample(s map[string]any) string {
	format, _ := s["format"].(string)
	out := cmp.Or(map[string]string{
		"date-time": "2024-01-01T00:00:00Z", "date": "2024-01-01", "time": "00:00:00Z", "uuid": "00000000-0000-4000-8000-000000000000",
		"email": "user@example.com", "uri": "https://example.com", "url": "https://example.com", "hostname": "example.com",
		"ipv4": "192.0.2.1", "ipv6": "2001:db8::1", "byte": "", "binary": "",
	}[format], "string")
	if n, ok := number(s["minLength"]); ok {
		for len(out) < int(n) {
			out += "x"
		}
	}
	if n, ok := number(s["maxLength"]); ok && len(out) > int(n) {
		out = out[:int(n)]
	}
	return out
}

// number reads a number as the document's parser gave it: a whole number is an int, a fraction a float.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}
