// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"encoding/json"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/schemainfer"
)

// Strict mode (Options.Strict) answers a call that breaks the API description with 400 and a problem details
// document (RFC 9457, application/problem+json) that says what is wrong: a path or method the API does not have, a
// required parameter that is missing, a parameter or body that does not fit its schema. What it knows of the
// operation comes from the file an OpenAPI import keeps beside the request, <request>.schemas/<version>-spec.json;
// a request made by hand has none, and strict mode then checks the path and method only.

// Problem types of strict mode. They are URNs: no page describes them, and nothing is fetched from them.
const (
	problemUnknownPath   = "urn:flowi:problem:unknown-path"
	problemUnknownMethod = "urn:flowi:problem:unknown-method"
	problemInvalid       = "urn:flowi:problem:invalid-request"
)

// SpecFileSuffix is what follows the version label in the name of the file that holds an operation's parameters and
// request body schema: <request>.schemas/<version>-spec.json.
const SpecFileSuffix = "-spec.json"

// maxSpecFile bounds a spec file the replayer will read.
const maxSpecFile = 8 << 20

// opSpec is the part of the operation strict mode checks.
type opSpec struct {
	Parameters  []specParam `json:"parameters"`
	RequestBody *specBody   `json:"requestBody"`
}

type specParam struct {
	Name     string         `json:"name"`
	Key      string         `json:"key"` // the placeholder a path parameter fills in the URL
	In       string         `json:"in"`
	Required bool           `json:"required"`
	Schema   map[string]any `json:"schema"`
}

type specBody struct {
	Required bool           `json:"required"`
	Schema   map[string]any `json:"schema"`
}

// specFault is one thing wrong with a call, as the problem lists it.
type specFault struct {
	In     string `json:"in"` // path, query, header, cookie or body
	Name   string `json:"name,omitempty"`
	Detail string `json:"detail"`
}

// strictNotFound is the answer to a call no saved request fits.
func strictNotFound(r *http.Request, allow []string) answer {
	if len(allow) > 0 {
		a := strictProblem(r, problemUnknownMethod, "Method not in the API description",
			[]specFault{{In: "path", Detail: "the path exists, but not for " + r.Method + "; allowed: " + strings.Join(allow, ", ")}})
		a.allow = allow
		return a
	}
	return strictProblem(r, problemUnknownPath, "Path not in the API description",
		[]specFault{{In: "path", Detail: "no operation of the API description has the path " + r.URL.Path + " (with " + r.Method + ")"}})
}

// strictProblem builds the 400 answer.
func strictProblem(r *http.Request, kind, title string, faults []specFault) answer {
	details := make([]string, len(faults))
	for i, f := range faults {
		details[i] = f.In + ": " + f.Detail
		if f.Name != "" {
			details[i] = f.In + " " + f.Name + ": " + f.Detail
		}
	}
	detail := strings.Join(details, "; ")
	a := problem(r, http.StatusBadRequest, MatchBad, detail)
	a.problem["type"], a.problem["title"] = kind, title
	a.problem["errors"] = faults
	return a
}

// strictCheck compares the call with the operation of the route. It returns the problem answer, and true, when the
// call breaks the description.
func strictCheck(r *http.Request, rt route, params map[string]string, call examplefile.CallData) (answer, bool) {
	spec, ok := readSpec(rt)
	if !ok {
		return answer{}, false
	}
	faults := checkParams(spec.Parameters, r, params)
	faults = append(faults, checkBody(spec.RequestBody, r, call)...)
	if len(faults) == 0 {
		return answer{}, false
	}
	return strictProblem(r, problemInvalid, "Request does not match the API description", faults), true
}

func readSpec(rt route) (opSpec, bool) {
	if rt.req.File == "" {
		return opSpec{}, false
	}
	file := filepath.Join(strings.TrimSuffix(rt.req.File, ".req.yaml")+".schemas", rt.ver.Label+SpecFileSuffix)
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSpecFile {
		return opSpec{}, false
	}
	data, err := os.ReadFile(file) //nolint:gosec // inside the collection
	if err != nil {
		return opSpec{}, false
	}
	var spec opSpec
	if json.Unmarshal(data, &spec) != nil {
		return opSpec{}, false // a file nobody edits: a bad one checks nothing
	}
	return spec, true
}

// ignoredHeaders are the headers OpenAPI says a header parameter cannot describe.
func ignoredHeader(name string) bool {
	switch strings.ToLower(name) {
	case "accept", "content-type", "authorization":
		return true
	}
	return false
}

