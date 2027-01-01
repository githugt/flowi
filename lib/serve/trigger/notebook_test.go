// SPDX-License-Identifier: Apache-2.0

package trigger_test

import (
	"testing"

	"github.com/githugt/flowi/lib/serve/tokens"
)

// Before: only a flow could be started over HTTP.
func TestTrigger_Given_a_notebook_path_When_posted_Then_that_notebook_is_started(t *testing.T) {
	r := newRig(t)

	got := r.do("POST", "/notebooks/guides/call-login/run?collection=shop", `{"env":"staging"}`)

	if got.status != 202 || len(r.started) != 1 {
		t.Fatalf("%d %s", got.status, got.body)
	}
	if s := r.started[0]; s.Notebook != "guides/call-login" || s.Flow != "" || s.Collection != "shop" || s.Env != "staging" {
		t.Fatalf("started %+v", s)
	}
	if got.json(t)["notebook"] != "guides/call-login" {
		t.Errorf("answer %s", got.body)
	}
}

func TestTrigger_Given_a_notebook_call_with_inputs_Then_it_is_refused(t *testing.T) {
	r := newRig(t)

	got := r.do("POST", "/notebooks/first-login/run", `{"inputs":{"a":"b"}}`)

	if got.status != 400 || len(r.started) != 0 {
		t.Fatalf("%d %s", got.status, got.body)
	}
}

// A block may name its own environment, which a token's limits could not be held to.
func TestTrigger_Given_a_limited_token_Then_it_may_not_start_a_notebook(t *testing.T) {
	r, store, _ := scopedRig(t, false)
	_, secret, err := store.New("ci", tokens.Scopes{Envs: []string{"staging"}}, 0)
	if err != nil {
		t.Fatal(err)
	}

	got := r.do("POST", "/notebooks/first-login/run", `{"env":"staging"}`, bearer(secret)...)

	if got.status != 403 || len(r.started) != 0 {
		t.Fatalf("%d %s", got.status, got.body)
	}
}
