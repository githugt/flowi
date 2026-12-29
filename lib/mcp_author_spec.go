// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// The compact specs a model writes: flat, snake_case, and only what a request or a flow needs to be useful. They are
// turned into the library's own types here, and the library's writers do the encoding, so ids, file layout and
// formatting are the app's.

// authorExtract is a value taken from a response.
type authorExtract struct {
	Name   string `json:"name"`
	From   string `json:"from,omitempty"` // body (default), header, cookie or status
	Path   string `json:"path,omitempty"`
	Header string `json:"header,omitempty"`
	Cookie string `json:"cookie,omitempty"`
	Regex  string `json:"regex,omitempty"`
	Keep   string `json:"keep,omitempty"` // request, collection or global
}

// authorNode is a step of a flow that calls a request or a flow.
type authorNode struct {
	ID      string            `json:"id,omitempty"`
	Name    string            `json:"name,omitempty"`
	Request string            `json:"request,omitempty"` // path of a request of this collection
	Flow    string            `json:"flow,omitempty"`    // path of a flow of this collection, run as a subflow
	Version string            `json:"version,omitempty"`
	Needs   []string          `json:"needs,omitempty"`
	When    string            `json:"when,omitempty"`
	With    map[string]string `json:"with,omitempty"`
}

type authorInput struct {
	Name    string `json:"name"`
	Type    string `json:"type,omitempty"`
	Default string `json:"default,omitempty"`
}

type authorOutput struct {
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
	Value string `json:"value,omitempty"`
}

// authorSpec is the whole argument of flowi_create (the apply flag is not part of what is hashed for the id it reserves).
type authorSpec struct {
	Kind        string            `json:"kind"`
	Path        string            `json:"path"`
	Name        string            `json:"name,omitempty"`
	Description string            `json:"description,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Status      string            `json:"status,omitempty"`
	Method      string            `json:"method,omitempty"`
	URL         string            `json:"url,omitempty"`
	Query       map[string]string `json:"query,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body,omitempty"`
	Auth        string            `json:"auth,omitempty"`
	Checks      []string          `json:"checks,omitempty"`
	Expect      string            `json:"expect,omitempty"`
	Extract     []authorExtract   `json:"extract,omitempty"`
	Inputs      []authorInput     `json:"inputs,omitempty"`
	Outputs     []authorOutput    `json:"outputs,omitempty"`
	Nodes       []authorNode      `json:"nodes,omitempty"`
	Apply       bool              `json:"apply,omitempty"`
}

// firstVersion is the label of the one version a new request has.
const firstVersion = "1"

// jsonFields lists the json names of a struct's fields, for "did you mean" on a field the model invented.
func jsonFields(v any) []string {
	t := reflect.TypeOf(v)
	var out []string
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" {
			out = append(out, name)
		}
	}
	return out
}

// decodeSpec reads one nested object strictly: a field the spec does not have is an invalid_arguments failure that names
// the nearest valid field, instead of a bare decoder message.
func decodeSpec(where string, raw json.RawMessage, into any) *mcp.Failure {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	err := dec.Decode(into)
	if err == nil {
		return nil
	}
	valid := jsonFields(reflect.ValueOf(into).Elem().Interface())
	if _, rest, ok := strings.Cut(err.Error(), "unknown field "); ok {
		name := strings.Trim(rest, `"`)
		f := mcp.Fail(mcp.CodeInvalidArguments, "%s has no field %q", where, name).With("valid_fields", valid)
		if near := mcp.Closest(name, valid, 3); len(near) > 0 {
			f = f.Suggesting(near...)
		}
		return f
	}
	var te *json.UnmarshalTypeError
	if errors.As(err, &te) {
		return mcp.Fail(mcp.CodeInvalidArguments, "%s: %q must be %s, not %s", where, te.Field, te.Type.String(), te.Value).With("valid_fields", valid)
	}
	return mcp.Fail(mcp.CodeInvalidArguments, "%s is not valid: %s", where, err)
}

