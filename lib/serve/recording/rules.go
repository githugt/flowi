// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Kind is the one thing a rule looks at. A rule never reads headers or bodies, so a word in a body cannot ignore a call.
type Kind string

// The things a rule can look at.
const (
	KindMethod Kind = "method" // the HTTP method
	KindPath   Kind = "path"   // the path of the call, without its query
	KindStatus Kind = "status" // the status of the answer
	KindType   Kind = "type"   // the kind of thing the answer is: image, style, script or font
)

// Op is how a rule compares what it looks at with its value. Every comparison has its opposite ("is not", "does not
// contain"): a rule with it ignores the calls the plain one would leave, which is how "keep only GET" is written.
type Op string

// The comparisons.
const (
	OpIs       Op = "is"
	OpIsNot    Op = "isnot"
	OpIn       Op = "in"     // includes one of a list written with commas
	OpNotIn    Op = "notin"  // includes none of that list
	OpStarts   Op = "starts" // path starts with
	OpNotStart Op = "notstarts"
	OpEnds     Op = "ends" // path ends with
	OpNotEnds  Op = "notends"
	OpContains Op = "contains" // path contains
	OpNotCont  Op = "notcontains"
	OpMatches  Op = "matches" // path matches a pattern where * stands for any text
	OpNotMatch Op = "notmatches"
)

// words says the comparison as it reads after "Path", "Method" and so on.
func (o Op) words() string {
	switch o {
	case OpIsNot:
		return "is not"
	case OpIn:
		return "includes"
	case OpNotIn:
		return "does not include"
	case OpStarts:
		return "starts with"
	case OpNotStart:
		return "does not start with"
	case OpEnds:
		return "ends with"
	case OpNotEnds:
		return "does not end with"
	case OpContains:
		return "contains"
	case OpNotCont:
		return "does not contain"
	case OpMatches:
		return "matches"
	case OpNotMatch:
		return "does not match"
	}
	return "is"
}

// base is the comparison without its "not", and whether it had one.
func (o Op) base() (Op, bool) {
	switch o {
	case OpIsNot:
		return OpIs, true
	case OpNotIn:
		return OpIn, true
	case OpNotStart:
		return OpStarts, true
	case OpNotEnds:
		return OpEnds, true
	case OpNotCont:
		return OpContains, true
	case OpNotMatch:
		return OpMatches, true
	}
	return o, false
}

// listedOps are the comparisons of the things with a few fixed values (method, status, type); pathOps are the path's.
func listedOps() []Op { return []Op{OpIs, OpIsNot, OpIn, OpNotIn} }

func pathOps() []Op {
	return []Op{OpStarts, OpNotStart, OpContains, OpNotCont, OpEnds, OpNotEnds, OpMatches, OpNotMatch, OpIs, OpIsNot}
}

