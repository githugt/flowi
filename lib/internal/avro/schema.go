// SPDX-License-Identifier: Apache-2.0

// Package avro is the small part of Apache Avro that Kafka messages need: it reads a schema, writes a JSON value in
// Avro's binary encoding and reads the binary back as a JSON value. It has no schema resolution (reader and writer
// schema are the same one) and no object container files: a Kafka message carries one datum and the id of the schema.
package avro

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type kind int

const (
	kNull kind = iota + 1
	kBoolean
	kInt
	kLong
	kFloat
	kDouble
	kBytes
	kString
	kRecord
	kEnum
	kArray
	kMap
	kUnion
	kFixed
)

// primitiveKind is the kind a primitive type name stands for.
func primitiveKind(name string) (kind, bool) {
	switch name {
	case "null":
		return kNull, true
	case "boolean":
		return kBoolean, true
	case "int":
		return kInt, true
	case "long":
		return kLong, true
	case "float":
		return kFloat, true
	case "double":
		return kDouble, true
	case "bytes":
		return kBytes, true
	case "string":
		return kString, true
	}
	return 0, false
}

// node is one type of a schema.
type node struct {
	kind     kind
	name     string // full name of a record, enum or fixed
	fields   []field
	symbols  []string
	items    *node // array
	values   *node // map
	branches []*node
	size     int // fixed
}

type field struct {
	name       string
	typ        *node
	hasDefault bool
	def        any
}

// Schema is a parsed Avro schema.
type Schema struct{ root *node }

// maxDepth bounds how deep a schema or a datum may nest, so a hostile one cannot exhaust the stack.
const maxDepth = 64

// Parse reads a schema in its JSON form.
func Parse(text string) (*Schema, error) { return ParseWith(text) }

// ParseWith reads a schema that uses the named types of other schemas (a Schema Registry reference): each of
// deps is read first, in order, and its named types are then known to text.
func ParseWith(text string, deps ...string) (*Schema, error) {
	p := &parser{names: map[string]*node{}}
	for _, d := range deps {
		if _, err := p.read(d); err != nil {
			return nil, fmt.Errorf("reading a referenced Avro schema: %w", err)
		}
	}
	root, err := p.read(text)
	if err != nil {
		return nil, fmt.Errorf("reading the Avro schema: %w", err)
	}
	return &Schema{root: root}, nil
}

func (p *parser) read(text string) (*node, error) {
	var raw any
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	return p.parse(raw, "", 0)
}

type parser struct{ names map[string]*node }

func (p *parser) parse(raw any, ns string, depth int) (*node, error) {
	if depth > maxDepth {
		return nil, errors.New("the schema nests too deeply")
	}
	switch t := raw.(type) {
	case string:
		return p.named(t, ns)
	case []any:
		return p.union(t, ns, depth)
	case map[string]any:
		return p.object(t, ns, depth)
	}
	return nil, fmt.Errorf("a type is a name, a list (a union) or an object, not %T", raw)
}

func (p *parser) named(name, ns string) (*node, error) {
	if k, ok := primitiveKind(name); ok {
		return &node{kind: k}, nil
	}
	if !strings.Contains(name, ".") && ns != "" {
		if n, ok := p.names[ns+"."+name]; ok {
			return n, nil
		}
	}
	if n, ok := p.names[name]; ok {
		return n, nil
	}
	return nil, fmt.Errorf("the type %q is not defined", name)
}

func (p *parser) union(list []any, ns string, depth int) (*node, error) {
	u := &node{kind: kUnion}
	for _, b := range list {
		n, err := p.parse(b, ns, depth+1)
		if err != nil {
			return nil, err
		}
		if n.kind == kUnion {
			return nil, errors.New("a union cannot hold a union")
		}
		u.branches = append(u.branches, n)
	}
	if len(u.branches) == 0 {
		return nil, errors.New("a union needs at least one type")
	}
	return u, nil
}

