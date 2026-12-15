// SPDX-License-Identifier: Apache-2.0

package schemainfer

import "slices"

// Sample makes a value that fits schema: the fields it requires (and the ones it lists, up to a bound), with a plain
// value of each type. A uuid field holds {{uuid}} and a date-time {{now}}, which the replayer fills in with a fresh
// one on each call. It is a starting point to edit, not data.
func Sample(schema Schema) any { return sampleAt(schema, 0) }

// maxSampleDepth stops a deeply nested schema from making a huge sample.
const maxSampleDepth = 6

func sampleAt(s Schema, depth int) any {
	if depth > maxSampleDepth {
		return nil
	}
	switch firstType(s) {
	case "object":
		out := map[string]any{}
		props := propsOf(s)
		for name, p := range props {
			out[name] = sampleAt(asSchema(p), depth+1)
		}
		return out
	case "array":
		if items := asSchema(s["items"]); items != nil {
			return []any{sampleAt(items, depth+1)}
		}
		return []any{}
	case "integer", "number":
		return 0
	case "boolean":
		return true
	case "string":
		switch s["format"] {
		case "uuid":
			return "{{uuid}}"
		case "date-time":
			return "{{now}}"
		case "email":
			return "user@example.test"
		case "uri":
			return "https://example.test/"
		}
		return "string"
	}
	return nil
}

// firstType is the first type a schema allows, preferring one that is not null.
func firstType(s Schema) string {
	types := typesOf(s)
	if i := slices.IndexFunc(types, func(t string) bool { return t != "null" }); i >= 0 {
		return types[i]
	}
	if len(types) > 0 {
		return types[0]
	}
	return ""
}
