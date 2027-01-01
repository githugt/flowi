// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// validateArguments checks raw against a tool's object schema before the handler runs, so every tool answers a wrong call
// the same helpful way: the field that is wrong, what was expected, the allowed values and the nearest valid name. It
// understands the small part of JSON Schema the tools use: properties, required, type, enum and additionalProperties.
func validateArguments(tool string, schema map[string]any, gated map[string]string, raw json.RawMessage) *Failure {
	var args map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&args); err != nil {
		return Fail(CodeInvalidArguments, "the arguments of %s must be a JSON object", tool)
	}
	props, _ := schema["properties"].(map[string]any)
	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}
	sort.Strings(names)

	if allowed, _ := schema["additionalProperties"].(bool); !allowed {
		var unknown []string
		for name := range args {
			if _, ok := props[name]; !ok {
				unknown = append(unknown, name)
			}
		}
		sort.Strings(unknown)
		for _, name := range unknown {
			if msg, ok := gated[name]; ok {
				return Fail(CodeReadOnly, "%s", msg)
			}
		}
		if len(unknown) > 0 {
			f := Fail(CodeInvalidArguments, "%s has no argument %q", tool, unknown[0]).With("valid_arguments", names)
			if near := Closest(unknown[0], names, 3); len(near) > 0 {
				f = f.Suggesting(near...)
			}
			return f
		}
	}
	required, _ := schema["required"].([]string)
	for _, name := range required {
		if v, ok := args[name]; !ok || string(v) == "null" {
			return Fail(CodeInvalidArguments, "%s needs the argument %q", tool, name).With("valid_arguments", names).
				With("expected", describeProp(props[name]))
		}
	}
	for _, name := range names {
		v, ok := args[name]
		if !ok {
			continue
		}
		if f := checkValue(tool, name, props[name], v); f != nil {
			return f
		}
	}
	return nil
}

// describeProp is the short text of what a property takes.
func describeProp(p any) string {
	m, _ := p.(map[string]any)
	typ, _ := m["type"].(string)
	if desc, _ := m["description"].(string); desc != "" {
		return typ + ": " + desc
	}
	return typ
}

func checkValue(tool, name string, prop any, raw json.RawMessage) *Failure {
	m, _ := prop.(map[string]any)
	typ, _ := m["type"].(string)
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return Fail(CodeInvalidArguments, "%s: %q is not valid JSON", tool, name)
	}
	if v == nil {
		return nil
	}
	ok := true
	switch typ {
	case "string":
		_, ok = v.(string)
	case "boolean":
		_, ok = v.(bool)
	case "integer":
		f, isNum := v.(float64)
		ok = isNum && f == float64(int64(f))
	case "number":
		_, ok = v.(float64)
	case "object":
		_, ok = v.(map[string]any)
	case "array":
		_, ok = v.([]any)
	}
	if !ok {
		return Fail(CodeInvalidArguments, "%s: %q must be %s, not %s", tool, name, withArticle(typ), jsonKind(v)).With("expected", describeProp(prop))
	}
	if enum := enumOf(m); len(enum) > 0 {
		if s, isString := v.(string); isString && !slices.Contains(enum, s) {
			f := Fail(CodeInvalidArguments, "%s: %q is not a value of %q", tool, s, name).With("allowed", enum)
			if near := Closest(s, enum, 3); len(near) > 0 {
				f = f.Suggesting(near...)
			} else {
				f = f.Suggesting(enum...)
			}
			return f
		}
	}
	return nil
}

func enumOf(m map[string]any) []string {
	switch e := m["enum"].(type) {
	case []string:
		return e
	case []any:
		var out []string
		for _, x := range e {
			out = append(out, fmt.Sprint(x))
		}
		return out
	}
	return nil
}

func withArticle(typ string) string {
	if strings.ContainsAny(typ[:1], "aeiou") {
		return "an " + typ
	}
	return "a " + typ
}

func jsonKind(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case float64:
		return "a number"
	case bool:
		return "a boolean"
	case []any:
		return "an array"
	case map[string]any:
		return "an object"
	}
	return "null"
}

func compactJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(data)
}
