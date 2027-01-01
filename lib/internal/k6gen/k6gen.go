// SPDX-License-Identifier: Apache-2.0

// Package k6gen writes a k6 load-test script (JavaScript) from a flow, or from a folder of requests.
//
// It is a handoff, not a second runner: what k6 can say simply is exported (requests, headers, bodies, query
// parameters, variables as environment variables, values carried from one step to the next, status checks, waits) and
// everything else becomes a comment that names it, so the script runs and shows what was left out.
package k6gen

import (
	"cmp"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/model"
)

// Source is what to export: a flow, or requests in the order given.
type Source struct {
	Title      string
	Collection model.Collection
	Flow       *model.Flow     // set: export this flow
	Requests   []model.Request // otherwise: send each request once, in this order
}

// Result is the script and what it leaves out.
type Result struct {
	Script string
	// Unsupported says, one line per gap, what the script does not do or write as it was.
	Unsupported []string
	// EnvVars are the names the script reads from __ENV, sorted: run k6 with -e NAME=value for each.
	EnvVars []string
}

// Generate writes the script for src.
func Generate(src Source) Result {
	g := &generator{w: &writer{env: map[string]bool{}}, src: src, ids: map[string]bool{}, vars: map[string]bool{}, carried: map[string]string{}}
	body := g.steps()
	return g.finish(body)
}

type generator struct {
	w       *writer
	src     Source
	ids     map[string]bool   // step ids used
	vars    map[string]bool   // flow variables written by set steps
	carried map[string]string // folder export, or a value kept: extracted name -> JS expression
	inputs  map[string]bool
	out     strings.Builder
}

// line writes one line. A comment stays on its line whatever the names in it hold: they come from files, and what
// follows a line break would be code.
func (g *generator) line(indent int, format string, args ...any) {
	text := fmt.Sprintf(format, args...)
	if strings.HasPrefix(format, "//") {
		text = oneLine(text)
	}
	g.out.WriteString(strings.Repeat("  ", indent))
	g.out.WriteString(text)
	g.out.WriteByte('\n')
}

// steps writes the body of the default function.
func (g *generator) steps() string {
	if g.src.Flow != nil {
		g.inputs = map[string]bool{}
		for _, in := range g.src.Flow.Inputs {
			g.inputs[in.Name] = true
			g.w.env[in.Name] = true
		}
		for _, n := range g.src.Flow.Nodes {
			for _, v := range n.Values {
				g.vars[v.Name] = true
			}
		}
		for _, n := range g.src.Flow.Nodes {
			g.node(n)
		}
	} else {
		for _, r := range g.src.Requests {
			g.requestStep(jsID(r.Path), r, model.RequestCall{}, true)
		}
	}
	return g.out.String()
}

// node writes one top-level step of a flow.
func (g *generator) node(n model.Node) {
	label := nodeLabel(n)
	if n.When != "" || n.Skipped || len(n.Needs) > 0 && n.Type != "request" {
		g.unsupportedStep(n, label, "a step that waits for others, runs conditionally or is switched off")
		return
	}
	switch n.Type {
	case "request":
		g.requestNode(n)
	case "delay":
		g.delay(n)
	case "set":
		g.set(n)
	case "log":
		g.logStep(n)
	case "note":
		g.line(1, "// note %s: %s", n.ID, oneLine(paramText(n, "text")))
	case "assert":
		g.assertStep(n)
	default:
		g.unsupportedStep(n, label, "the step type "+string(n.Type))
	}
}

func nodeLabel(n model.Node) string {
	if n.Name != "" {
		return n.ID + " (" + n.Name + ")"
	}
	return n.ID
}

func (g *generator) unsupportedStep(n model.Node, label, why string) {
	g.w.note("step %s is not exported: %s", label, why)
	g.line(1, "// not exported: step %s (%s)", n.ID, oneLine(why))
}

