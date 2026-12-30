// SPDX-License-Identifier: Apache-2.0

package specimpact

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Kinds of value a request body field is written with. A template ({{token}}) is not known until the request is sent.
const (
	valTemplate = "template"
	valNull     = "null"
)

// value is what a request body writes for a field.
type value struct {
	Type    string // string, integer, number, boolean, null, object, array or template
	Literal string // the text of a string, number or boolean; empty for the rest
}

// bodyFields reads the fields a JSON body writes, as paths like specdiff's: "address.city", "items[].price". A
// {{template}} is allowed anywhere a value can be. ok is false when the text is not JSON at all.
func bodyFields(text string) (fields map[string]value, ok bool) {
	var v any
	dec := json.NewDecoder(bytes.NewReader([]byte(maskTemplates(text))))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	fields = map[string]value{}
	walk(v, "", fields)
	return fields, true
}

// templateMark replaces a template that stands where a JSON value stands, so the text can be read as JSON.
const templateMark = "{{}}" // printable: a control character is not allowed in a JSON string

// maskTemplates turns each {{…}} outside a string into a string value; inside a string it stays as it is.
func maskTemplates(s string) string {
	var b strings.Builder
	inString := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inString && c == '\\' && i+1 < len(s):
			b.WriteByte(c)
			i++
			b.WriteByte(s[i])
		case c == '"':
			inString = !inString
			b.WriteByte(c)
		case !inString && strings.HasPrefix(s[i:], "{{"):
			end := strings.Index(s[i:], "}}")
			if end < 0 {
				b.WriteString(s[i:])
				return b.String()
			}
			b.WriteString(`"` + templateMark + `"`)
			i += end + 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

func walk(v any, path string, out map[string]value) {
	switch t := v.(type) {
	case map[string]any:
		if path != "" {
			out[path] = value{Type: "object"}
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			child := k
			if path != "" {
				child = path + "." + k
			}
			walk(t[k], child, out)
		}
	case []any:
		if path != "" {
			out[path] = value{Type: "array"}
		}
		for _, e := range t {
			walk(e, path+"[]", out)
		}
	case string:
		if strings.Contains(t, "{{") {
			out[path] = value{Type: valTemplate}
			return
		}
		out[path] = value{Type: "string", Literal: t}
	case json.Number:
		typ := "number"
		if !strings.ContainsAny(string(t), ".eE") {
			typ = "integer"
		}
		out[path] = value{Type: typ, Literal: string(t)}
	case bool:
		out[path] = value{Type: "boolean", Literal: fmt.Sprint(t)}
	case nil:
		out[path] = value{Type: valNull}
	}
}

// fits says whether a literal value can be what the API now wants (its type), judging only what is written.
func (v value) fits(typ string) bool {
	switch {
	case v.Type == valTemplate:
		return true // not known yet
	case typ == "any" || typ == "":
		return true
	case typ == "number":
		return v.Type == "number" || v.Type == "integer"
	}
	return v.Type == typ
}

// literalFits says whether text, written in a query, a header or a form, can be a value of the type.
func literalFits(text, typ string) bool {
	if strings.Contains(text, "{{") {
		return true
	}
	switch typ {
	case "integer":
		return json.Unmarshal([]byte(text), new(int64)) == nil
	case "number":
		return json.Unmarshal([]byte(text), new(float64)) == nil
	case "boolean":
		return text == "true" || text == "false"
	}
	return true
}
