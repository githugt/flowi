// SPDX-License-Identifier: Apache-2.0

package trigger_test

import (
	"crypto/sha256"
	"testing"

	"github.com/githugt/flowi/lib/serve/runs"
	"github.com/githugt/flowi/lib/serve/tokens"
	"github.com/githugt/flowi/lib/serve/trigger"
)

// Before: the only way to stop one caller was to remove its token, or to replace the one token every caller shared.
func TestTrigger_Given_two_tokens_When_one_is_disabled_Then_only_the_other_starts_runs(t *testing.T) {
	r, store, _ := scopedRig(t, false)
	_, ci, _ := store.New("ci", tokens.Scopes{}, 0)
	_, deploy, _ := store.New("deploy", tokens.Scopes{}, 0)
	if err := store.SetDisabled("ci", true); err != nil {
		t.Fatal(err)
	}

	off := r.do("POST", "/flows/a/run", ``, bearer(ci)...)
	on := r.do("POST", "/flows/a/run", ``, bearer(deploy)...)
	if err := store.SetDisabled("ci", false); err != nil {
		t.Fatal(err)
	}
	again := r.do("POST", "/flows/a/run", ``, bearer(ci)...)

	if off.status != 401 || on.status != 202 || again.status != 202 {
		t.Fatalf("disabled %d %s, other %d, enabled again %d", off.status, off.body, on.status, again.status)
	}
}

func TestTrigger_Given_the_single_token_is_blocked_Then_a_running_server_refuses_it(t *testing.T) {
	r, store, _ := scopedRig(t, true)
	before := r.do("POST", "/flows/a/run", ``)

	if err := store.SetBlocked(sha256.Sum256([]byte(token)), true); err != nil {
		t.Fatal(err)
	}
	after := r.do("POST", "/flows/a/run", ``)

	if before.status != 202 || after.status != 401 {
		t.Fatalf("before %d, after %d %s", before.status, after.status, after.body)
	}
}

// Who called is kept by the token's name, also when the call was refused.
func TestTrigger_Given_calls_Then_each_is_recorded_under_the_tokens_name(t *testing.T) {
	var got []tokens.Call
	var store *tokens.Store
	r := newRig(t, func(to *trigger.Options, ro *runs.Options) {
		ro.Max = 10
		store = tokens.Open(t.TempDir()+"/tokens.json", nil)
		to.Tokens, to.Token = store, ""
		to.Called = func(c tokens.Call) { got = append(got, c) }
	})
	_, ci, _ := store.New("ci", tokens.Scopes{Flows: []string{"smoke/*"}}, 0)

	r.do("POST", "/flows/smoke/login/run", ``, bearer(ci)...)
	r.do("POST", "/flows/admin/run", ``, bearer(ci)...)
	r.do("POST", "/flows/smoke/login/run", ``, bearer("flwt_00000000_nobody")...)
	if err := store.SetDisabled("ci", true); err != nil {
		t.Fatal(err)
	}
	r.do("POST", "/notebooks/first-login/run", ``, bearer(ci)...)

	if len(got) != 3 {
		t.Fatalf("calls %+v", got)
	}
	if got[0].Token != "ci" || got[0].Flow != "smoke/login" || got[0].RunID == "" || got[0].Refused != "" {
		t.Errorf("started %+v", got[0])
	}
	if got[1].Flow != "admin" || got[1].Refused == "" || got[1].RunID != "" {
		t.Errorf("out of scope %+v", got[1])
	}
	if got[2].Notebook != "first-login" || got[2].Refused != "this token is disabled" {
		t.Errorf("disabled %+v", got[2])
	}
}
