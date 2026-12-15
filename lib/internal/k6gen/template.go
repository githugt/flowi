// SPDX-License-Identifier: Apache-2.0

package k6gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// scope is what a template can read while a step is written: the names the step was given with `with`, the flow's
// inputs and variables, and (in a folder of requests) values an earlier request extracted.
type scope struct {
	with     map[string]bool
	inputs   map[string]bool
	vars     map[string]bool   // flow variables a set step writes
	carried  map[string]string // folder export: a bare name an earlier request extracted -> its JS expression
	defaults map[string]string // the request version's own variable defaults
}

var (
	templatePattern = regexp.MustCompile(`\{\{\s*(.*?)\s*\}\}`)
	// simplePath is a reference with no operators: names, dots and [0] indexes.
	simplePath = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_-]*|\[\d+\])*$`)
	identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)
)

// writer collects what a script needs while its templates are translated.
type writer struct {
	env         map[string]bool // __ENV names read
	unsupported []string
	usesQuery   bool
	usesBasic   bool
}

func (w *writer) note(format string, args ...any) {
	w.unsupported = append(w.unsupported, fmt.Sprintf(format, args...))
}

// jsString is s as a JavaScript string literal, double-quoted.
func jsString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return `""` // a string always encodes
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// prop is base.name, or base["name"] when name is not an identifier.
func prop(base, name string) string {
	if identifier.MatchString(name) {
		return base + "." + name
	}
	return base + "[" + jsString(name) + "]"
}

// jsID is a JavaScript identifier for a node id or path: anything but a letter, digit or _ becomes _.
func jsID(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	id := b.String()
	if id == "" || id[0] >= '0' && id[0] <= '9' {
		id = "_" + id
	}
	return id
}

// text translates a template string into a JavaScript expression: a plain string literal when it holds no template, a
// template literal otherwise. A template expression this export cannot express (a function, an operator, a filter) is
// kept as written in the text and reported, so the script still runs and the gap is visible.
func (w *writer) text(s string, sc scope, where string) string {
	if !templatePattern.MatchString(s) {
		return jsString(s)
	}
	var b strings.Builder
	b.WriteByte('`')
	last := 0
	for _, m := range templatePattern.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(escapeLiteral(s[last:m[0]]))
		expr := s[m[2]:m[3]]
		if js, ok := w.reference(expr, sc); ok {
			b.WriteString("${" + js + "}")
		} else {
			w.note("%s: the template {{%s}} is not exported and stays as written", where, expr)
			b.WriteString(escapeLiteral(s[m[0]:m[1]]))
		}
		last = m[1]
	}
	b.WriteString(escapeLiteral(s[last:]))
	b.WriteByte('`')
	return b.String()
}

func escapeLiteral(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "`", "\\`")
	return strings.ReplaceAll(s, "${", `\${`)
}

// reference turns one template expression into JavaScript, or says it cannot.
func (w *writer) reference(expr string, sc scope) (string, bool) {
	if !simplePath.MatchString(expr) {
		return "", false
	}
	head, rest, _ := strings.Cut(expr, ".")
	switch head {
	case "env":
		return w.envVar(rest, "")
	case "secret":
		return w.envVar(rest, "SECRET_")
	case "inputs":
		return chain("inputs", rest), rest != ""
	case "with":
		return chain("w", rest), rest != ""
	case "vars", "var":
		return chain("vars", rest), rest != ""
	case "nodes":
		id, path, _ := strings.Cut(rest, ".")
		if id == "" {
			return "", false
		}
		return chain("nodes."+jsID(id), path), true
	}
	return w.bare(expr, sc)
}

func (w *writer) envVar(name, prefix string) (string, bool) {
	if name == "" || strings.ContainsAny(name, ".[") {
		return "", false
	}
	w.env[prefix+name] = true
	return prop("__ENV", prefix+name), true
}

// bare resolves a name written without a scope the way Flowi does: the step's `with`, the flow's inputs and variables,
// a value an earlier request extracted (folder export), the request's own default, then the environment.
func (w *writer) bare(expr string, sc scope) (string, bool) {
	name, rest, _ := strings.Cut(expr, ".")
	if strings.ContainsAny(name, "[") {
		return "", false
	}
	switch {
	case sc.with[name]:
		return chain(prop("w", name), rest), true
	case sc.inputs[name]:
		return chain(prop("inputs", name), rest), true
	case sc.vars[name]:
		return chain(prop("vars", name), rest), true
	case sc.carried[name] != "":
		return chain(sc.carried[name], rest), true
	}
	if rest != "" {
		return "", false
	}
	w.env[name] = true
	if d, ok := sc.defaults[name]; ok {
		return "(" + prop("__ENV", name) + " ?? " + jsString(d) + ")", true
	}
	return prop("__ENV", name), true
}

// chain appends the dotted path to base with optional chaining, so a value that is not there reads as undefined
// instead of stopping the script.
func chain(base, path string) string {
	if path == "" {
		return base
	}
	out := base
	for _, part := range splitPath(path) {
		switch {
		case part[0] == '[':
			out += "?." + part
		case identifier.MatchString(part):
			out += "?." + part
		default:
			out += "?.[" + jsString(part) + "]"
		}
	}
	return out
}

// splitPath splits a.b[0].c into "a", "b", "[0]", "c".
func splitPath(p string) []string {
	var parts []string
	for _, seg := range strings.Split(p, ".") {
		name, idx, _ := strings.Cut(seg, "[")
		if name != "" {
			parts = append(parts, name)
		}
		if idx != "" {
			for _, i := range strings.Split(idx, "[") {
				parts = append(parts, "["+strings.TrimSuffix(i, "]")+"]")
			}
		}
	}
	return parts
}
