// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func newPasted(t *testing.T, b *vmtest.Backend, env string) *vm.Pasted {
	t.Helper()
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.SelectEnv(env)
	return vm.NewPasted(b, w, ws)
}

func loginWithPassword() model.RequestVersion {
	return model.RequestVersion{Method: "POST", URL: "http://x/login", Body: model.Body{JSON: `{"password":"{{secret.password}}"}`}}
}

func pastedPassword() []importers.Held { return []importers.Held{{Name: "password", Value: "fake-pw"}} }

// Before: a pasted password was written as "(redacted)" and sent as the password.
func TestPasted_Given_a_pasted_password_When_kept_Then_it_is_offered_and_a_send_asks_about_it(t *testing.T) {
	p := newPasted(t, sampleBackend(), "demo")
	var got model.RequestVersion

	p.Keep(pastedPassword(), loginWithPassword(), func(v model.RequestVersion) { got = v })

	want := []string{"password"}
	if !slices.Equal(p.Offer(got), want) || !slices.Equal(p.Unasked(got), want) || got.Body.JSON != loginWithPassword().Body.JSON {
		t.Errorf("offer %q unasked %q body %s", p.Offer(got), p.Unasked(got), got.Body.JSON)
	}
	p.NotNow(want)
	if len(p.Offer(got)) != 0 || !slices.Equal(p.Unasked(got), want) {
		t.Errorf("after Not now: offer %q unasked %q", p.Offer(got), p.Unasked(got))
	}
	p.SendAnyway(want)
	if len(p.Unasked(got)) != 0 {
		t.Errorf("after Send without saving a send still asks: %q", p.Unasked(got))
	}
}

func TestPasted_Given_a_different_password_already_saved_When_kept_Then_the_saved_one_is_not_replaced(t *testing.T) {
	b := sampleBackend()
	b.SecretList = []flowi.SecretInfo{{Environment: "demo", Name: "password", Set: true}}
	p := newPasted(t, b, "demo")
	var got model.RequestVersion

	p.Keep(pastedPassword(), loginWithPassword(), func(v model.RequestVersion) { got = v })

	if got.Body.JSON != `{"password":"{{secret.password_2}}"}` || p.Saved("password_2") != "password" {
		t.Fatalf("body %s saved %q", got.Body.JSON, p.Saved("password_2"))
	}
	back := p.UseSaved("password_2", got)
	if back.Body.JSON != loginWithPassword().Body.JSON || len(p.Held(back)) != 0 {
		t.Errorf("using the saved one: body %s held %q", back.Body.JSON, p.Held(back))
	}
}

func TestPasted_Given_a_value_held_for_one_environment_When_another_is_selected_Then_it_is_not_offered(t *testing.T) {
	b := sampleBackend()
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	ws.SelectEnv("demo")
	p := vm.NewPasted(b, w, ws)
	p.Keep(pastedPassword(), loginWithPassword(), func(model.RequestVersion) {})

	ws.SelectEnv("staging")

	if got := p.Held(loginWithPassword()); len(got) != 0 {
		t.Errorf("held in staging: %q", got)
	}
}

func TestPasted_Given_no_environment_When_saved_under_a_name_Then_it_is_made_and_selected(t *testing.T) {
	b := sampleBackend()
	w := vmtest.SyncWorker()
	ws := vm.NewWorkspace(b, w)
	p := vm.NewPasted(b, w, ws)
	p.Keep(pastedPassword(), loginWithPassword(), func(model.RequestVersion) {})
	var saved string
	var failed error

	p.Save([]string{"password"}, "local", func(env string, err error) { saved, failed = env, err })

	if failed != nil || saved != "local" || ws.SelectedEnv() != "local" || len(p.Held(loginWithPassword())) != 0 {
		t.Errorf("saved %q err %v selected %q", saved, failed, ws.SelectedEnv())
	}
	if !slices.ContainsFunc(b.SecretList, func(s flowi.SecretInfo) bool { return s.Environment == "local" && s.Name == "password" && s.Set }) {
		t.Errorf("secrets %+v", b.SecretList)
	}
}