// values splits a list written with commas.
func values(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Built-in rules. They are in every session's list and can be switched off.
const (
	BuiltinPreflight = "preflight"
	BuiltinStatic    = "static"
)

// Rule ignores the calls it matches: they are still passed on and answered, and held under Ignored, where they can be
// added back.
type Rule struct {
	ID      string `json:"id"`
	Builtin string `json:"builtin,omitempty"` // BuiltinPreflight or BuiltinStatic; Kind, Op and Value are then empty
	Kind    Kind   `json:"kind,omitempty"`
	Op      Op     `json:"op,omitempty"`
	Value   string `json:"value,omitempty"`
	Off     bool   `json:"off,omitempty"`
}

// DefaultRules are the built-in rules, on.
func DefaultRules() []Rule {
	return []Rule{{ID: BuiltinPreflight, Builtin: BuiltinPreflight}, {ID: BuiltinStatic, Builtin: BuiltinStatic}}
}

// TypeClasses are the values of a type rule.
func TypeClasses() []string { return []string{"image", "style", "script", "font"} }

// Validate says why a rule cannot be used, or nil.
func (r Rule) Validate() error {
	if r.Builtin != "" {
		if r.Builtin != BuiltinPreflight && r.Builtin != BuiltinStatic {
			return fmt.Errorf("there is no built-in rule %q", r.Builtin)
		}
		return nil
	}
	value := strings.TrimSpace(r.Value)
	if value == "" {
		return fmt.Errorf("the %s needs a value", r.Kind)
	}
	var one func(string) error
	switch r.Kind {
	case KindMethod:
		one = func(v string) error {
			if !validMethod(v) {
				return fmt.Errorf("%q is not an HTTP method", v)
			}
			return nil
		}
	case KindPath:
		if !slices.Contains(pathOps(), r.Op) {
			return fmt.Errorf("a path rule is \"starts with\", \"ends with\", \"contains\", \"matches\" or \"is\", or the opposite of one")
		}
		if base, _ := r.Op.base(); (base == OpStarts || base == OpMatches || base == OpIs) && !strings.HasPrefix(value, "/") {
			return fmt.Errorf("a path starts with /")
		}
		return nil
	case KindStatus:
		one = func(v string) error {
			if _, ok := statusPattern(v); !ok {
				return fmt.Errorf("%q is not a status: write 304 or 3xx", v)
			}
			return nil
		}
	case KindType:
		one = func(v string) error {
			if !slices.Contains(TypeClasses(), v) {
				return fmt.Errorf("%q is not a type: choose %s", v, strings.Join(TypeClasses(), ", "))
			}
			return nil
		}
	default:
		return fmt.Errorf("a rule looks at the method, the path, the status or the type, not %q", r.Kind)
	}
	if !slices.Contains(listedOps(), r.Op) {
		return fmt.Errorf("a %s rule is \"is\", \"is not\", \"includes\" or \"does not include\"", r.Kind)
	}
	vs := []string{value}
	if base, _ := r.Op.base(); base == OpIn {
		if vs = values(value); len(vs) == 0 {
			return fmt.Errorf("the %s needs a value", r.Kind)
		}
	}
	for _, v := range vs {
		if err := one(v); err != nil {
			return err
		}
	}
	return nil
}

// Label is the rule as a short sentence, as the screen shows it.
func (r Rule) Label() string {
	switch r.Builtin {
	case BuiltinPreflight:
		return "CORS preflight"
	case BuiltinStatic:
		return "Static files"
	}
	words := r.Op.words()
	value := r.Value
	if base, _ := r.Op.base(); base == OpIn {
		value = strings.Join(values(value), ", ")
	}
	switch r.Kind {
	case KindMethod:
		return "Method " + words + " " + strings.ToUpper(value)
	case KindPath:
		return "Path " + words + " " + value
	case KindStatus:
		return "Status " + words + " " + value
	case KindType:
		return "Type " + words + " " + value
	}
	return string(r.Kind)
}

// matches reports whether the rule ignores the call.
func (r Rule) matches(c *Call) bool {
	if r.Off {
		return false
	}
	switch r.Builtin {
	case BuiltinPreflight:
		return c.Method == http.MethodOptions && c.ReqHeader.Get("Access-Control-Request-Method") != ""
	case BuiltinStatic:
		return isStatic(c)
	}
	op, not := r.Op.base()
	value := strings.TrimSpace(r.Value)
	var hit bool
	if op == OpIn {
		hit = slices.ContainsFunc(values(value), func(v string) bool { return r.hits(OpIs, v, c) })
	} else {
		hit = r.hits(op, value, c)
	}
	return hit != not
}

// hits says whether one comparison, without a "not", holds for the call.
func (r Rule) hits(op Op, value string, c *Call) bool {
	switch r.Kind {
	case KindMethod:
		return strings.EqualFold(c.Method, value)
	case KindPath:
		switch op {
		case OpStarts:
			return strings.HasPrefix(c.Path, value)
		case OpEnds:
			return strings.HasSuffix(c.Path, value)
		case OpContains:
			return strings.Contains(c.Path, value)
		case OpMatches:
			return globMatches(value, c.Path)
		}
		return c.Path == value
	case KindStatus:
		match, ok := statusPattern(value)
		return ok && match(c.Status)
	case KindType:
		return typeOf(c) == value
	}
	return false
}

func validMethod(m string) bool {
	switch strings.ToUpper(m) {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE", "CONNECT":
		return true
	}
	return false
}

// statusPattern reads "304" or "3xx".
func statusPattern(v string) (func(int) bool, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) == 3 && v[1:] == "xx" && v[0] >= '1' && v[0] <= '5' {
		class := int(v[0] - '0')
		return func(s int) bool { return s/100 == class }, true
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 100 || n > 599 {
		return nil, false
	}
	return func(s int) bool { return s == n }, true
}

// globMatches matches a path with * for any text (also across slashes) and ? for one character.
func globMatches(pattern, path string) bool {
	var b strings.Builder
	b.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '*':
			b.WriteString(".*")
		case '?':
			b.WriteString(".")
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	return err == nil && re.MatchString(path)
}

// typeOf says which kind of thing the answer is, from its content type, or from the path's extension when the answer
// does not say: "image", "style", "script", "font" or "".
func typeOf(c *Call) string {
	mime := strings.ToLower(strings.TrimSpace(strings.SplitN(c.ResHeader.Get("Content-Type"), ";", 2)[0]))
	switch {
	case strings.HasPrefix(mime, "image/"):
		return "image"
	case mime == "text/css":
		return "style"
	case mime == "application/javascript", mime == "text/javascript", mime == "application/x-javascript", mime == "application/ecmascript":
		return "script"
	case strings.HasPrefix(mime, "font/"), mime == "application/font-woff", mime == "application/vnd.ms-fontobject", mime == "application/x-font-ttf":
		return "font"
	case mime != "":
		return ""
	}
	switch ext := strings.ToLower(c.Path[strings.LastIndex(c.Path, ".")+1:]); {
	case strings.LastIndex(c.Path, ".") < 0:
		return ""
	case slices.Contains([]string{"png", "jpg", "jpeg", "gif", "svg", "ico", "webp", "avif"}, ext):
		return "image"
	case ext == "css":
		return "style"
	case slices.Contains([]string{"js", "mjs"}, ext):
		return "script"
	case slices.Contains([]string{"woff", "woff2", "ttf", "otf", "eot"}, ext):
		return "font"
	}
	return ""
}

// isStatic is what the built-in static files rule ignores.
func isStatic(c *Call) bool { return typeOf(c) != "" }