func checkParams(params []specParam, r *http.Request, path map[string]string) []specFault {
	var faults []specFault
	query := r.URL.Query()
	for _, p := range params {
		var values []string
		var present bool
		switch p.In {
		case "path":
			key := p.Key
			if key == "" {
				key = p.Name
			}
			var v string
			v, present = path[key]
			values = []string{v}
		case "query":
			values, present = query[p.Name]
		case "header":
			if ignoredHeader(p.Name) {
				continue
			}
			values = r.Header.Values(p.Name)
			present = len(values) > 0
		case "cookie":
			if c, err := r.Cookie(p.Name); err == nil {
				values, present = []string{c.Value}, true
			}
		default:
			continue
		}
		if !present {
			if p.Required {
				faults = append(faults, specFault{In: p.In, Name: p.Name, Detail: "is required and missing"})
			}
			continue
		}
		faults = append(faults, checkValue(p, values)...)
	}
	return faults
}

// checkValue checks the text of a parameter against its schema, read as the type the schema asks for.
func checkValue(p specParam, values []string) []specFault {
	if len(p.Schema) == 0 {
		return nil
	}
	schema := normalizeSchema(p.Schema)
	value, err := typedValue(schema, values)
	if err != nil {
		return []specFault{{In: p.In, Name: p.Name, Detail: err.Error()}}
	}
	compiled, err := schemainfer.Compile(schema)
	if err != nil {
		return nil // a schema that does not compile checks nothing
	}
	violations, err := compiled.Validate(value)
	if err != nil {
		return nil
	}
	faults := make([]specFault, len(violations))
	for i, v := range violations {
		faults[i] = specFault{In: p.In, Name: p.Name, Detail: v.Message}
	}
	return faults
}

// typedValue reads parameter text as JSON of the type the schema names: "5" is the number 5 for an integer
// parameter. An array takes its items from repeated values, or from one comma-separated value.
func typedValue(schema map[string]any, values []string) (any, error) {
	kind := schemaType(schema)
	if kind == "array" {
		items, _ := schema["items"].(map[string]any)
		var parts []string
		for _, v := range values {
			parts = append(parts, strings.Split(v, ",")...)
		}
		out := make([]any, 0, len(parts))
		for _, part := range parts {
			v, err := scalar(schemaType(items), part)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	}
	return scalar(kind, values[0])
}

func scalar(kind, text string) (any, error) {
	switch kind {
	case "integer":
		n, err := strconv.ParseInt(text, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not an integer", text)
		}
		return json.Number(strconv.FormatInt(n, 10)), nil
	case "number":
		f, err := strconv.ParseFloat(text, 64)
		if err != nil {
			return nil, fmt.Errorf("%q is not a number", text)
		}
		return json.Number(strconv.FormatFloat(f, 'f', -1, 64)), nil
	case "boolean":
		switch text {
		case "true":
			return true, nil
		case "false":
			return false, nil
		}
		return nil, fmt.Errorf("%q is not true or false", text)
	}
	return text, nil
}

// schemaType is the first non-null type a schema names, "" for none.
func schemaType(s map[string]any) string {
	switch t := s["type"].(type) {
	case string:
		return t
	case []any:
		for _, x := range t {
			if name, ok := x.(string); ok && name != "null" {
				return name
			}
		}
	}
	return ""
}

func checkBody(spec *specBody, r *http.Request, call examplefile.CallData) []specFault {
	if spec == nil || len(spec.Schema) == 0 {
		return nil
	}
	if len(call.Raw) == 0 {
		if spec.Required {
			return []specFault{{In: "body", Detail: "is required and missing"}}
		}
		return nil
	}
	if media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); !isJSONMedia(media) {
		return nil // only JSON bodies are checked
	}
	if len(call.Raw) > maxCallBody {
		return nil
	}
	if call.Body == nil {
		if !json.Valid(call.Raw) {
			return []specFault{{In: "body", Detail: "is not valid JSON"}}
		}
		return nil // the JSON null: nothing to compare
	}
	compiled, err := schemainfer.Compile(normalizeSchema(spec.Schema))
	if err != nil {
		return nil
	}
	violations, err := compiled.Validate(call.Body)
	if err != nil {
		return nil
	}
	faults := make([]specFault, len(violations))
	for i, v := range violations {
		faults[i] = specFault{In: "body", Name: v.Path, Detail: v.Message}
	}
	return faults
}

func isJSONMedia(media string) bool {
	return media == "application/json" || strings.HasSuffix(media, "+json")
}
