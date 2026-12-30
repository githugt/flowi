// SPDX-License-Identifier: Apache-2.0

package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
)

// sealedVault writes one entry and returns the options that open it.
func sealedVault(t *testing.T) Options {
	t.Helper()
	o := options(t, newFakeKeys())
	if err := New(o).Set(testEntry(), "pw-1234567"); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestVault_Given_a_file_that_is_not_a_vault_When_read_or_written_Then_it_fails_and_the_file_is_untouched(t *testing.T) {
	cases := map[string][]byte{
		"not json":      []byte("this is not a vault"),
		"empty file":    {},
		"truncated":     []byte(`{"version":1,"key_source":"keychain","nonce":"AAAA`),
		"wrong version": []byte(`{"version":99,"key_source":"keychain","nonce":"AAAA","data":"AAAA"}`),
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			o := options(t, newFakeKeys())
			if err := os.WriteFile(o.File, content, 0o600); err != nil {
				t.Fatal(err)
			}

			_, _, getErr := New(o).Get(testEntry(), "staging")
			setErr := New(o).Set(testEntry(), "pw-1234567")

			if getErr == nil || setErr == nil {
				t.Fatalf("get: %v, set: %v: a vault that cannot be read must say so", getErr, setErr)
			}
			after, _ := os.ReadFile(o.File)
			if !bytes.Equal(after, content) {
				t.Fatalf("a failed Set rewrote the file: %q", after)
			}
		})
	}
}

func TestVault_Given_a_tampered_ciphertext_Then_it_is_locked_and_a_Set_does_not_overwrite_what_is_there(t *testing.T) {
	o := sealedVault(t)
	raw, _ := os.ReadFile(o.File)
	var env envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env.Data[len(env.Data)-1] ^= 0xff
	tampered, _ := json.Marshal(env)
	if err := os.WriteFile(o.File, tampered, 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, getErr := New(o).Get(testEntry(), "staging")
	setErr := New(o).Set(testEntry(), "other-1234567")

	var locked *LockedError
	if !errors.As(getErr, &locked) || !errors.As(setErr, &locked) {
		t.Fatalf("get: %v, set: %v: want a LockedError", getErr, setErr)
	}
	after, _ := os.ReadFile(o.File)
	if !bytes.Equal(after, tampered) {
		t.Fatal("a failed Set rewrote a vault it could not open")
	}
	if bytes.Contains(after, []byte("pw-1234567")) || bytes.Contains(after, []byte("other-1234567")) {
		t.Fatal("a secret in the clear in the vault file")
	}
}

func TestVault_Given_several_goroutines_set_secrets_Then_every_one_is_kept(t *testing.T) {
	o := options(t, newFakeKeys())
	v := New(o)
	const n = 12
	var wg sync.WaitGroup
	errs := make(chan error, n)

	for i := range n {
		wg.Go(func() {
			e := Entry{Collection: "01JA0000000000000000000001", Environment: "01JA0000000000000000000002", Name: fmt.Sprintf("secret%d", i)}
			errs <- v.Set(e, fmt.Sprintf("value-%d", i))
		})
	}
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	names, err := New(o).Names("01JA0000000000000000000001")
	if err != nil || len(names) != n {
		t.Fatalf("%d of %d secrets survived: %v", len(names), n, err)
	}
	for i := range n {
		e := Entry{Collection: "01JA0000000000000000000001", Environment: "01JA0000000000000000000002", Name: fmt.Sprintf("secret%d", i)}
		if got, ok, err := New(o).Get(e, "staging"); err != nil || !ok || got != fmt.Sprintf("value-%d", i) {
			t.Fatalf("secret%d: %q %v %v", i, got, ok, err)
		}
	}
}
