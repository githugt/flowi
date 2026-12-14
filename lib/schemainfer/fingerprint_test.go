// SPDX-License-Identifier: Apache-2.0

package schemainfer

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestFingerprint_should_ignore_values_and_key_order_but_not_shape(t *testing.T) {
	base := map[string]any{"id": json.Number("1"), "name": "a", "tags": []any{"x", "y"}, "at": "2026-01-02T15:04:05Z"}
	same := map[string]any{"at": "2027-05-06T01:02:03Z", "tags": []any{"q"}, "name": "other", "id": json.Number("99")}
	cases := map[string]map[string]any{
		"a key more":          {"id": json.Number("1"), "name": "a", "tags": []any{"x"}, "at": "2026-01-02T15:04:05Z", "extra": true},
		"a key fewer":         {"id": json.Number("1"), "name": "a", "tags": []any{"x"}},
		"a number is a float": {"id": json.Number("1.5"), "name": "a", "tags": []any{"x"}, "at": "2026-01-02T15:04:05Z"},
		"a date is plain":     {"id": json.Number("1"), "name": "a", "tags": []any{"x"}, "at": "yesterday"},
		"a list holds a map":  {"id": json.Number("1"), "name": "a", "tags": []any{map[string]any{}}, "at": "2026-01-02T15:04:05Z"},
		"null for a string":   {"id": json.Number("1"), "name": nil, "tags": []any{"x"}, "at": "2026-01-02T15:04:05Z"},
	}

	if Fingerprint(base) != Fingerprint(same) {
		t.Error("the same shape with other values must have the same fingerprint")
	}
	for name, other := range cases {
		if Fingerprint(base) == Fingerprint(other) {
			t.Errorf("%s: a different shape must not have the same fingerprint", name)
		}
	}
}

func TestFingerprint_should_agree_with_Infer_on_what_is_the_same(t *testing.T) {
	// If two samples have the same fingerprint, Infer must give them the same schema: that is what lets a send skip
	// learning.
	rows := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = map[string]any{"id": json.Number(fmt.Sprint(i)), "mail": fmt.Sprintf("u%d@example.test", i)}
		}
		return out
	}
	a, b := map[string]any{"items": rows(5)}, map[string]any{"items": rows(50)}

	if Fingerprint(a) != Fingerprint(b) {
		t.Fatal("lists of the same row shape must match whatever their length")
	}
	sa, _ := json.Marshal(Infer(a))
	sb, _ := json.Marshal(Infer(b))
	if string(sa) != string(sb) {
		t.Fatalf("same fingerprint, different schemas:\n%s\n%s", sa, sb)
	}
}

func TestFingerprint_should_allocate_next_to_nothing_for_a_big_body(t *testing.T) {
	items := make([]any, 1500)
	for i := range items {
		items[i] = map[string]any{"id": json.Number("1"), "note": "x", "total": json.Number("2")}
	}
	body := map[string]any{"items": items}

	allocs := testing.AllocsPerRun(20, func() { Fingerprint(body) })

	if allocs > 10 {
		t.Fatalf("%.0f allocations for a body of 1500 rows", allocs)
	}
}
