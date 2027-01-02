// SPDX-License-Identifier: Apache-2.0

package template

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/expr-lang/expr"
)

// Namespace is a lazily resolved scope, such as secrets that unlock the
// vault on first read. Lookup reports whether the key exists.
type Namespace interface {
	Lookup(key string) (any, bool)
}

// GeneratorFunc produces the value of a $generator.
type GeneratorFunc func(name string, args []any) (any, error)

// Scope is what expressions can read.
type Scope struct {
	// Values maps namespace names (env, vars, nodes, secret, request,
	// response, status, with, …) to map[string]any, []any, Namespace or
	// scalar values.
	Values map[string]any
	// Bare lists the namespaces searched, narrowest first, for a name
	// written without a namespace ({{email}}).
	Bare []string
	// Gen produces generator values; nil makes any generator use fail.
	Gen GeneratorFunc
	// Lenient makes undefined references nil instead of errors. Used for
	// the best-effort view of a request that pre-hooks read.
	Lenient bool
	// Cache holds compiled expressions for Check and RenderJSON; nil compiles each time.
	Cache *Cache
}

// Result is an evaluated template.
type Result struct {
	Value any
	// Tainted is true when a secret.* value was read, so callers can mask
	// the whole field (a Basic header built from a secret, for example).
	Tainted bool
	// Shown is the rendered text with only the parts that read a secret replaced by Hidden. It is set by Render and
	// RenderJSON when Tainted; empty means the whole value has to be hidden.
	Shown string
	// Secrets are those parts, as text, so that a caller can mask them where they turn up again.
	Secrets []string
}

// Hidden stands for a secret part in Result.Shown. It reads the same as the vault's mask.
const Hidden = "••••••"

// Eval evaluates the template. A template that is exactly one placeholder
// keeps the expression's type; anything else is a string.
func (t Template) Eval(s Scope) (Result, error) {
	if len(t.segments) == 1 && t.segments[0].expr != nil {
		return t.segments[0].expr.run(s)
	}
	return t.Render(s)
}

// Render evaluates the template to a string; nil becomes "". Every
// undefined reference is reported, not just the first.
func (t Template) Render(s Scope) (Result, error) {
	var out, shown strings.Builder
	var errs []error
	var secrets []string
	tainted := false
	for _, seg := range t.segments {
		if seg.expr == nil {
			out.WriteString(seg.text)
			shown.WriteString(seg.text)
			continue
		}
		r, err := seg.expr.run(s)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		tainted = tainted || r.Tainted
		text := stringify(r.Value)
		out.WriteString(text)
		if r.Tainted {
			secrets = append(secrets, text)
			shown.WriteString(Hidden)
		} else {
			shown.WriteString(text)
		}
	}
	if len(errs) > 0 {
		return Result{}, errors.Join(errs...)
	}
	res := Result{Value: out.String(), Tainted: tainted}
	if tainted {
		res.Shown, res.Secrets = shown.String(), secrets
	}
	return res, nil
}

// Check evaluates src, a boolean expression without braces (assert checks,
// when conditions).
func Check(src string, s Scope) (bool, Result, error) {
	e, err := s.Cache.compileCheck(src)
	if err != nil {
		return false, Result{}, &SyntaxError{Detail: err.Error()}
	}
	r, err := e.run(s)
	if err != nil {
		return false, r, withTextHint(src, err)
	}
	ok, isBool := r.Value.(bool)
	if !isBool {
		return false, r, fmt.Errorf("%q is %T, not a boolean", src, r.Value)
	}
	return ok, r, nil
}

// run resolves the expression's references and evaluates it.
func (e *expression) run(s Scope) (Result, error) {
	env, tainted, err := e.environment(s)
	if err != nil {
		return Result{}, err
	}
	var genErr error
	env[genFunc] = generatorCall(s.Gen, &genErr)
	env[isEmptyFunc] = isEmpty
	env[strFunc] = stringify
	v, err := expr.Run(e.program, env)
	if genErr != nil {
		return Result{}, genErr
	}
	if err != nil {
		return Result{}, errors.New(firstLine(err.Error()))
	}
	return Result{Value: v, Tainted: tainted}, nil
}