// pairs turns a map into ordered key-values, by key, so the same spec always makes the same file.
func pairs(m map[string]string) []model.KeyValue {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]model.KeyValue, 0, len(keys))
	for _, k := range keys {
		out = append(out, model.KeyValue{Key: k, Value: m[k]})
	}
	return out
}

// bodyOf makes a request body of text the model wrote: JSON when it is JSON, text otherwise.
func bodyOf(text string) model.Body {
	if json.Valid([]byte(text)) {
		return model.Body{JSON: text}
	}
	return model.Body{Text: text}
}

func extractOf(e authorExtract) (model.Extraction, *mcp.Failure) {
	from := e.From
	if from == "" {
		from = "body"
	}
	if !slices.Contains([]string{"body", "header", "cookie", "status"}, from) {
		return model.Extraction{}, mcp.Fail(mcp.CodeInvalidArguments, "extract %q: %q is not a place to read a value from", e.Name, from).Suggesting("body", "header", "cookie", "status")
	}
	if e.Name == "" {
		return model.Extraction{}, mcp.Fail(mcp.CodeInvalidArguments, "an extract needs a name: the variable the value is kept in")
	}
	if e.Keep != "" && !slices.Contains(model.KeepScopes(), e.Keep) {
		return model.Extraction{}, mcp.Fail(mcp.CodeInvalidArguments, "extract %q: %q is not a place to keep a value", e.Name, e.Keep).Suggesting(model.KeepScopes()...)
	}
	return model.Extraction{Name: e.Name, From: from, Path: e.Path, Header: e.Header, Cookie: e.Cookie, Regex: e.Regex, Keep: e.Keep}, nil
}

// requestFromSpec builds the new request a spec describes. Every value is checked for a credential typed out.
func (a *authorToolset) requestFromSpec(c model.Collection, s authorSpec, path string) (model.Request, *mcp.Failure) {
	if s.URL == "" {
		return model.Request{}, mcp.Fail(mcp.CodeInvalidArguments, "a request needs a url, such as {{env.base_url}}/v1/ping").Suggesting("{{env.base_url}}/")
	}
	v := model.RequestVersion{Label: firstVersion, Method: strings.ToUpper(cmpString(s.Method, "GET")), URL: s.URL, Query: pairs(s.Query), Headers: pairs(s.Headers),
		Assert: slices.Clone(s.Checks), Expect: s.Expect}
	if f := checkVersionValues(&v, s); f != nil {
		return model.Request{}, f
	}
	if s.Body != "" {
		v.Body = bodyOf(s.Body)
	}
	if s.Auth != "" {
		if f := a.authRef(c, s.Auth); f != nil {
			return model.Request{}, f
		}
		v.Auth = &model.Auth{Use: s.Auth}
	}
	for _, e := range s.Extract {
		x, f := extractOf(e)
		if f != nil {
			return model.Request{}, f
		}
		v.Extract = append(v.Extract, x)
	}
	r := model.Request{Meta: model.Meta{Name: s.Name, Description: s.Description}, Tags: slices.Clone(s.Tags), Status: s.Status,
		Path: path, Default: "", Versions: []model.RequestVersion{v}}
	if f := checkTextFields(s.Description, s.Name); f != nil {
		return model.Request{}, f
	}
	return r, nil
}

// checkVersionValues refuses a credential typed out in any value of the version a spec describes.
func checkVersionValues(v *model.RequestVersion, s authorSpec) *mcp.Failure {
	if f := checkCredential("url", "", v.URL); f != nil {
		return f
	}
	if f := checkURLCredentials(v.URL); f != nil {
		return f
	}
	for _, h := range v.Headers {
		if f := checkCredential("header "+h.Key, h.Key, h.Value); f != nil {
			return f
		}
	}
	for _, q := range v.Query {
		if f := checkCredential("query "+q.Key, q.Key, q.Value); f != nil {
			return f
		}
	}
	if s.Body != "" {
		if f := checkBodyCredentials("body", s.Body); f != nil {
			return f
		}
	}
	for _, c := range v.Assert {
		if f := checkCredential("check", "", c); f != nil {
			return f
		}
	}
	return nil
}

