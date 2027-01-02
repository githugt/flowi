// SPDX-License-Identifier: Apache-2.0

// Package typegen writes type declarations for a JSON value, to paste into the code that reads it: TypeScript
// interfaces, Go structs or Kotlin data classes. The types describe the one sample: an array's items are the union of
// its elements, and a field some element lacks is optional. The keys come from a server, so none reaches the code
// unescaped.
package typegen

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/githugt/flowi/lib/schemainfer"
)

// The languages Generate writes.
const (
	TypeScript = "typescript"
	Go         = "go"
	Kotlin     = "kotlin"
)

// ErrLanguage is returned for a language Generate does not write.
var ErrLanguage = errors.New("types can be written as typescript, go or kotlin")

// Generate declares the type of sample, a decoded JSON value, as name and the types it is made of. Decode with
// json.Decoder.UseNumber to keep 1 and 1.0 apart.
func Generate(lang, name string, sample any) (string, error) {
	var d dialect
	switch lang {
	case TypeScript:
		d = typescript{}
	case Go:
		d = golang{}
	case Kotlin:
		d = kotlin{}
	default:
		return "", ErrLanguage
	}
	schema := schemainfer.Infer(sample)
	g := &generator{d: d, names: map[string]string{}}
	root := typeName(name, "Response")
	if t := g.shape(schema); t.fields == nil {
		// The body is not an object: its type gets the name, and what it holds the types after it.
		g.names[root] = ""
		g.decls = append(g.decls, d.alias(root, g.ref(t, root+"Item")))
	} else {
		g.declare(t, root)
	}
	slices.Reverse(g.decls) // what a type is made of is declared first, and read last
	out := strings.Join(g.decls, "\n")
	if schema["x-flowi-truncated"] == true {
		out = "// The body is large: these types describe only the part that was read.\n" + out
	}
	return out, nil
}

// shape is a schema read for writing: the kinds a value can be, and what an array or object of it holds.
type shape struct {
	kinds    []string // without "null"
	nullable bool
	items    *shape
	fields   []field // nil unless the value is an object with fields
}

type field struct {
	key      string
	optional bool
	of       shape
}

type generator struct {
	d     dialect
	decls []string          // declarations, each after those it uses
	names map[string]string // name to the declaration's fields, so that one shape met twice is declared once
}

func (g *generator) shape(s schemainfer.Schema) shape {
	var out shape
	var kinds []any
	switch t := s["type"].(type) {
	case string:
		kinds = []any{t}
	case []any:
		kinds = t
	case []string:
		for _, k := range t {
			kinds = append(kinds, k)
		}
	}
	for _, k := range kinds {
		if k == "null" {
			out.nullable = true
		} else if text, ok := k.(string); ok {
			out.kinds = append(out.kinds, text)
		}
	}
	if items, ok := s["items"].(map[string]any); ok {
		it := g.shape(items)
		out.items = &it
	}
	if props, ok := s["properties"].(map[string]any); ok && len(props) > 0 {
		required, _ := s["required"].([]any)
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			p, _ := props[k].(map[string]any)
			out.fields = append(out.fields, field{key: k, optional: !slices.Contains(required, any(k)), of: g.shape(p)})
		}
	}
	return out
}

// ref is the type expression for t, declaring the objects in it under names made from name.
func (g *generator) ref(t shape, name string) string {
	if len(t.kinds) != 1 {
		return g.d.union(g, t, name)
	}
	var out string
	switch t.kinds[0] {
	case "object":
		if t.fields == nil {
			out = g.d.anyObject()
		} else {
			out = g.declare(t, name)
		}
	case "array":
		if t.items == nil {
			out = g.d.list(g.d.unknown())
		} else {
			out = g.d.list(g.ref(*t.items, singular(name)))
		}
	default:
		out = g.d.scalar(t.kinds[0])
	}
	if t.nullable {
		out = g.d.nullable(out)
	}
	return out
}

// declare writes the declaration of an object and returns its name.
func (g *generator) declare(t shape, name string) string {
	used := map[string]bool{}
	lines := make([]string, 0, len(t.fields))
	for _, f := range t.fields {
		lines = append(lines, g.d.field(g, f, name, used))
	}
	body := strings.Join(lines, "\n")
	chosen := name
	for n := 2; ; n++ {
		had, taken := g.names[chosen]
		if !taken {
			break
		}
		if had == body {
			return chosen
		}
		chosen = name + strconv.Itoa(n)
	}
	g.names[chosen] = body
	g.decls = append(g.decls, g.d.object(chosen, lines))
	return chosen
}

// dialect is how one language writes the types.
type dialect interface {
	scalar(kind string) string
	unknown() string
	anyObject() string
	list(of string) string
	nullable(of string) string
	// union is the type of a value seen as several kinds, or only ever as null.
	union(g *generator, t shape, name string) string
	field(g *generator, f field, owner string, used map[string]bool) string
	object(name string, fields []string) string
	alias(name, of string) string
}

// words splits a key into the words of an identifier: at what is not a letter or digit, and where case turns.
func words(key string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, string(cur))
			cur = nil
		}
	}
	runes := []rune(key)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
			continue
		case unicode.IsUpper(r) && len(cur) > 0 &&
			(!unicode.IsUpper(cur[len(cur)-1]) || i+1 < len(runes) && unicode.IsLower(runes[i+1])):
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

func capitalised(w string) string {
	r := []rune(strings.ToLower(w))
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// typeName is key as a type name, or fallback when it has no letters to make one of.
func typeName(key, fallback string) string {
	var b strings.Builder
	for _, w := range words(key) {
		b.WriteString(capitalised(w))
	}
	name := b.String()
	if name == "" || !unicode.IsLetter([]rune(name)[0]) {
		return fallback + name
	}
	return name
}

// singular is a guess at what one element of a list called name is: "Orders" holds Order values.
func singular(name string) string {
	switch {
	case strings.HasSuffix(name, "ies") && len(name) > 3:
		return name[:len(name)-3] + "y"
	case strings.HasSuffix(name, "sses"), strings.HasSuffix(name, "xes"), strings.HasSuffix(name, "ches"):
		return name[:len(name)-2]
	case strings.HasSuffix(name, "ss"), strings.HasSuffix(name, "us"):
		return name + "Item"
	case strings.HasSuffix(name, "s") && len(name) > 1:
		return name[:len(name)-1]
	case strings.HasSuffix(name, "Item"):
		return name
	}
	return name + "Item"
}

// unused is name, or name with the first number that makes it new among a type's fields.
func unused(name string, used map[string]bool) string {
	out := name
	for n := 2; used[out]; n++ {
		out = fmt.Sprintf("%s%d", name, n)
	}
	used[out] = true
	return out
}
