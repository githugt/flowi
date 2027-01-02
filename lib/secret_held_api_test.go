// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func sendLoginIn(t *testing.T, w *Workspace, env string) engine.SendResult {
	t.Helper()
	target, err := w.Requests().Find("auth/login", "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := w.Sending().Send(context.Background(), target, SendOptions{Env: env, With: map[string]string{"email": "a@example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	return drain(s)
}

func TestSecretsHold_Given_a_secret_with_no_stored_value_When_sent_Then_the_held_value_is_used_and_masked(t *testing.T) {
	// Before: a password pasted with a command was dropped, and the request could not be sent until it was typed again.
	w := demoWorkspace(t)
	if err := w.Secrets().Unset("local", "password"); err != nil {
		t.Fatal(err)
	}
	w.Secrets().Hold("local", "password", "demo")

	res := sendLoginIn(t, w, "local")

	if res.Status != engine.StatusPassed || res.Record.Request.Body == nil || strings.Contains(res.Record.Request.Body.Text, `"demo"`) {
		t.Fatalf("status %v diags %v body %+v", res.Status, res.Diags, res.Record.Request.Body)
	}
	if list, _ := w.Secrets().List(); list[0].Set || list[1].Set {
		t.Errorf("a held value was stored: %+v", list)
	}
}

func TestSecretsHold_Given_a_value_held_for_one_environment_When_another_sends_Then_it_is_not_used(t *testing.T) {
	w := demoWorkspace(t)
	w.Secrets().Hold("local", "password", "demo")

	res := sendLoginIn(t, w, "staging")

	if res.Status == engine.StatusPassed {
		t.Fatalf("staging sent with the local password: %+v", res)
	}
}

func TestSecretsSaveHeld_Given_a_held_value_When_saved_Then_it_is_stored_and_no_longer_held(t *testing.T) {
	w := demoWorkspace(t)
	w.Secrets().Hold("local", "password", "demo")

	err := w.Secrets().SaveHeld("local", "password", "local", "login_password")
	value, revealErr := w.Secrets().Reveal("local", "login_password")

	_, held := w.Secrets().HeldValue("local", "password")
	if err != nil || revealErr != nil || value != "demo" || held {
		t.Errorf("save %v reveal %v value %q held %v", err, revealErr, value, held)
	}
}