// checkURLCredentials refuses a credential in the query string of a url written out (?api_key=…).
func checkURLCredentials(raw string) *mcp.Failure {
	_, q, ok := strings.Cut(raw, "?")
	if !ok {
		return nil
	}
	for _, pair := range strings.Split(q, "&") {
		k, val, _ := strings.Cut(pair, "=")
		if f := checkCredential("url parameter "+k, k, val); f != nil {
			return f
		}
	}
	return nil
}

func checkTextFields(values ...string) *mcp.Failure {
	for _, s := range values {
		if f := checkCredential("a name or description", "", s); f != nil {
			return f
		}
	}
	return nil
}

// authRef checks that a named authentication exists, and suggests the ones that do.
func (a *authorToolset) authRef(c model.Collection, name string) *mcp.Failure {
	if _, ok := c.NamedAuth(name); ok {
		return nil
	}
	names := make([]string, 0, len(c.Auths))
	for _, n := range c.Auths {
		names = append(names, n.Name)
	}
	f := mcp.Fail(mcp.CodeNotFound, "the collection has no named authentication %q: the auth argument names one the person has set up, it never holds a credential", name).Suggesting(mcp.Closest(name, names, 3)...)
	if len(f.Suggest) == 0 {
		f = f.Suggesting(names...)
	}
	return f.With("how", "ask the person to add the authentication in the app; credentials are {{secret.name}} references in it")
}

// flowFromSpec builds the new flow a spec describes.
func (a *authorToolset) flowFromSpec(c model.Collection, s authorSpec, path string) (model.Flow, *mcp.Failure) {
	f := model.Flow{Meta: model.Meta{Name: s.Name, Description: s.Description}, Tags: slices.Clone(s.Tags), Status: s.Status, Path: path}
	if fail := checkTextFields(s.Description, s.Name); fail != nil {
		return f, fail
	}
	for _, in := range s.Inputs {
		if fail := a.addInput(&f, in); fail != nil {
			return f, fail
		}
	}
	for _, out := range s.Outputs {
		if fail := a.addOutput(&f, out); fail != nil {
			return f, fail
		}
	}
	for _, n := range s.Nodes {
		if fail := a.addNode(c, &f, n, -1); fail != nil {
			return f, fail
		}
	}
	return f, nil
}

func (a *authorToolset) addInput(f *model.Flow, in authorInput) *mcp.Failure {
	if in.Name == "" {
		return mcp.Fail(mcp.CodeInvalidArguments, "an input needs a name")
	}
	if in.Type != "" && !slices.Contains(model.InputTypes(), in.Type) {
		return mcp.Fail(mcp.CodeInvalidArguments, "input %q: %q is not a type", in.Name, in.Type).Suggesting(model.InputTypes()...)
	}
	if fail := checkCredential("input "+in.Name, in.Name, in.Default); fail != nil {
		return fail
	}
	value := model.Input{Name: in.Name, Type: in.Type, Default: in.Default}
	if i := slices.IndexFunc(f.Inputs, func(x model.Input) bool { return x.Name == in.Name }); i >= 0 {
		f.Inputs = slices.Clone(f.Inputs)
		f.Inputs[i] = value
		return nil
	}
	f.Inputs = append(slices.Clone(f.Inputs), value)
	return nil
}

func (a *authorToolset) addOutput(f *model.Flow, out authorOutput) *mcp.Failure {
	if out.Name == "" {
		return mcp.Fail(mcp.CodeInvalidArguments, "an output needs a name")
	}
	if out.Type != "" && !slices.Contains(model.InputTypes(), out.Type) {
		return mcp.Fail(mcp.CodeInvalidArguments, "output %q: %q is not a type", out.Name, out.Type).Suggesting(model.InputTypes()...)
	}
	if fail := checkCredential("output "+out.Name, out.Name, out.Value); fail != nil {
		return fail
	}
	value := model.Output{Name: out.Name, Type: out.Type, Value: out.Value}
	if i := slices.IndexFunc(f.Outputs, func(x model.Output) bool { return x.Name == out.Name }); i >= 0 {
		f.Outputs = slices.Clone(f.Outputs)
		f.Outputs[i] = value
		return nil
	}
	f.Outputs = append(slices.Clone(f.Outputs), value)
	return nil
}

