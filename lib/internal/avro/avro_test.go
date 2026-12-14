// SPDX-License-Identifier: Apache-2.0

package avro

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const orderSchema = `{
  "type": "record", "name": "Order", "namespace": "shop",
  "fields": [
    {"name": "id", "type": "long"},
    {"name": "qty", "type": "int"},
    {"name": "price", "type": "double"},
    {"name": "ratio", "type": "float"},
    {"name": "paid", "type": "boolean"},
    {"name": "note", "type": ["null", "string"], "default": null},
    {"name": "status", "type": {"type": "enum", "name": "Status", "symbols": ["NEW", "SHIPPED"]}},
    {"name": "tags", "type": {"type": "array", "items": "string"}},
    {"name": "attrs", "type": {"type": "map", "values": "int"}},
    {"name": "blob", "type": "bytes"},
    {"name": "key", "type": {"type": "fixed", "name": "Key", "size": 2}},
    {"name": "either", "type": ["int", "string"]},
    {"name": "parent", "type": ["null", "shop.Order"], "default": null},
    {"name": "country", "type": "string", "default": "NL"}
  ]
}`

func parseJSON(t *testing.T, text string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSchema_should_round_trip_every_kind_of_type(t *testing.T) {
	s, err := Parse(orderSchema)
	if err != nil {
		t.Fatal(err)
	}
	in := parseJSON(t, `{"id": 9007199254740, "qty": -3, "price": 12.5, "ratio": 0.25, "paid": true, "note": "hi",
	  "status": "SHIPPED", "tags": ["a","b"], "attrs": {"x": 1, "y": 2}, "blob": "AQID", "key": "AAE=",
	  "either": {"string": "s"}, "parent": {"id": 1, "qty": 1, "price": 1, "ratio": 1, "paid": false,
	  "status": "NEW", "tags": [], "attrs": {}, "blob": "", "key": "AAE=", "either": 5}}`)

	data, err := s.Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Decode(data)
	if err != nil {
		t.Fatal(err)
	}

	m := out.(map[string]any)
	if m["id"] != int64(9007199254740) || m["qty"] != int64(-3) || m["note"] != "hi" || m["status"] != "SHIPPED" {
		t.Fatalf("scalars: %v", m)
	}
	if !reflect.DeepEqual(m["tags"], []any{"a", "b"}) || !reflect.DeepEqual(m["attrs"], map[string]any{"x": int64(1), "y": int64(2)}) {
		t.Fatalf("collections: %v", m)
	}
	if !reflect.DeepEqual(m["either"], map[string]any{"string": "s"}) || m["blob"] != "AQID" || m["key"] != "AAE=" || m["country"] != "NL" {
		t.Fatalf("union, bytes, default: %v", m)
	}
	parent := m["parent"].(map[string]any)
	if parent["either"].(map[string]any)["int"] != int64(5) || parent["note"] != nil {
		t.Fatalf("nested: %v", parent)
	}
}

func TestEncode_should_match_the_avro_specification_bytes(t *testing.T) {
	// Examples from the Avro specification: the long 27 is 0x36, the string "foo" is 0x06 'f' 'o' 'o'.
	long, _ := Parse(`"long"`)
	str, _ := Parse(`"string"`)

	l, _ := long.Encode(json.Number("27"))
	s, _ := str.Encode("foo")

	if !bytes.Equal(l, []byte{0x36}) || !bytes.Equal(s, []byte{0x06, 'f', 'o', 'o'}) {
		t.Fatalf("got % x and % x", l, s)
	}
}

func TestEncode_should_say_where_the_value_does_not_fit(t *testing.T) {
	s, _ := Parse(orderSchema)
	cases := map[string]string{
		`{"id": "x"}`:                  "$.id: must be a whole number",
		`{"nope": 1}`:                  `has no field "nope"`,
		`{"qty": 1}`:                   `field "id" is missing`,
		`{"id": 1, "qty": 9999999999}`: "does not fit an int",
	}

	for in, want := range cases {
		_, err := s.Encode(parseJSON(t, in))

		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got %v, want %q", in, err, want)
		}
	}
}

func TestParse_should_reject_a_schema_that_is_not_one(t *testing.T) {
	for _, in := range []string{`{`, `"nope"`, `{"type":"record","name":"R","fields":[{"name":"a","type":"zzz"}]}`, `{"type":"enum","name":"E","symbols":[]}`, `[["null"]]`} {
		if _, err := Parse(in); err == nil {
			t.Errorf("%s: no error", in)
		}
	}
}

func TestDecode_should_refuse_truncated_and_trailing_data(t *testing.T) {
	s, _ := Parse(`{"type":"record","name":"R","fields":[{"name":"a","type":"string"}]}`)

	_, short := s.Decode([]byte{0x0a, 'a'})
	_, extra := s.Decode([]byte{0x02, 'a', 'b'})

	if short == nil || extra == nil {
		t.Fatalf("got %v and %v", short, extra)
	}
}

func FuzzDecode(f *testing.F) {
	s, _ := Parse(orderSchema)
	f.Add([]byte{0x02, 0x04, 0x06})
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = s.Decode(data) })
}
