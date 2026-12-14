// SPDX-License-Identifier: Apache-2.0

package avro

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Encode writes v, a JSON value as encoding/json reads it (numbers may be json.Number), in Avro's binary encoding.
//
// The JSON follows the schema: a record is an object (a missing field takes its default, and a missing nullable field
// is null), an enum its symbol, bytes and fixed a base64 string, a map an object. A union holds the plain value
// ("x", or null for a nullable field); when several of its branches could take a value, write it as the Avro JSON
// form, {"branch name": value}.
func (s *Schema) Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := encode(&buf, s.root, v, "$", 0); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encode(w *bytes.Buffer, n *node, v any, path string, depth int) error {
	if depth > maxDepth {
		return fmt.Errorf("%s: the value nests too deeply", path)
	}
	var err error
	switch n.kind {
	case kNull:
		if v != nil {
			err = errors.New("must be null")
		}
	case kBoolean:
		err = encodeBool(w, v)
	case kInt, kLong:
		err = encodeInt(w, n.kind, v)
	case kFloat, kDouble:
		err = encodeFloat(w, n.kind, v)
	case kString:
		err = encodeString(w, v)
	case kBytes, kFixed:
		err = encodeBytes(w, n, v)
	case kEnum:
		err = encodeEnum(w, n, v)
	case kRecord:
		return encodeRecord(w, n, v, path, depth)
	case kArray:
		return encodeArray(w, n, v, path, depth)
	case kMap:
		return encodeMap(w, n, v, path, depth)
	case kUnion:
		return encodeUnion(w, n, v, path, depth)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func putLong(w *bytes.Buffer, n int64) { w.Write(binary.AppendVarint(nil, n)) }

func encodeBool(w *bytes.Buffer, v any) error {
	b, ok := v.(bool)
	if !ok {
		return fmt.Errorf("must be true or false, got %s", describe(v))
	}
	if b {
		w.WriteByte(1)
	} else {
		w.WriteByte(0)
	}
	return nil
}

// toInt64 reads a whole number from any numeric form a JSON value has.
func toInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n, true
		}
		f, err := t.Float64()
		return int64(f), err == nil && f == math.Trunc(f) && math.Abs(f) < 1<<53
	case float64:
		return int64(t), t == math.Trunc(t) && math.Abs(t) < 1<<53
	case int:
		return int64(t), true
	case int64:
		return t, true
	case int32:
		return int64(t), true
	}
	return 0, false
}

func toFloat64(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case float64:
		return t, true
	case float32:
		return float64(t), true
	}
	n, ok := toInt64(v)
	return float64(n), ok
}

func encodeInt(w *bytes.Buffer, k kind, v any) error {
	n, ok := toInt64(v)
	if !ok {
		return fmt.Errorf("must be a whole number, got %s", describe(v))
	}
	if k == kInt && (n < math.MinInt32 || n > math.MaxInt32) {
		return fmt.Errorf("%d does not fit an int (use long)", n)
	}
	putLong(w, n)
	return nil
}

func encodeFloat(w *bytes.Buffer, k kind, v any) error {
	f, ok := toFloat64(v)
	if !ok {
		return fmt.Errorf("must be a number, got %s", describe(v))
	}
	if k == kFloat {
		w.Write(binary.LittleEndian.AppendUint32(nil, math.Float32bits(float32(f))))
	} else {
		w.Write(binary.LittleEndian.AppendUint64(nil, math.Float64bits(f)))
	}
	return nil
}

func encodeString(w *bytes.Buffer, v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("must be a string, got %s", describe(v))
	}
	putLong(w, int64(len(s)))
	w.WriteString(s)
	return nil
}

func encodeBytes(w *bytes.Buffer, n *node, v any) error {
	s, ok := v.(string)
	if !ok {
		return fmt.Errorf("must be a base64 string, got %s", describe(v))
	}
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return fmt.Errorf("must be a base64 string: %w", err)
	}
	if n.kind == kFixed {
		if len(b) != n.size {
			return fmt.Errorf("must be %d bytes, got %d", n.size, len(b))
		}
	} else {
		putLong(w, int64(len(b)))
	}
	w.Write(b)
	return nil
}

func encodeEnum(w *bytes.Buffer, n *node, v any) error {
	s, _ := v.(string)
	i := slices.Index(n.symbols, s)
	if i < 0 {
		return fmt.Errorf("must be one of %s, got %s", strings.Join(n.symbols, ", "), describe(v))
	}
	putLong(w, int64(i))
	return nil
}

