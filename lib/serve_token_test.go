// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"testing"
)

// Before: a replaced token kept working until `flowi serve` was restarted.
func TestServe_Given_the_default_token_is_replaced_When_the_old_one_calls_a_running_server_Then_it_is_refused(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	old, err := w.Auth().NewTriggerToken()
	if err != nil {
		t.Fatal(err)
	}
	s := serveOnFreePorts(t, w)
	url := "http://" + s.TriggerAddr() + "/flows/no-such-flow/run"
	before, _, _ := call(t, "POST", url, old, "")

	if _, err := w.Auth().NewTriggerToken(); err != nil {
		t.Fatal(err)
	}
	after, _, _ := call(t, "POST", url, old, "")

	if before != 404 || after != 401 {
		t.Fatalf("before %d, after %d", before, after)
	}
}

func TestServe_Given_a_named_token_When_it_calls_Then_the_call_is_recorded_and_disabling_stops_it(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	secret, _, err := w.Auth().NewScopedTriggerToken("ci", nil, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := serveOnFreePorts(t, w)
	url := "http://" + s.TriggerAddr() + "/flows/shared/login/run?wait=20s"
	ran, _, _ := call(t, "POST", url, secret, `{"env":"local","inputs":{"email":"ada@example.com"}}`)

	if err := w.Auth().SetTriggerTokenDisabled("ci", true); err != nil {
		t.Fatal(err)
	}
	refused, _, _ := call(t, "POST", url, secret, "")
	calls, err := w.Auth().TriggerCalls()
	list, listErr := w.Auth().TriggerTokens()

	if ran != 200 || refused != 401 || err != nil || listErr != nil {
		t.Fatalf("ran %d, refused %d, %v %v", ran, refused, err, listErr)
	}
	if len(calls) != 2 || calls[0].Refused == "" || calls[1].Token != "ci" || calls[1].Flow != "shared/login" || calls[1].RunID == "" {
		t.Fatalf("calls %+v", calls)
	}
	if len(list) != 1 || !list[0].Disabled {
		t.Fatalf("tokens %+v", list)
	}
}
