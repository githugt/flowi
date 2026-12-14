// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/vault"
)

func TestMaskShared_should_share_what_holds_no_secret_and_copy_only_the_way_to_one(t *testing.T) {
	// Before: maskValue copied the whole body for every send, secret or not.
	secret := "s3cr3t-fake-value"
	m := vault.NewMasker(secret)
	clean := map[string]any{"list": []any{1.0, "plain"}, "n": 2.0}
	dirty := []any{"x", map[string]any{"token": "Bearer " + secret}}
	body := map[string]any{"clean": clean, "dirty": dirty, "other": []any{"a"}}

	out, changed := maskShared(body, m)

	got := out.(map[string]any)
	if !changed || reflect.ValueOf(got).Pointer() == reflect.ValueOf(body).Pointer() {
		t.Fatalf("a secret was found, so the top map must be a copy: changed %v", changed)
	}
	if reflect.ValueOf(got["clean"]).Pointer() != reflect.ValueOf(clean).Pointer() {
		t.Error("a branch without a secret should be shared, not copied")
	}
	if text, _ := json.Marshal(got); bytes.Contains(text, []byte(secret)) || !bytes.Contains(text, []byte(vault.Mask)) {
		t.Errorf("secret not masked: %s", text)
	}
	if text, _ := json.Marshal(body); !bytes.Contains(text, []byte(secret)) {
		t.Errorf("the original must keep its value: %s", text)
	}
}

func TestMaskShared_should_return_the_value_itself_when_nothing_is_masked(t *testing.T) {
	body := map[string]any{"a": []any{"x", map[string]any{"b": "y"}}}

	out, changed := maskShared(body, vault.NewMasker("never-in-the-body"))

	if changed || reflect.ValueOf(out).Pointer() != reflect.ValueOf(body).Pointer() {
		t.Fatalf("nothing to mask, so nothing to copy: changed %v", changed)
	}
}

func TestMaskShared_should_mask_a_key_that_is_a_secret(t *testing.T) {
	secret := "key-fake-secret"
	body := map[string]any{secret: "v", "keep": "w"}

	out, _ := maskShared(body, vault.NewMasker(secret))

	got := out.(map[string]any)
	if _, leaked := got[secret]; leaked || got["keep"] != "w" || len(got) != 2 {
		t.Fatalf("got %v", got)
	}
	if _, still := body[secret]; !still {
		t.Fatal("the original lost its key")
	}
}

func TestSaveRecord_should_write_the_same_text_MarshalIndent_did(t *testing.T) {
	// Before: MarshalIndent then append('\n'); the encoder with an indent must give byte for byte the same file.
	secret := "tok-fake-value"
	m := vault.NewMasker(secret)
	rec := &Record{Status: 200, Body: Body{ContentType: "application/json", JSON: map[string]any{"a": []any{1.0, "<b>&"}, "t": secret}}}
	dir := t.TempDir()

	files, err := saveRecord(rec, dir, "per-status", m)

	if err != nil || len(files) != 2 {
		t.Fatalf("files %v err %v", files, err)
	}
	want, _ := json.MarshalIndent(rec.Masked(m), "", "  ")
	want = append(want, '\n')
	for _, f := range files {
		got, err := os.ReadFile(f)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s differs:\n%s\nwant:\n%s", filepath.Base(f), got, want)
		}
	}
}

func TestSaveRecord_should_not_mix_up_records_saved_one_after_another(t *testing.T) {
	// The encode buffer is reused; a shorter record after a longer one must not keep the longer one's tail.
	dir := t.TempDir()
	long := &Record{Status: 200, Body: Body{JSON: map[string]any{"text": string(bytes.Repeat([]byte("x"), 5000))}}}
	short := &Record{Status: 201, Body: Body{JSON: map[string]any{"text": "y"}}}

	if _, err := saveRecord(long, dir, "last", vault.Masker{}); err != nil {
		t.Fatal(err)
	}
	files, err := saveRecord(short, dir, "last", vault.Masker{})

	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(files[0])
	var back Record
	if err := json.Unmarshal(got, &back); err != nil || back.Status != 201 {
		t.Fatalf("file is not the short record: %v %s", err, got)
	}
}

func TestScopeValue_should_keep_integers_as_int_and_other_numbers_as_float(t *testing.T) {
	cases := map[string]any{
		"7": 7, "-3": -3, "0": 0, "19.5": 19.5, "1e3": 1000.0, "2.50E+1": 25.0,
		"99999999999999999999": 1e20, // beyond int64: a float, as before
	}

	for in, want := range cases {
		if got := scopeValue(json.Number(in)); got != want {
			t.Errorf("%s: got %v (%T), want %v (%T)", in, got, got, want, want)
		}
	}
}

func TestScopeValue_should_not_allocate_an_error_for_a_fractional_number(t *testing.T) {
	// Before: every fractional number made Int64 fail, which allocated an error that was thrown away.
	n := json.Number("19.5")

	allocs := testing.AllocsPerRun(100, func() { scopeValue(n) })

	if allocs > 1 { // the float64 boxed in the result
		t.Fatalf("%.0f allocations for one fractional number", allocs)
	}
}

func lazyJSONBody(t *testing.T, text string) Body {
	t.Helper()
	h := http.Header{"Content-Type": {"application/json"}}
	return responseBody(&httpx.Response{Header: h, Body: []byte(text), Size: int64(len(text))})
}

func TestBodyScoped_should_convert_a_body_once_and_per_body(t *testing.T) {
	// Before: a process-wide one-entry memo held the last converted body for 20 seconds, and each step of a send
	// that missed it copied the whole tree.
	first := lazyJSONBody(t, `{"n":7,"list":[1.5]}`)
	second := lazyJSONBody(t, `{"n":8}`)

	a, b, c, d := first.Scoped(), first.Scoped(), second.Scoped(), first.Scoped()

	if reflect.ValueOf(a).Pointer() != reflect.ValueOf(b).Pointer() || reflect.ValueOf(a).Pointer() != reflect.ValueOf(d).Pointer() {
		t.Error("one body was converted more than once")
	}
	if c.(map[string]any)["n"] != 8 || a.(map[string]any)["n"] != 7 {
		t.Errorf("wrong values: %v %v", a, c)
	}
}

func TestBodyScoped_should_be_safe_to_read_from_many_goroutines(t *testing.T) {
	bodies := []Body{lazyJSONBody(t, `{"n":1}`), lazyJSONBody(t, `{"n":2}`), lazyJSONBody(t, `{"n":3}`)}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for range 200 {
				want := g%3 + 1
				if got := bodies[g%3].Scoped().(map[string]any)["n"]; got != want {
					t.Errorf("got %v, want %v", got, want)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestBodyMasked_should_mask_an_unread_body_when_it_is_first_read(t *testing.T) {
	// Before: Masked parsed and walked every JSON body, though most are never read again.
	b := lazyJSONBody(t, `{"token":"s3cret","n":1}`)

	m := b.masked(vault.NewMasker("s3cret"))

	if m.JSON != nil {
		t.Error("the masked copy was parsed before anyone read it")
	}
	if got := m.Parsed().(map[string]any)["token"]; got == "s3cret" {
		t.Errorf("secret not masked: %v", got)
	}
	if b.Parsed().(map[string]any)["token"] != "s3cret" {
		t.Error("masking changed the original")
	}
}