func encodeRecord(w *bytes.Buffer, n *node, v any, path string, depth int) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: must be an object (record %s), got %s", path, n.name, describe(v))
	}
	for key := range obj {
		if !slices.ContainsFunc(n.fields, func(f field) bool { return f.name == key }) {
			return fmt.Errorf("%s: record %s has no field %q", path, n.name, key)
		}
	}
	for _, f := range n.fields {
		val, present := obj[f.name]
		if !present {
			var err error
			if val, err = missingValue(f); err != nil {
				return fmt.Errorf("%s: %w", path, err)
			}
		}
		if err := encode(w, f.typ, val, path+"."+f.name, depth+1); err != nil {
			return err
		}
	}
	return nil
}

// missingValue is what a field the JSON leaves out takes: its default, or null when its type allows it.
func missingValue(f field) (any, error) {
	if f.hasDefault {
		return f.def, nil // a union's default is the value of its first branch, written plain
	}
	if f.typ.kind == kNull || f.typ.kind == kUnion && slices.ContainsFunc(f.typ.branches, func(b *node) bool { return b.kind == kNull }) {
		return nil, nil
	}
	return nil, fmt.Errorf("field %q is missing and has no default", f.name)
}

func encodeArray(w *bytes.Buffer, n *node, v any, path string, depth int) error {
	list, ok := v.([]any)
	if !ok {
		return fmt.Errorf("%s: must be a list, got %s", path, describe(v))
	}
	if len(list) > 0 {
		putLong(w, int64(len(list)))
		for i, e := range list {
			if err := encode(w, n.items, e, path+"["+strconv.Itoa(i)+"]", depth+1); err != nil {
				return err
			}
		}
	}
	putLong(w, 0)
	return nil
}

func encodeMap(w *bytes.Buffer, n *node, v any, path string, depth int) error {
	obj, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("%s: must be an object, got %s", path, describe(v))
	}
	if len(obj) > 0 {
		putLong(w, int64(len(obj)))
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		slices.Sort(keys) // a stable encoding: the same JSON gives the same bytes
		for _, k := range keys {
			putLong(w, int64(len(k)))
			w.WriteString(k)
			if err := encode(w, n.values, obj[k], path+"."+k, depth+1); err != nil {
				return err
			}
		}
	}
	putLong(w, 0)
	return nil
}

func encodeUnion(w *bytes.Buffer, n *node, v any, path string, depth int) error {
	if i, inner, ok := taggedBranch(n, v); ok {
		return encodeBranch(w, n, i, inner, path, depth)
	}
	var errs []string
	for i, b := range n.branches {
		var trial bytes.Buffer
		if err := encode(&trial, b, v, path, depth+1); err != nil {
			errs = append(errs, branchName(b)+": "+err.Error())
			continue
		}
		putLong(w, int64(i))
		w.Write(trial.Bytes())
		return nil
	}
	return fmt.Errorf("%s: %s fits no branch of the union (%s)", path, describe(v), strings.Join(errs, "; "))
}

func encodeBranch(w *bytes.Buffer, n *node, i int, v any, path string, depth int) error {
	var trial bytes.Buffer
	if err := encode(&trial, n.branches[i], v, path, depth+1); err != nil {
		return err
	}
	putLong(w, int64(i))
	w.Write(trial.Bytes())
	return nil
}

// taggedBranch recognises {"branch name": value}, the Avro JSON form of a union value, when it names a branch.
// A record whose only field has the name of a branch is read as the record when that branch exists too: the
// tagged form wins only when no plain branch is a record or map that could be the value itself.
func taggedBranch(n *node, v any) (int, any, bool) {
	obj, ok := v.(map[string]any)
	if !ok || len(obj) != 1 {
		return 0, nil, false
	}
	for key, inner := range obj {
		for i, b := range n.branches {
			if branchName(b) == key {
				return i, inner, true
			}
		}
	}
	return 0, nil, false
}

// branchName is how Avro JSON names a branch: the type name, or the full name of a named type.
func branchName(n *node) string {
	switch n.kind {
	case kNull:
		return "null"
	case kBoolean:
		return "boolean"
	case kInt:
		return "int"
	case kLong:
		return "long"
	case kFloat:
		return "float"
	case kDouble:
		return "double"
	case kBytes:
		return "bytes"
	case kString:
		return "string"
	case kArray:
		return "array"
	case kMap:
		return "map"
	}
	return n.name
}

func describe(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case string:
		return "a string"
	case bool:
		return "a boolean"
	case map[string]any:
		return "an object"
	case []any:
		return "a list"
	case json.Number, float64, int, int64:
		return "a number"
	default:
		return fmt.Sprintf("%T", t)
	}
}

// Decode reads one datum in Avro's binary encoding and returns it as a JSON value: nil, bool, int64, float64,
// string, []any or map[string]any. A union with one branch besides null is the plain value (or nil); other unions
// are {"branch name": value}. bytes and fixed are base64 strings.
func (s *Schema) Decode(data []byte) (any, error) {
	r := bytes.NewReader(data)
	v, err := decode(r, s.root, 0)
	if err != nil {
		return nil, fmt.Errorf("reading Avro data: %w", err)
	}
	if r.Len() > 0 {
		return nil, fmt.Errorf("reading Avro data: %d bytes left over (is this the schema of the message?)", r.Len())
	}
	return v, nil
}