func (p *parser) object(m map[string]any, ns string, depth int) (*node, error) {
	typ, _ := m["type"].(string)
	if typ == "" {
		// {"type": {...}} and {"type": [...]} wrap another type.
		if inner, ok := m["type"]; ok {
			return p.parse(inner, ns, depth+1)
		}
		return nil, errors.New("an object type needs a \"type\"")
	}
	switch typ {
	case "record", "error":
		return p.record(m, ns, depth)
	case "enum":
		return p.enum(m, ns)
	case "fixed":
		return p.fixed(m, ns)
	case "array":
		items, err := p.parse(m["items"], ns, depth+1)
		if err != nil {
			return nil, fmt.Errorf("array items: %w", err)
		}
		return &node{kind: kArray, items: items}, nil
	case "map":
		values, err := p.parse(m["values"], ns, depth+1)
		if err != nil {
			return nil, fmt.Errorf("map values: %w", err)
		}
		return &node{kind: kMap, values: values}, nil
	}
	return p.named(typ, ns) // {"type": "string", "logicalType": ...}: the logical type is the base type here
}

// fullName is the name of a named type with its namespace.
func fullName(m map[string]any, ns string) (full, space string, err error) {
	name, _ := m["name"].(string)
	if name == "" {
		return "", ns, errors.New("a named type needs a \"name\"")
	}
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name, name[:i], nil
	}
	if own, ok := m["namespace"].(string); ok {
		ns = own
	}
	if ns != "" {
		return ns + "." + name, ns, nil
	}
	return name, ns, nil
}

func (p *parser) declare(full string, n *node) error {
	if _, dup := p.names[full]; dup {
		return fmt.Errorf("the name %q is defined twice", full)
	}
	n.name = full
	p.names[full] = n
	return nil
}

func (p *parser) record(m map[string]any, ns string, depth int) (*node, error) {
	full, space, err := fullName(m, ns)
	if err != nil {
		return nil, err
	}
	rec := &node{kind: kRecord}
	if err := p.declare(full, rec); err != nil {
		return nil, err
	}
	list, _ := m["fields"].([]any)
	for _, f := range list {
		fm, ok := f.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("record %s: a field is an object", full)
		}
		fname, _ := fm["name"].(string)
		ft, err := p.parse(fm["type"], space, depth+1)
		if fname == "" || err != nil {
			return nil, fmt.Errorf("record %s field %q: %w", full, fname, fieldErr(fname, err))
		}
		def, has := fm["default"]
		rec.fields = append(rec.fields, field{name: fname, typ: ft, hasDefault: has, def: def})
	}
	return rec, nil
}

func fieldErr(name string, err error) error {
	if name == "" {
		return errors.New("a field needs a name")
	}
	return err
}

func (p *parser) enum(m map[string]any, ns string) (*node, error) {
	full, _, err := fullName(m, ns)
	if err != nil {
		return nil, err
	}
	e := &node{kind: kEnum}
	if err := p.declare(full, e); err != nil {
		return nil, err
	}
	syms, _ := m["symbols"].([]any)
	for _, s := range syms {
		str, ok := s.(string)
		if !ok {
			return nil, fmt.Errorf("enum %s: a symbol is a string", full)
		}
		e.symbols = append(e.symbols, str)
	}
	if len(e.symbols) == 0 {
		return nil, fmt.Errorf("enum %s has no symbols", full)
	}
	return e, nil
}

func (p *parser) fixed(m map[string]any, ns string) (*node, error) {
	full, _, err := fullName(m, ns)
	if err != nil {
		return nil, err
	}
	n, _ := m["size"].(json.Number)
	size, convErr := n.Int64()
	if convErr != nil || size < 0 || size > 1<<20 {
		return nil, fmt.Errorf("fixed %s needs a size", full)
	}
	f := &node{kind: kFixed, size: int(size)}
	if err := p.declare(full, f); err != nil {
		return nil, err
	}
	return f, nil
}