func paramText(n model.Node, key string) string {
	for _, p := range n.Params {
		if p.Key == key {
			if s, ok := p.Value.(string); ok {
				return s
			}
			return fmt.Sprint(p.Value)
		}
	}
	return ""
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (g *generator) requestNode(n model.Node) {
	call := n.Request
	if call == nil {
		g.unsupportedStep(n, nodeLabel(n), "a request step with no request")
		return
	}
	req, ok := g.find(call.Request)
	if !ok {
		g.unsupportedStep(n, nodeLabel(n), "its request "+refText(call.Request)+" is not in the collection")
		return
	}
	if call.Open != "" || call.Over != "" || call.Listen {
		g.unsupportedStep(n, nodeLabel(n), "a message step kept open between steps")
		return
	}
	g.requestStep(jsID(n.ID), req, *call, false)
}

func refText(r model.Ref) string {
	if r.Path != "" {
		return r.Path
	}
	return string(r.ID)
}

func (g *generator) find(r model.Ref) (model.Request, bool) {
	i := slices.IndexFunc(g.src.Collection.Requests, func(x model.Request) bool {
		return r.ID != "" && x.ID == r.ID || r.Path != "" && x.Path == r.Path
	})
	if i < 0 {
		return model.Request{}, false
	}
	return g.src.Collection.Requests[i], true
}

// version picks the version a call sends: the one the step names, the request's default, else the last.
func version(r model.Request, label string) (model.RequestVersion, bool) {
	for _, want := range []string{label, r.Default} {
		if i := slices.IndexFunc(r.Versions, func(v model.RequestVersion) bool { return want != "" && v.Label == want }); i >= 0 {
			return r.Versions[i], true
		}
	}
	if len(r.Versions) == 0 {
		return model.RequestVersion{}, false
	}
	return r.Versions[len(r.Versions)-1], true
}

// requestStep writes one request as an HTTP call with its checks and extractions.
func (g *generator) requestStep(id string, r model.Request, call model.RequestCall, carry bool) {
	id = g.uniqueID(id)
	v, ok := version(r, call.Version)
	if !ok || v.Family() != model.FamilyHTTP {
		g.w.note("request %s is not exported: only HTTP requests are", r.Path)
		g.line(1, "// not exported: request %s (not an HTTP request)", r.Path)
		return
	}
	sc := g.scopeFor(call, v)
	where := "request " + r.Path
	g.line(1, "// step %s: %s", id, r.Path)
	g.line(1, "{")
	g.withValues(call, sc, where)
	url := g.url(v, sc, where)
	headers := g.headers(v, call, sc, where)
	body, ctype := g.body(v, sc, where)
	if ctype != "" && !hasHeader(headers, "Content-Type") {
		headers = append(headers, [2]string{"Content-Type", jsString(ctype)})
	}
	g.line(2, "const res = http.request(%s, %s, %s, {", jsString(strings.ToUpper(cmp.Or(v.Method, "GET"))), url, body)
	g.line(3, "headers: {%s},", headerObject(headers))
	g.line(3, "tags: { name: %s },", jsString(r.Path))
	g.line(2, "});")
	g.line(2, "nodes.%s = { status: res.status, headers: res.headers, body: parseBody(res) };", id)
	g.extractions(id, v, where, carry)
	g.checks(r, v, where)
	g.line(1, "}")
}

func (g *generator) uniqueID(id string) string {
	base := id
	for n := 2; g.ids[id]; n++ {
		id = base + "_" + strconv.Itoa(n)
	}
	g.ids[id] = true
	return id
}

func (g *generator) scopeFor(call model.RequestCall, v model.RequestVersion) scope {
	sc := scope{with: map[string]bool{}, inputs: g.inputs, vars: g.vars, carried: g.carried, defaults: map[string]string{}}
	for _, kv := range call.With {
		sc.with[kv.Key] = true
	}
	for _, kv := range v.Variables {
		sc.defaults[kv.Key] = kv.Value
	}
	return sc
}

// withValues writes the step's `with` entries as w.
func (g *generator) withValues(call model.RequestCall, sc scope, where string) {
	outer := sc
	outer.with = nil // a with value reads the flow, never its own step's other values
	if len(call.With) == 0 {
		g.line(2, "const w = {};")
		return
	}
	g.line(2, "const w = {")
	for _, kv := range call.With {
		g.line(3, "%s: %s,", jsKey(kv.Key), g.w.text(kv.Value, outer, where+" with "+kv.Key))
	}
	g.line(2, "};")
}

func jsKey(k string) string {
	if identifier.MatchString(k) {
		return k
	}
	return jsString(k)
}

func (g *generator) url(v model.RequestVersion, sc scope, where string) string {
	url := g.w.text(v.URL, sc, where+" url")
	var pairs []string
	for _, q := range v.Query {
		if !q.Disabled {
			pairs = append(pairs, fmt.Sprintf("[%s, %s]", jsString(q.Key), g.w.text(q.Value, sc, where+" query "+q.Key)))
		}
	}
	if len(pairs) == 0 {
		return url
	}
	g.w.usesQuery = true
	return "withQuery(" + url + ", [" + strings.Join(pairs, ", ") + "])"
}

// headers are the headers the version and the step send, with the auth block's Authorization when it is basic.
func (g *generator) headers(v model.RequestVersion, call model.RequestCall, sc scope, where string) [][2]string {
	var out [][2]string
	add := func(kvs []model.KeyValue) {
		for _, h := range kvs {
			if h.Disabled {
				continue
			}
			value := g.w.text(h.Value, sc, where+" header "+h.Key)
			if i := slices.IndexFunc(out, func(x [2]string) bool { return strings.EqualFold(x[0], h.Key) }); i >= 0 {
				out[i][1] = value // the step's header replaces the version's
				continue
			}
			out = append(out, [2]string{h.Key, value})
		}
	}
	add(v.Headers)
	add(call.Headers)
	if v.Auth != nil {
		out = g.auth(out, v.Auth, sc, where)
	}
	return out
}

func (g *generator) auth(out [][2]string, a *model.Auth, sc scope, where string) [][2]string {
	params := map[string]string{}
	for _, p := range a.Params {
		params[p.Key] = p.Value
	}
	switch {
	case a.Type == model.AuthBasic && a.Use == "":
		g.w.usesBasic = true
		value := "`Basic ${encoding.b64encode(" + g.w.text(params["username"], sc, where+" auth") + " + \":\" + " + g.w.text(params["password"], sc, where+" auth") + ")}`"
		return append(out, [2]string{"Authorization", value})
	case a.Type == model.AuthAPIKey && a.Use == "" && strings.EqualFold(cmp.Or(params["in"], "header"), "header"):
		return append(out, [2]string{params["name"], g.w.text(params["value"], sc, where+" auth")})
	}
	g.w.note("%s: the auth block (%s) is not exported: add its header by hand", where, cmp.Or(a.Type, "named "+a.Use))
	return out
}

func hasHeader(headers [][2]string, name string) bool {
	return slices.ContainsFunc(headers, func(h [2]string) bool { return strings.EqualFold(h[0], name) })
}

func headerObject(headers [][2]string) string {
	if len(headers) == 0 {
		return ""
	}
	parts := make([]string, len(headers))
	for i, h := range headers {
		parts[i] = jsString(h[0]) + ": " + h[1]
	}
	return " " + strings.Join(parts, ", ") + " "
}

// body is the JavaScript for the request body and the content type to add when the version names none.
func (g *generator) body(v model.RequestVersion, sc scope, where string) (string, string) {
	b := v.Body
	switch {
	case b.Empty():
		return "null", ""
	case b.JSON != "":
		return g.w.text(b.JSON, sc, where+" body"), "application/json"
	case b.Text != "":
		return g.w.text(b.Text, sc, where+" body"), ""
	case len(b.Form) > 0:
		var parts []string
		for _, f := range b.Form {
			if !f.Disabled {
				parts = append(parts, jsKey(f.Key)+": "+g.w.text(f.Value, sc, where+" form "+f.Key))
			}
		}
		return "{ " + strings.Join(parts, ", ") + " }", ""
	}
	g.w.note("%s: its body (a file, multipart form or GraphQL document) is not exported and is sent empty", where)
	return "null", ""
}

// extractions carry values out of the response into nodes.<id> (and, in a folder export, to the requests after it).
func (g *generator) extractions(id string, v model.RequestVersion, where string, carry bool) {
	for _, e := range v.Extract {
		expr, ok := g.extractExpr(id, e)
		target := prop("nodes."+id, e.Name)
		if !ok {
			g.w.note("%s: the value %s (%s) is not exported", where, e.Name, extractionKind(e))
			g.line(2, "// not exported: value %s (%s)", e.Name, extractionKind(e))
			continue
		}
		g.line(2, "%s = %s;", target, expr)
		// A value kept beyond its send is read as {{name}} by the steps after it, in a flow as in a folder.
		if carry || e.Keep == model.KeepCollection || e.Keep == model.KeepGlobal {
			g.carried[e.Name] = target
		}
	}
}

func extractionKind(e model.Extraction) string {
	switch {
	case e.From == "body" && e.Regex != "":
		return "body regex"
	case e.From == "body":
		return "body path " + e.Path
	}
	return e.From
}

func (g *generator) extractExpr(id string, e model.Extraction) (string, bool) {
	node := "nodes." + id
	switch {
	case e.From == "body" && e.Regex != "":
		return "(() => { const m = new RegExp(" + jsString(e.Regex) + ").exec(res.body); return m ? (m[1] ?? m[0]) : undefined; })()", true
	case e.From == "body":
		path, ok := jsonPath(e.Path)
		if !ok {
			return "", false
		}
		return node + ".body" + path, true
	case e.From == "header":
		return "res.headers[" + jsString(http.CanonicalHeaderKey(e.Header)) + "]", true
	case e.From == "status":
		return "res.status", true
	case e.From == "cookie":
		return "res.cookies[" + jsString(e.Cookie) + "]?.[0]?.value", true
	}
	return "", false
}

var jsonPathStep = regexp.MustCompile(`^(?:\.([A-Za-z_][A-Za-z0-9_-]*)|\[(\d+)\]|\['([^'\\]*)'\]|\["([^"\\]*)"\])`)

// jsonPath turns a JSONPath of names and indexes ($.data.items[0].id) into optional chaining on the body. Filters,
// wildcards and recursive descent are not expressed.
func jsonPath(p string) (string, bool) {
	p = strings.TrimSpace(p)
	if !strings.HasPrefix(p, "$") {
		return "", false
	}
	rest, out := p[1:], ""
	for rest != "" {
		m := jsonPathStep.FindStringSubmatch(rest)
		if m == nil {
			return "", false
		}
		switch {
		case m[1] != "":
			out += "?." + m[1]
			if !identifier.MatchString(m[1]) {
				out = strings.TrimSuffix(out, "?."+m[1]) + "?.[" + jsString(m[1]) + "]"
			}
		case m[2] != "":
			out += "?.[" + m[2] + "]"
		default:
			out += "?.[" + jsString(m[3]+m[4]) + "]"
		}
		rest = rest[len(m[0]):]
	}
	return out, true
}

var statusAssert = regexp.MustCompile(`^status\s*(==|!=|<=|>=|<|>)\s*(\d{3})$`)

// checks are the simple status checks: the version's expect, its `status OP n` asserts, else "2xx".
func (g *generator) checks(r model.Request, v model.RequestVersion, where string) {
	var entries []string
	switch {
	case v.Expect != "":
		if js, ok := expectCheck(v.Expect); ok {
			entries = append(entries, fmt.Sprintf("%s: %s", jsString(r.Path+": status is "+v.Expect), js))
		} else {
			g.w.note("%s: expect %q is not exported", where, v.Expect)
		}
	case len(v.Assert) == 0:
		entries = append(entries, fmt.Sprintf("%s: (r) => r.status >= 200 && r.status < 300", jsString(r.Path+": status is 2xx")))
	}
	for _, a := range v.Assert {
		m := statusAssert.FindStringSubmatch(strings.TrimSpace(a))
		if m == nil {
			g.w.note("%s: the assert %q is not exported", where, a)
			g.line(2, "// not exported: assert %s", oneLine(a))
			continue
		}
		op := map[string]string{"==": "===", "!=": "!=="}[m[1]]
		op = cmp.Or(op, m[1])
		entries = append(entries, fmt.Sprintf("%s: (r) => r.status %s %s", jsString(r.Path+": "+strings.TrimSpace(a)), op, m[2]))
	}
	if len(entries) == 0 {
		return
	}
	g.line(2, "check(res, {")
	for _, e := range entries {
		g.line(3, "%s,", e)
	}
	g.line(2, "});")
}

// expectCheck is the check for an expect: list such as "200, 404", "400-499" or "4xx".
func expectCheck(expect string) (string, bool) {
	if _, err := model.ParseExpect(expect); err != nil {
		return "", false
	}
	var tests []string
	for part := range strings.SplitSeq(expect, ",") {
		part = strings.ToLower(strings.TrimSpace(part))
		lo, hi := part, part
		switch {
		case len(part) == 3 && part[1:] == "xx":
			lo, hi = part[:1]+"00", part[:1]+"99"
		case strings.Contains(part, "-"):
			lo, hi, _ = strings.Cut(part, "-")
		}
		if lo == hi {
			tests = append(tests, "r.status === "+lo)
		} else {
			tests = append(tests, fmt.Sprintf("(r.status >= %s && r.status <= %s)", strings.TrimSpace(lo), strings.TrimSpace(hi)))
		}
	}
	return "(r) => " + strings.Join(tests, " || "), true
}

func (g *generator) delay(n model.Node) {
	d := strings.TrimSpace(paramText(n, "duration"))
	dur, err := time.ParseDuration(d)
	if err != nil || dur < 0 {
		g.unsupportedStep(n, nodeLabel(n), "a delay that is not a fixed duration ("+d+")")
		return
	}
	g.line(1, "// step %s: wait %s", n.ID, d)
	g.line(1, "sleep(%s);", strconv.FormatFloat(dur.Seconds(), 'f', -1, 64))
}

func (g *generator) set(n model.Node) {
	if len(n.Values) == 0 {
		g.unsupportedStep(n, nodeLabel(n), "a set step written as a target and a value")
		return
	}
	sc := scope{inputs: g.inputs, vars: g.vars, carried: g.carried}
	for _, v := range n.Values {
		text, ok := v.Value.(string)
		switch {
		case ok && (v.From == "" || v.From == "expr"):
			g.line(1, "%s = %s;", prop("vars", v.Name), g.w.text(text, sc, "step "+n.ID))
		case ok && v.From == "literal":
			g.line(1, "%s = %s;", prop("vars", v.Name), jsString(text))
		default:
			g.w.note("step %s: the value %s (%s) is not exported", n.ID, v.Name, cmp.Or(v.From, "expr"))
			g.line(1, "// not exported: value %s of step %s", v.Name, n.ID)
		}
	}
}

func (g *generator) logStep(n model.Node) {
	sc := scope{inputs: g.inputs, vars: g.vars, carried: g.carried}
	g.line(1, "console.log(%s);", g.w.text(paramText(n, "value"), sc, "step "+n.ID))
}

var nodeStatusAssert = regexp.MustCompile(`^nodes\.([A-Za-z0-9_-]+)\.status\s*(==|!=|<=|>=|<|>)\s*(\d{3})$`)

func (g *generator) assertStep(n model.Node) {
	check := strings.TrimSpace(paramText(n, "check"))
	m := nodeStatusAssert.FindStringSubmatch(check)
	if m == nil {
		g.unsupportedStep(n, nodeLabel(n), "the assert "+check)
		return
	}
	op := cmp.Or(map[string]string{"==": "===", "!=": "!=="}[m[2]], m[2])
	g.line(1, "check(nodes.%s, { %s: (x) => x.status %s %s });", jsID(m[1]), jsString(n.ID+": "+check), op, m[3])
}

// finish wraps the steps in the script: imports, options, inputs, helpers and the default function.
func (g *generator) finish(body string) Result {
	var b strings.Builder
	title := oneLine(g.src.Title)
	b.WriteString("// Generated by `flowi export k6` from " + title + ".\n")
	b.WriteString("// A starting point for a load test, not a copy: what k6 cannot say simply is left out and marked \"not exported\".\n")
	env := slices.Sorted(mapKeys(g.w.env))
	if len(env) > 0 {
		b.WriteString("//\n// Variables and secrets are environment variables of the script. Run it with, for example:\n")
		var flags []string
		for _, e := range env {
			flags = append(flags, "-e "+oneLine(e)+"=...")
		}
		b.WriteString("//   k6 run " + strings.Join(flags, " ") + " script.js\n")
		b.WriteString("// Secrets are named SECRET_<name>; their values are never written into this file.\n")
	}
	b.WriteString("\nimport http from \"k6/http\";\nimport { check, sleep } from \"k6\";\n")
	if g.w.usesBasic {
		b.WriteString("import encoding from \"k6/encoding\";\n")
	}
	b.WriteString("\nexport const options = { vus: 1, iterations: 1 };\n\n")
	if len(g.inputs) > 0 {
		b.WriteString("// The flow's inputs; give one with -e <name>=<value>.\nconst inputs = {\n")
		for _, in := range g.src.Flow.Inputs {
			b.WriteString("  " + jsKey(in.Name) + ": " + prop("__ENV", in.Name) + " ?? " + jsString(in.Default) + ",\n")
		}
		b.WriteString("};\n\n")
	}
	b.WriteString("function parseBody(res) {\n  try {\n    return res.json();\n  } catch (e) {\n    return null;\n  }\n}\n\n")
	if g.w.usesQuery {
		b.WriteString("function withQuery(url, pairs) {\n  const query = pairs.map(([k, v]) => `${encodeURIComponent(k)}=${encodeURIComponent(v)}`).join(\"&\");\n  return query === \"\" ? url : url + (url.includes(\"?\") ? \"&\" : \"?\") + query;\n}\n\n")
	}
	b.WriteString("export default function () {\n  const nodes = {}; // what each step received and extracted\n  const vars = {}; // the flow's variables\n")
	b.WriteString(body)
	b.WriteString("}\n")
	res := Result{Script: b.String(), Unsupported: g.w.unsupported, EnvVars: slices.Sorted(mapKeys(g.w.env))}
	return res
}

func mapKeys[K comparable, V any](m map[K]V) func(yield func(K) bool) {
	return func(yield func(K) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}