// addNode puts a step into f at index at (the end for -1). A step names a request or a flow of this collection by path;
// it is stored by id, with the path as a hint, as the app does.
func (a *authorToolset) addNode(c model.Collection, f *model.Flow, n authorNode, at int) *mcp.Failure {
	if (n.Request == "") == (n.Flow == "") {
		return mcp.Fail(mcp.CodeInvalidArguments, "a step names exactly one of request and flow (the path of a request or a flow of this collection)").With("valid_fields", jsonFields(authorNode{}))
	}
	if fail := checkTextFields(n.Name, n.When); fail != nil {
		return fail
	}
	for k, v := range n.With {
		if fail := checkCredential("with "+k, k, v); fail != nil {
			return fail
		}
	}
	node := model.Node{ID: n.ID, Name: n.Name, Needs: slices.Clone(n.Needs), When: n.When}
	switch {
	case n.Request != "":
		r, fail := findInCollection(c, kindRequest, n.Request)
		if fail != nil {
			return fail
		}
		node.Type = "request"
		node.Request = &model.RequestCall{Request: model.Ref{ID: r.id, Path: r.path}, Version: n.Version, With: pairs(n.With)}
		if node.ID == "" {
			node.ID = freeNodeID(f.Nodes, lastPathPart(r.path))
		}
	default:
		sub, fail := findInCollection(c, kindFlow, n.Flow)
		if fail != nil {
			return fail
		}
		node.Type = "subflow"
		node.Subflow = &model.SubflowCall{Flow: model.Ref{ID: sub.id, Path: sub.path}, With: pairs(n.With)}
		if node.ID == "" {
			node.ID = freeNodeID(f.Nodes, lastPathPart(sub.path))
		}
	}
	if slices.ContainsFunc(f.Nodes, func(x model.Node) bool { return x.ID == node.ID }) {
		ids := nodeIDs(f.Nodes)
		return mcp.Fail(mcp.CodeConflict, "the flow already has a step %q", node.ID).With("steps", ids)
	}
	nodes := slices.Clone(f.Nodes)
	if at < 0 || at > len(nodes) {
		at = len(nodes)
	}
	f.Nodes = slices.Insert(nodes, at, node)
	return nil
}

type found struct {
	id   model.ID
	path string
}

// findInCollection resolves a request or flow path of c, with the nearest paths when there is none.
func findInCollection(c model.Collection, kind authorKind, ref string) (found, *mcp.Failure) {
	path, fail := cleanAuthorPath(kind, ref)
	if fail != nil {
		return found{}, fail
	}
	var paths []string
	if kind == kindFlow {
		for _, f := range c.Flows {
			if f.Path == path {
				return found{f.ID, f.Path}, nil
			}
			paths = append(paths, f.Path)
		}
	} else {
		for _, r := range c.Requests {
			if r.Path == path {
				return found{r.ID, r.Path}, nil
			}
			paths = append(paths, r.Path)
		}
	}
	return found{}, mcp.Fail(mcp.CodeNotFound, "no %s %q in %s", kind, ref, c.Manifest.Name).Suggesting(mcp.Closest(path, paths, 3)...)
}

func lastPathPart(path string) string { return path[strings.LastIndex(path, "/")+1:] }

func nodeIDs(list []model.Node) []string {
	out := make([]string, 0, len(list))
	for _, n := range list {
		out = append(out, n.ID)
	}
	return out
}

// freeNodeID makes a step id from a name: letters, digits and dashes, and -2, -3 when it is taken.
func freeNodeID(list []model.Node, base string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	id := strings.Trim(b.String(), "-")
	if id == "" {
		id = "step"
	}
	taken := func(x string) bool { return slices.ContainsFunc(list, func(n model.Node) bool { return n.ID == x }) }
	if !taken(id) {
		return id
	}
	for n := 2; ; n++ {
		if cand := fmt.Sprintf("%s-%d", id, n); !taken(cand) {
			return cand
		}
	}
}