func readLong(r *bytes.Reader) (int64, error) {
	n, err := binary.ReadVarint(r)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return 0, io.ErrUnexpectedEOF
		}
		return 0, err
	}
	return n, nil
}

func readBytes(r *bytes.Reader, n int64) ([]byte, error) {
	if n < 0 || n > int64(r.Len()) {
		return nil, io.ErrUnexpectedEOF
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func decode(r *bytes.Reader, n *node, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("the data nests too deeply")
	}
	switch n.kind {
	case kNull:
		return nil, nil
	case kBoolean:
		b, err := r.ReadByte()
		return b != 0, wrapEOF(err)
	case kInt, kLong, kEnum:
		return decodeInt(r, n)
	case kFloat:
		b, err := readBytes(r, 4)
		if err != nil {
			return nil, err
		}
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b))), nil
	case kDouble:
		b, err := readBytes(r, 8)
		if err != nil {
			return nil, err
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(b)), nil
	case kString, kBytes:
		return decodeText(r, n)
	case kFixed:
		b, err := readBytes(r, int64(n.size))
		if err != nil {
			return nil, err
		}
		return base64.StdEncoding.EncodeToString(b), nil
	case kRecord:
		return decodeRecord(r, n, depth)
	case kArray:
		return decodeArray(r, n, depth)
	case kMap:
		return decodeMap(r, n, depth)
	}
	return decodeUnion(r, n, depth)
}

func wrapEOF(err error) error {
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}

func decodeInt(r *bytes.Reader, n *node) (any, error) {
	v, err := readLong(r)
	if err != nil {
		return nil, err
	}
	if n.kind == kEnum {
		if v < 0 || v >= int64(len(n.symbols)) {
			return nil, fmt.Errorf("enum %s has no symbol %d", n.name, v)
		}
		return n.symbols[v], nil
	}
	return v, nil
}

func decodeText(r *bytes.Reader, n *node) (any, error) {
	size, err := readLong(r)
	if err != nil {
		return nil, err
	}
	b, err := readBytes(r, size)
	if err != nil {
		return nil, wrapEOF(err)
	}
	if n.kind == kBytes {
		return base64.StdEncoding.EncodeToString(b), nil
	}
	return string(b), nil
}

func decodeRecord(r *bytes.Reader, n *node, depth int) (any, error) {
	out := make(map[string]any, len(n.fields))
	for _, f := range n.fields {
		v, err := decode(r, f.typ, depth+1)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.name, err)
		}
		out[f.name] = v
	}
	return out, nil
}

// blockCount reads the count that starts an array or map block; a negative count is followed by the block's size in
// bytes, which a reader that decodes the items does not need.
func blockCount(r *bytes.Reader) (int64, error) {
	c, err := readLong(r)
	if err != nil {
		return 0, err
	}
	if c < 0 {
		c = -c
		if _, err := readLong(r); err != nil {
			return 0, err
		}
	}
	return c, nil
}

func decodeArray(r *bytes.Reader, n *node, depth int) (any, error) {
	out := []any{}
	for {
		c, err := blockCount(r)
		if err != nil {
			return nil, err
		}
		if c == 0 {
			return out, nil
		}
		if c > int64(r.Len()) {
			return nil, io.ErrUnexpectedEOF // every item takes at least a byte, bar null
		}
		for range c {
			v, err := decode(r, n.items, depth+1)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
	}
}

func decodeMap(r *bytes.Reader, n *node, depth int) (any, error) {
	out := map[string]any{}
	for {
		c, err := blockCount(r)
		if err != nil {
			return nil, err
		}
		if c == 0 {
			return out, nil
		}
		if c > int64(r.Len()) {
			return nil, io.ErrUnexpectedEOF
		}
		for range c {
			k, err := decodeText(r, &node{kind: kString})
			if err != nil {
				return nil, err
			}
			v, err := decode(r, n.values, depth+1)
			if err != nil {
				return nil, err
			}
			out[k.(string)] = v //nolint:forcetypeassert // decodeText of a string node returns a string
		}
	}
}

func decodeUnion(r *bytes.Reader, n *node, depth int) (any, error) {
	i, err := readLong(r)
	if err != nil {
		return nil, err
	}
	if i < 0 || i >= int64(len(n.branches)) {
		return nil, fmt.Errorf("union has no branch %d", i)
	}
	b := n.branches[i]
	v, err := decode(r, b, depth+1)
	if err != nil || b.kind == kNull {
		return v, err
	}
	nonNull := 0
	for _, o := range n.branches {
		if o.kind != kNull {
			nonNull++
		}
	}
	if nonNull == 1 {
		return v, nil
	}
	return map[string]any{branchName(b): v}, nil
}
