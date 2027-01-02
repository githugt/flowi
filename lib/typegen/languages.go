// SPDX-License-Identifier: Apache-2.0

package typegen

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

type typescript struct{}

func (typescript) scalar(kind string) string {
	switch kind {
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	}
	return "string"
}
func (typescript) unknown() string           { return "unknown" }
func (typescript) anyObject() string         { return "Record<string, unknown>" }
func (typescript) nullable(of string) string { return of + " | null" }
func (typescript) alias(name, of string) string {
	return "export type " + name + " = " + of + "\n"
}

func (typescript) list(of string) string {
	if strings.Contains(of, " ") && !strings.HasPrefix(of, "Record<") {
		of = "(" + of + ")"
	}
	return of + "[]"
}

func (d typescript) union(g *generator, t shape, name string) string {
	var parts []string
	for _, k := range t.kinds {
		one := shape{kinds: []string{k}, items: t.items, fields: t.fields}
		if p := g.ref(one, name); !slices.Contains(parts, p) {
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return d.unknown() // only ever null: that says nothing of what it holds
	}
	if t.nullable {
		parts = append(parts, "null")
	}
	return strings.Join(parts, " | ")
}

func (typescript) field(g *generator, f field, owner string, _ map[string]bool) string {
	name := f.key
	if !identifier(name) {
		quoted, _ := json.Marshal(name) // a string always marshals
		name = string(quoted)
	}
	if f.optional {
		name += "?"
	}
	return "  " + name + ": " + g.ref(f.of, typeName(f.key, owner+"Field"))
}

func (typescript) object(name string, fields []string) string {
	return "export interface " + name + " {\n" + strings.Join(fields, "\n") + "\n}\n"
}

// identifier says whether a key can be written as a property name without quotes.
func identifier(s string) bool {
	for i, r := range s {
		if r != '_' && r != '$' && !unicode.IsLetter(r) && (i == 0 || !unicode.IsDigit(r)) {
			return false
		}
	}
	return s != ""
}

type golang struct{}

func (golang) scalar(kind string) string {
	switch kind {
	case "integer":
		return "int64"
	case "number":
		return "float64"
	case "boolean":
		return "bool"
	}
	return "string"
}
func (golang) unknown() string              { return "any" }
func (golang) anyObject() string            { return "map[string]any" }
func (golang) list(of string) string        { return "[]" + of }
func (golang) alias(name, of string) string { return "type " + name + " " + of + "\n" }

// nullable is a pointer for what cannot be nil by itself.
func (golang) nullable(of string) string {
	if of == "any" || strings.HasPrefix(of, "[]") || strings.HasPrefix(of, "map[") || strings.HasPrefix(of, "*") {
		return of
	}
	return "*" + of
}

func (golang) union(*generator, shape, string) string { return "any" }

// initialism says whether a word is written in capitals in a Go name.
func initialism(w string) bool {
	switch strings.ToLower(w) {
	case "api", "html", "http", "https", "id", "ip", "json", "sql", "tls", "ttl", "uri", "url", "uuid", "xml":
		return true
	}
	return false
}

func goName(key string) string {
	var b strings.Builder
	for _, w := range words(key) {
		if initialism(w) {
			b.WriteString(strings.ToUpper(w))
		} else {
			b.WriteString(capitalised(w))
		}
	}
	name := b.String()
	// An exported field starts with a capital letter, which a digit or a letter without case is not.
	if name == "" || !unicode.IsUpper([]rune(name)[0]) {
		return "Field" + name
	}
	return name
}

func (d golang) field(g *generator, f field, owner string, used map[string]bool) string {
	name := unused(goName(f.key), used)
	t := g.ref(f.of, typeName(f.key, owner+"Field"))
	if f.optional {
		t = d.nullable(t)
	}
	// A tag cannot spell a key with a comma, a quote, a backslash or a control character in it.
	if f.key == "" || strings.ContainsFunc(f.key, func(r rune) bool { return strings.ContainsRune("\",\\`", r) || !unicode.IsPrint(r) }) {
		return "\t" + name + " " + t + " `json:\"-\"` // the key " + strconv.Quote(f.key) + " cannot be written in a tag"
	}
	tag := f.key
	switch {
	case f.optional:
		tag += ",omitempty"
	case tag == "-":
		tag = "-,"
	}
	return "\t" + name + " " + t + " `json:\"" + tag + "\"`"
}

func (golang) object(name string, fields []string) string {
	return "type " + name + " struct {\n" + strings.Join(fields, "\n") + "\n}\n"
}

type kotlin struct{}

func (kotlin) scalar(kind string) string {
	switch kind {
	case "integer":
		return "Long"
	case "number":
		return "Double"
	case "boolean":
		return "Boolean"
	}
	return "String"
}
func (kotlin) unknown() string              { return "JsonElement" }
func (kotlin) anyObject() string            { return "Map<String, JsonElement>" }
func (kotlin) list(of string) string        { return "List<" + of + ">" }
func (kotlin) alias(name, of string) string { return "typealias " + name + " = " + of + "\n" }

func (kotlin) nullable(of string) string {
	if strings.HasSuffix(of, "?") {
		return of
	}
	return of + "?"
}

func (d kotlin) union(_ *generator, t shape, _ string) string {
	if t.nullable {
		return d.nullable(d.unknown())
	}
	return d.unknown()
}

// kotlinKeyword says whether a name has to be written in backticks.
func kotlinKeyword(name string) bool {
	switch name {
	case "as", "break", "class", "continue", "do", "else", "false", "for", "fun", "if", "in", "interface", "is", "null",
		"object", "package", "return", "super", "this", "throw", "true", "try", "typealias", "typeof", "val", "var",
		"when", "while":
		return true
	}
	return false
}

// kotlinString quotes s; a $ in a Kotlin string would start a template.
func kotlinString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\' || r == '$':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			b.WriteString(`\u` + strconv.FormatInt(0x10000+int64(r), 16)[1:])
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func (d kotlin) field(g *generator, f field, owner string, used map[string]bool) string {
	name := typeName(f.key, "Field")
	r := []rune(name)
	r[0] = unicode.ToLower(r[0])
	name = string(r)
	// A key that is already a fine property name keeps it.
	if identifier(f.key) && !strings.ContainsAny(f.key, "$_") {
		name = f.key
	}
	name = unused(name, used)
	t := g.ref(f.of, typeName(f.key, owner+"Field"))
	line := "    "
	if name != f.key {
		line += "@SerialName(" + kotlinString(f.key) + ") "
	}
	if kotlinKeyword(name) {
		name = "`" + name + "`"
	}
	if f.optional {
		return line + "val " + name + ": " + d.nullable(t) + " = null,"
	}
	return line + "val " + name + ": " + t + ","
}

func (kotlin) object(name string, fields []string) string {
	return "@Serializable\ndata class " + name + "(\n" + strings.Join(fields, "\n") + "\n)\n"
}
