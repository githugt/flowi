// SPDX-License-Identifier: Apache-2.0

package openapi

import (
	"maps"
	"slices"
	"strings"
)

// SpecKey is the key of an operation's contract in Result.Schemas, beside the status codes. The importer stores it
// as <request>.schemas/<version>-spec.json. It holds what the replayer's strict mode checks a call against: the
// operation's parameters and the schema of its JSON request body. Nothing else reads it (it is not a status, so
// contracts and the schema list skip it).
const SpecKey = "spec"

// operationSpec is the contract of one operation, or nil when it declares no parameter and no JSON request body.
//
//	{"parameters": [{"name": "limit", "key": "limit", "in": "query", "required": false, "schema": {...}}],
//	 "requestBody": {"required": true, "schema": {...}}}
func operationSpec(op operation, res *resolver) map[string]any {
	var params []any
	for _, p := range append(slices.Clone(op.pathParams), paramsOf(op.op)...) {
		pm, _ := res.resolve(p).(map[string]any)
		name, _ := pm["name"].(string)
		in, _ := pm["in"].(string)
		if name == "" || !slices.Contains([]string{"path", "query", "header", "cookie"}, in) {
			continue
		}
		required, _ := pm["required"].(bool)
		entry := map[string]any{"name": name, "key": ParamKey(name), "in": in, "required": required || in == "path"}
		if schema, ok := pm["schema"].(map[string]any); ok {
			entry["schema"] = schema
		}
		params = append(params, entry)
	}
	out := map[string]any{}
	if len(params) > 0 {
		out["parameters"] = params
	}
	if body := jsonRequestBody(op.op, res); body != nil {
		out["requestBody"] = body
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// jsonRequestBody is the schema and required flag of an operation's JSON request body, or nil.
func jsonRequestBody(op map[string]any, res *resolver) map[string]any {
	rb, _ := res.resolve(op["requestBody"]).(map[string]any)
	content, _ := rb["content"].(map[string]any)
	for _, mediaType := range slices.Sorted(maps.Keys(content)) {
		base, _, _ := strings.Cut(mediaType, ";")
		base = strings.TrimSpace(strings.ToLower(base))
		if base != "application/json" && !strings.HasSuffix(base, "+json") {
			continue
		}
		if mt, ok := content[mediaType].(map[string]any); ok && mt["schema"] != nil {
			required, _ := rb["required"].(bool)
			return map[string]any{"required": required, "schema": mt["schema"]}
		}
	}
	return nil
}