// environment resolves every reference chain into the synthetic variables
// the compiled program reads.
func (e *expression) environment(s Scope) (map[string]any, bool, error) {
	env := make(map[string]any, len(e.chains)+2)
	tainted := false
	var errs []error
	for i, c := range e.chains {
		tainted = tainted || c.root() == secretRoot
		v, ok := resolve(c, s)
		if !ok && !c.guarded && !s.Lenient {
			errs = append(errs, &UndefinedError{Name: c.dotted()})
		}
		env[refName(i)] = v
	}
	return env, tainted, errors.Join(errs...)
}

// generatorCall adapts Scope.Gen for expr. Generator errors are captured
// in *errOut because expr does not preserve error types.
func generatorCall(gen GeneratorFunc, errOut *error) func(args ...any) (any, error) {
	return func(args ...any) (any, error) {
		name, _ := args[0].(string)
		if gen == nil {
			*errOut = &UnknownGeneratorError{Name: name}
			return nil, *errOut
		}
		v, err := gen(name, args[1:])
		if err != nil {
			*errOut = err
		}
		return v, err
	}
}

// resolve follows a chain from its root. A root that is not a namespace is
// searched in the Bare namespaces, narrowest first.
func resolve(c chain, s Scope) (any, bool) {
	cur, ok := rootValue(c.root(), s)
	for _, step := range c.path[1:] {
		if !ok {
			return nil, false
		}
		cur, ok = stepInto(cur, step)
	}
	return cur, ok
}

func rootValue(name string, s Scope) (any, bool) {
	if v, ok := s.Values[name]; ok {
		return v, true
	}
	for _, ns := range s.Bare {
		if v, ok := stepInto(s.Values[ns], name); ok {
			return v, true
		}
	}
	return nil, false
}

func stepInto(v any, step any) (any, bool) {
	switch c := v.(type) {
	case map[string]any:
		key, ok := step.(string)
		if !ok {
			return nil, false
		}
		got, found := c[key]
		return got, found
	case map[string]string:
		key, ok := step.(string)
		if !ok {
			return nil, false
		}
		got, found := c[key]
		return got, found
	case Namespace:
		key, ok := step.(string)
		if !ok {
			return nil, false
		}
		return c.Lookup(key)
	case []any:
		i, ok := step.(int)
		if !ok || i < 0 || i >= len(c) {
			return nil, false
		}
		return c[i], true
	}
	return nil, false
}

// stringify converts a value to the text inserted into a template.
func stringify(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case bool:
		return strconv.FormatBool(x)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case uint64:
		return strconv.FormatUint(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case time.Duration:
		return x.String()
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case fmt.Stringer:
		return x.String()
	case map[string]any, []any:
		return string(marshalJSON(x))
	}
	return fmt.Sprint(v)
}

// marshalJSON encodes v without HTML escaping (bodies are not HTML).
// Values from templates are always encodable; a failure falls back to the
// value's printed form rather than losing it.
func marshalJSON(v any) []byte {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return []byte(strconv.Quote(fmt.Sprint(v)))
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// String converts a value to text the way templates insert it.
func String(v any) string { return stringify(v) }

// CheckSyntax reports whether src, a boolean expression without braces
// (an assert check or a when condition), compiles.
func CheckSyntax(src string) error { return (*Cache)(nil).CheckSyntax(src) }

// CheckSyntax is the package-level CheckSyntax with c's compiled expressions reused (c may be nil).
func (c *Cache) CheckSyntax(src string) error {
	if _, err := c.compileCheck(src); err != nil {
		return &SyntaxError{Detail: err.Error()}
	}
	return nil
}

// textOperand finds what a text operator (contains, startsWith, endsWith, matches) is given when it is not a quoted
// text: a name ({{example_id}} or example_id) that may hold a number.
var textOperand = regexp.MustCompile(`\b(contains|startsWith|endsWith|matches)\s+(\{\{[^}]*\}\}|[A-Za-z_][A-Za-z0-9_.]*(?:\[[^\]]*\])*)`)

// withTextHint adds what to write instead when a text operator was given a value that is not text. Before: the check
// response.body contains {{example_id}} failed with expr's "interface {} is int, not string (1:15)" and no way out.
func withTextHint(src string, err error) error {
	if !strings.Contains(err.Error(), "interface conversion") {
		return err
	}
	m := textOperand.FindStringSubmatch(src)
	if m == nil {
		return err
	}
	name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(m[2], "{{"), "}}"))
	return fmt.Errorf("%w. Try %s \"{{%s}}\": in quotes the value is compared as text", err, m[1], name)
}
