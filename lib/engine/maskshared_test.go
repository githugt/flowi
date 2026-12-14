// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"testing/synctest"
	"time"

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

func TestScopeBody_should_convert_one_tree_once_and_another_tree_again(t *testing.T) {
	// Before: the send and each of its checks, extractions and reads copied the whole body for itself.
	first := map[string]any{"n": json.Number("7"), "list": []any{json.Number("1.5")}}
	second := map[string]any{"n": json.Number("8")}

	a := scopeBody(first)
	b := scopeBody(first)
	c := scopeBody(second)
	d := scopeBody(first)

	if reflect.ValueOf(a).Pointer() != reflect.ValueOf(b).Pointer() {
		t.Error("the same tree twice in a row was converted twice")
	}
	if c.(map[string]any)["n"] != 8 || a.(map[string]any)["n"] != 7 || d.(map[string]any)["n"] != 7 {
		t.Errorf("wrong values: %v %v %v", a, c, d)
	}
	if !reflect.DeepEqual(a, scopeValue(first)) {
		t.Errorf("the memo differs from a fresh conversion: %v", a)
	}
}

func TestScopeBody_should_not_mix_up_two_lists_of_different_length(t *testing.T) {
	backing := []any{json.Number("1"), json.Number("2"), json.Number("3")}

	long := scopeBody(backing).([]any)
	short := scopeBody(backing[:2]).([]any)

	if len(long) != 3 || len(short) != 2 {
		t.Fatalf("lengths %d and %d", len(long), len(short))
	}
}

func TestScopeBody_should_be_safe_to_read_from_many_goroutines(t *testing.T) {
	trees := []map[string]any{{"n": json.Number("1")}, {"n": json.Number("2")}, {"n": json.Number("3")}}
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Go(func() {
			for range 200 {
				want := g%3 + 1
				if got := scopeBody(trees[g%3]).(map[string]any)["n"]; got != want {
					t.Errorf("got %v, want %v", got, want)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestScopeBody_should_let_go_of_the_last_body_after_a_while(t *testing.T) {
	// Before: the last converted body (and its source) was held until the process ended.
	synctest.Test(t, func(t *testing.T) {
		tree := map[string]any{"n": json.Number("7")}
		scopeBody(tree)
		lastScoped.mu.Lock()
		held := lastScoped.src != nil
		lastScoped.mu.Unlock()

		time.Sleep(scopedMemoTTL + time.Second)

		lastScoped.mu.Lock()
		defer lastScoped.mu.Unlock()
		if !held || lastScoped.src != nil || lastScoped.out != nil {
			t.Fatalf("held after the send %v, still held after the wait %v", held, lastScoped.src != nil)
		}
	})
}

func TestScopeBody_Given_a_newer_body_Then_the_older_timer_does_not_drop_it(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		scopeBody(map[string]any{"n": json.Number("1")})
		time.Sleep(scopedMemoTTL / 2)
		scopeBody(map[string]any{"n": json.Number("2")})

		time.Sleep(scopedMemoTTL/2 + time.Second) // the first timer has fired, the second has not

		lastScoped.mu.Lock()
		defer lastScoped.mu.Unlock()
		if lastScoped.src == nil {
			t.Fatal("a newer entry was dropped by the timer of an older one")
		}
	})
}
