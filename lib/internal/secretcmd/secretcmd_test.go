// SPDX-License-Identifier: Apache-2.0

package secretcmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseProviders_should_read_name_timeout_and_quoted_words(t *testing.T) {
	got, err := ParseProviders([]string{"op=op read", `vault@30s=vault kv get "-field=my key"`, "plain=tool {ref} --raw"})

	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Provider{
		"op":    {Name: "op", Argv: []string{"op", "read"}, Timeout: DefaultTimeout},
		"vault": {Name: "vault", Argv: []string{"vault", "kv", "get", "-field=my key"}, Timeout: 30 * time.Second},
		"plain": {Name: "plain", Argv: []string{"tool", "{ref}", "--raw"}, Timeout: DefaultTimeout},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestParseProviders_should_refuse_bad_entries(t *testing.T) {
	for _, e := range []string{"no equals", "=op read", "op=", "bad name=x", "op@soon=x", "op@0s=x", "op@1h=x", `op=a "b`} {
		if _, err := ParseProviders([]string{e}); err == nil {
			t.Errorf("%q was accepted", e)
		}
	}
	if _, err := ParseProviders([]string{"a=x", "a=y"}); err == nil {
		t.Error("a name defined twice was accepted")
	}
}

func TestResolver_Given_a_command_Then_the_reference_is_one_argument_and_the_answer_is_cached(t *testing.T) {
	var calls atomic.Int32
	var argv []string
	run := func(_ context.Context, a []string) ([]byte, error) {
		calls.Add(1)
		argv = a
		return []byte("s3cret-value\r\n"), nil
	}
	r := NewResolver([]string{"op=op read"}, run)
	ref := "op://vault/it em; rm -rf /"

	first, err1 := r.Resolve("op", ref)
	second, err2 := r.Resolve("op", ref)

	if err1 != nil || err2 != nil || first != "s3cret-value" || second != first {
		t.Fatalf("got %q %q, %v %v", first, second, err1, err2)
	}
	if calls.Load() != 1 {
		t.Errorf("the command ran %d times", calls.Load())
	}
	if want := []string{"op", "read", ref}; !reflect.DeepEqual(argv, want) {
		t.Errorf("argv %q: the reference must be one word, last", argv)
	}
}

func TestResolver_should_place_the_reference_at_the_placeholder(t *testing.T) {
	var argv []string
	r := NewResolver([]string{"p=tool get {ref} --raw"}, func(_ context.Context, a []string) ([]byte, error) { argv = a; return []byte("v"), nil })

	_, err := r.Resolve("p", "x/y")

	if err != nil || !reflect.DeepEqual(argv, []string{"tool", "get", "x/y", "--raw"}) {
		t.Errorf("argv %q err %v", argv, err)
	}
}

func TestResolver_Given_failures_Then_each_kind_is_told_apart(t *testing.T) {
	cases := []struct {
		name     string
		entries  []string
		provider string
		ref      string
		run      Runner
		kind     Kind
		contains string
	}{
		{"unknown", []string{"op=op"}, "vault", "x", nil, KindUnknown, "not defined"},
		{"bad definition", []string{"nonsense"}, "op", "x", nil, KindFailed, "secrets.providers"},
		{"exit", []string{"op=op"}, "op", "x", func(context.Context, []string) ([]byte, error) { return nil, &ExitError{Code: 3, Stderr: "no session"} }, KindFailed, "status 3: no session"},
		{"empty", []string{"op=op"}, "op", "x", func(context.Context, []string) ([]byte, error) { return []byte("\n"), nil }, KindFailed, "printed nothing"},
		{"option-like ref", []string{"op=op"}, "op", "--help", nil, KindFailed, `may not start with "-"`},
		{"empty ref", []string{"op=op"}, "op", "", nil, KindFailed, "empty"},
		{"timeout", []string{"op@5ms=op"}, "op", "x", func(ctx context.Context, _ []string) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }, KindTimeout, "did not answer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := tc.run
			if run == nil {
				run = func(context.Context, []string) ([]byte, error) { t.Fatal("the command must not run"); return nil, nil }
			}

			_, err := NewResolver(tc.entries, run).Resolve(tc.provider, tc.ref)

			var pe *Error
			if !errors.As(err, &pe) || pe.Kind != tc.kind || !strings.Contains(err.Error(), tc.contains) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// writeFake writes a shell script that stands in for a secret tool.
func writeFake(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake command is a shell script")
	}
	path := filepath.Join(t.TempDir(), "fake-tool")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil { //nolint:gosec // a test script must be executable
		t.Fatal(err)
	}
	return path
}

func TestExecRunner_Given_a_real_fake_command_Then_output_exit_and_timeout_are_reported(t *testing.T) {
	tool := writeFake(t, `case "$1" in
  ok) printf 'value-from-%s\n' "$2" ;;
  fail) echo "denied by policy" >&2; exit 7 ;;
  slow) sleep 30 ;;
esac`)
	r := NewResolver([]string{"fake=" + tool + " ok", "bad=" + tool + " fail", "slow@100ms=" + tool + " slow"}, nil)

	value, err := r.Resolve("fake", "item; echo hacked")
	_, failErr := r.Resolve("bad", "x")
	_, slowErr := r.Resolve("slow", "x")

	if err != nil || value != "value-from-item; echo hacked" {
		t.Errorf("value %q err %v: the reference must reach the program as plain text", value, err)
	}
	if failErr == nil || !strings.Contains(failErr.Error(), "status 7: denied by policy") {
		t.Errorf("fail: %v", failErr)
	}
	var pe *Error
	if !errors.As(slowErr, &pe) || pe.Kind != KindTimeout {
		t.Errorf("slow: %v", slowErr)
	}
}

func TestExecRunner_Given_a_missing_program_Then_it_fails_clearly(t *testing.T) {
	_, err := NewResolver([]string{"x=definitely-not-installed-flowi"}, nil).Resolve("x", "r")

	if err == nil || !strings.Contains(err.Error(), "definitely-not-installed-flowi") {
		t.Errorf("got %v", err)
	}
}
