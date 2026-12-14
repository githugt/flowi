// SPDX-License-Identifier: Apache-2.0

package template

import "testing"

func benchScope() Scope {
	return Scope{Values: map[string]any{
		"env":   map[string]any{"base_url": "http://api.example.test"},
		"item":  map[string]any{"id": 7, "email": "ada@example.test"},
		"nodes": map[string]any{"call": map[string]any{"status": 200, "id": 42}},
	}, Cache: NewCache()}
}

// BenchmarkParseEval is what every step of a flow does for each field it renders: parse the text, then evaluate it.
func BenchmarkParseEval(b *testing.B) {
	s := benchScope()
	b.ReportAllocs()
	for range b.N {
		t, err := s.Cache.Parse("{{env.base_url}}/users/{{item.id}}?mail={{item.email}}&call={{nodes.call.id ?? 0}}")
		if err != nil {
			b.Fatal(err)
		}
		if _, err := t.Eval(s); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCheck is an assert or a when: a bare expression compiled and run each time it is reached.
func BenchmarkCheck(b *testing.B) {
	s := benchScope()
	b.ReportAllocs()
	for range b.N {
		if ok, _, err := Check(`nodes.call.status == 200 && item.id > 3`, s); err != nil || !ok {
			b.Fatal(ok, err)
		}
	}
}

// BenchmarkEvalOnly is the same evaluation of a template that was parsed once.
func BenchmarkEvalOnly(b *testing.B) {
	s := benchScope()
	t, err := Parse("{{env.base_url}}/users/{{item.id}}?mail={{item.email}}&call={{nodes.call.id ?? 0}}")
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for range b.N {
		if _, err := t.Eval(s); err != nil {
			b.Fatal(err)
		}
	}
}
