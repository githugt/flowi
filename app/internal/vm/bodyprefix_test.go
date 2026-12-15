// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// oldJSONView is what the JSON view showed before: the whole text indented, then cut.
func oldJSONView(t *testing.T, text string) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(text), "", "  "); err != nil {
		t.Fatal(err)
	}
	cut, _, _ := vm.RenderBody(engine.Body{Text: out.String()}, vm.ViewText)
	return cut
}

func jsonViewOf(t *testing.T, text string) string {
	t.Helper()
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		t.Fatal(err)
	}
	got, _, ok := vm.RenderBody(engine.Body{Text: text, JSON: parsed}, vm.ViewJSON)
	if !ok {
		t.Fatal("no JSON view")
	}
	return got
}

// bigJSON is an array of n objects, about 100 bytes each.
func bigJSON(n int) string {
	var b strings.Builder
	b.WriteString("[")
	for i := range n {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"id":%d,"name":"item %d","tags":["a","b",{}],"empty":[],"text":"a \"quoted\" {brace} [x], y: z","ok":true,"n":null,"f":-1.5e3}`, i, i)
	}
	b.WriteString("]")
	return b.String()
}

// Before: the whole body was indented and then cut; the prefix indenter must show the same text and the same count of bytes left out.
func TestRenderBody_Given_json_text_When_indented_by_prefix_Then_it_equals_indenting_it_all(t *testing.T) {
	small := []string{
		`{}`, `[]`, `{"a":{}}`, `[[],[[]]]`, "{ \"a\" : [ 1 , 2 ,\n 3 ] ,\t\"b\" : { \"c\" : \"x\\\\\" } }",
		`"just a string"`, `12`, `{"k":"line\nbreak and é {not structure} [nor this], \"nor\" : this"}`,
	}
	for _, text := range small {
		if got, want := jsonViewOf(t, text), oldJSONView(t, text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}

	big := bigJSON(8000) // about 800 KB, well over what is shown
	got, want := jsonViewOf(t, big), oldJSONView(t, big)

	if got != want || !strings.Contains(got, "more bytes left out") {
		t.Fatalf("a big body differs: %d bytes against %d", len(got), len(want))
	}
}

func BenchmarkRenderBody_JSON_8MB(b *testing.B) {
	text := bigJSON(80000)
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		b.Fatal(err)
	}
	body := engine.Body{Text: text, JSON: parsed}
	b.ReportAllocs()
	for b.Loop() {
		vm.RenderBody(body, vm.ViewJSON)
	}
}

func BenchmarkRenderBody_JSON_8MB_old_way(b *testing.B) {
	text := bigJSON(80000)
	var parsed any
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		src := []byte(text)
		var out bytes.Buffer
		out.Grow(len(src) + len(src)/2)
		_ = json.Indent(&out, src, "", "  ")
		vm.RenderBody(engine.Body{Text: out.String()}, vm.ViewText)
	}
}

// Before: the hex view decoded all the base64 and then cut the bytes to HexBytes.
func TestBodyHex_Given_a_big_body_Then_it_shows_the_same_dump_as_decoding_it_all(t *testing.T) {
	raw := make([]byte, 5<<20)
	for i := range raw {
		raw[i] = byte(i * 7)
	}
	for _, size := range []int{0, 1, 2, 3, vm.HexBytes - 1, vm.HexBytes, vm.HexBytes + 1, vm.HexBytes + 2, vm.HexBytes + 3, len(raw)} {
		enc := base64.StdEncoding.EncodeToString(raw[:size])
		whole := vm.BodyHex(engine.Body{Base64: enc})
		cut := vm.BodyHex(engine.Body{Base64: base64.StdEncoding.EncodeToString(raw[:min(size, vm.HexBytes)])})
		if whole != cut {
			t.Fatalf("size %d: the dump differs from the dump of its first %d bytes", size, vm.HexBytes)
		}
	}
}

func BenchmarkBodyHex_5MB(b *testing.B) {
	enc := base64.StdEncoding.EncodeToString(make([]byte, 5<<20))
	body := engine.Body{Base64: enc}
	b.ReportAllocs()
	for b.Loop() {
		vm.BodyHex(body)
	}
}
