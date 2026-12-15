// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/template"
)

// Response bodies and header values are templates: Flowi's {{…}} syntax, read in a sandbox. The only values it can
// reach are the call being answered, as request.path.<param>, request.query.<name>, request.header.<name>,
// request.body.<field> and request.method, and the generators ($uuid-v4, $int(1, 9), $now …). There is no env, no
// vars, no secret and no run state: a response file travels with a collection, and what it asks for must not be
// able to read the machine it is replayed on. A reference the sandbox does not have is left as written.

// fillRequest is the "request" namespace the templates read.
func fillRequest(call examplefile.CallData) map[string]any {
	query := map[string]any{}
	for k, v := range call.Query {
		if len(v) > 0 {
			query[k] = v[0]
		}
	}
	header := map[string]any{}
	for k, v := range call.Header {
		if len(v) > 0 {
			header[strings.ToLower(k)] = v[0]
		}
	}
	path := map[string]any{}
	for k, v := range call.Path {
		path[k] = v
	}
	return map[string]any{"path": path, "query": query, "header": header, "body": numbersOf(call.Body), "method": call.Method}
}

// numbersOf turns the json.Number values of a decoded body into numbers an expression can compute with.
func numbersOf(v any) any {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		f, _ := x.Float64()
		return f
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, item := range x {
			out[k] = numbersOf(item)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = numbersOf(item)
		}
		return out
	}
	return v
}

// fill fills in the placeholders of text from the call. isJSON says the text is a JSON body, so a value put inside
// a string is escaped.
func fill(text []byte, call examplefile.CallData, at time.Time, isJSON bool) []byte {
	if !examplefile.HasTemplate(text) {
		return text
	}
	scope := template.Scope{
		Values: map[string]any{"request": fillRequest(call)},
		Gen:    template.NewGeneration(template.NewSeed(), func() time.Time { return at }).Func(),
	}
	var out bytes.Buffer
	rest := text
	for {
		start := bytes.Index(rest, []byte("{{"))
		if start < 0 {
			break
		}
		end := bytes.Index(rest[start:], []byte("}}"))
		if end < 0 {
			break
		}
		out.Write(rest[:start])
		whole := rest[start : start+end+2]
		if value, ok := fillOne(string(whole), call, at, scope); ok {
			out.WriteString(escapeFor(value, isJSON))
		} else {
			out.Write(whole)
		}
		rest = rest[start+end+2:]
	}
	out.Write(rest)
	return out.Bytes()
}

// fillOne evaluates one {{…}}. The names the replayer always had ({{uuid}}, {{now}}, {{request.body.a.0.b}}) keep
// their meaning; anything else is an expression for the sandbox. ok is false for what it cannot answer.
func fillOne(whole string, call examplefile.CallData, at time.Time, scope template.Scope) (string, bool) {
	name := strings.TrimSpace(whole[2 : len(whole)-2])
	if isPlainPath(name) {
		if got := examplefile.Render([]byte(whole), call, at, false); string(got) != whole {
			return string(got), true
		}
	}
	t, err := template.Parse(whole)
	if err != nil {
		return "", false
	}
	res, err := t.Render(scope)
	if err != nil {
		var undefined *template.UndefinedError
		if errors.As(err, &undefined) && isEmptyOnMiss(undefined.Name) {
			return "", true // a body or query value the call did not send is empty, as it always was
		}
		return "", false
	}
	return template.String(res.Value), true
}

// isPlainPath says name is uuid, now or a dotted request path: the forms examplefile.Render reads.
func isPlainPath(name string) bool {
	if name == "uuid" || name == "now" {
		return true
	}
	rest, ok := strings.CutPrefix(name, "request.")
	if !ok {
		return false
	}
	return !strings.ContainsAny(rest, " ()[]?'\"|&+*/<>=!,:") && rest != ""
}

func isEmptyOnMiss(name string) bool {
	return strings.HasPrefix(name, "request.body") || strings.HasPrefix(name, "request.query") || strings.HasPrefix(name, "request.path")
}

func escapeFor(v string, isJSON bool) string {
	if !isJSON {
		return v
	}
	quoted, _ := json.Marshal(v) // a string always encodes
	return string(quoted[1 : len(quoted)-1])
}
