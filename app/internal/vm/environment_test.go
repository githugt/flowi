// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func newEnvVM(t *testing.T) (*vm.Environment, *vmtest.Backend, *vm.Worker) {
	t.Helper()
	b := sampleBackend()
	b.SecretList = []flowi.SecretInfo{{Environment: "staging", Name: "password", Set: true}}
	w := vmtest.SyncWorker()
	env := vm.NewEnvironment(b, w, b.Cols[0].Environments, "/c/environments/staging.yaml")
	w.Wait()
	return env, b, w
}

func TestEnvVM_should_list_variables_with_secret_state(t *testing.T) {
	env, _, _ := newEnvVM(t)

	rows := env.Rows()

	if len(rows) != 2 || rows[0] != (vm.EnvVarRow{Name: "base_url", Value: "https://s"}) || !rows[1].Secret || !rows[1].SecretSet || rows[1].Value != "" {
		t.Fatalf("rows %+v", rows)
	}
}

func TestEnvVM_toggle_secret_moves_value_to_vault_and_never_into_the_file(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows = append(rows, vm.EnvVarRow{Name: "api_key", Value: "k-123", Secret: true})

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	saved := b.SavedEnvs[0]
	i := slices.IndexFunc(saved.Vars, func(v model.EnvVar) bool { return v.Name == "api_key" })
	if i < 0 || !saved.Vars[i].Secret || saved.Vars[i].Value != "" || !b.Called("SetSecret staging/api_key") {
		t.Fatalf("saved %+v calls %v", saved.Vars, b.CallLog())
	}
	if after := env.Rows(); slices.ContainsFunc(after, func(r vm.EnvVarRow) bool { return r.Value == "k-123" }) || env.Dirty() {
		t.Fatalf("value kept after save: %+v dirty %v", after, env.Dirty())
	}
}

func TestEnvVM_turning_a_secret_off_unsets_the_vault_value(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows[1].Secret, rows[1].Value = false, "plain-now"

	env.SetRows(rows)
	env.Save(false)
	env.Save(false) // the first Save asks to confirm that the stored value goes
	w.Wait()

	if !b.Called("DiscardSecret staging/password") || b.SavedEnvs[0].Vars[1].Value != "plain-now" {
		t.Fatalf("calls %v saved %+v", b.CallLog(), b.SavedEnvs)
	}
}

// UnsetSecret needs the variable to be declared secret, which it no longer is once the file is saved;
// Discard does not, so the value cannot be left behind in the vault.
func TestEnvVM_removing_a_secret_variable_discards_its_vault_value(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()

	env.SetRows(rows[:1])
	env.Save(false)
	env.Save(false) // the first Save asks to confirm that the stored value goes
	w.Wait()

	if !b.Called("DiscardSecret staging/password") || b.Called("UnsetSecret staging/password") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestEnvVM_save_keeps_existing_secret_when_no_new_value(t *testing.T) {
	env, b, w := newEnvVM(t)

	env.SetRows(env.Rows())
	env.Save(false)
	w.Wait()

	if b.Called("SetSecret staging/password") || b.Called("DiscardSecret staging/password") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestEnvVM_drop_confirm_asks_once_per_save(t *testing.T) {
	env, b, w := newEnvVM(t)
	b.SaveErr = diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{}, map[string]string{"file": "x"})}.Err()
	asked := 0
	env.OnDropConfirm(func() { asked++ })

	env.SetRows(env.Rows())
	env.Save(false)
	w.Wait()
	env.SetRows(env.Rows())
	env.DeclineDrop()

	if asked != 1 || env.NeedsDropConfirm() {
		t.Fatalf("asked %d pending %v", asked, env.NeedsDropConfirm())
	}
}

// Before: the worker read e.coll while a reload replaced it on the UI
// goroutine (go test -race reported it).
func TestEnvVM_reload_during_secret_load_is_race_free(t *testing.T) {
	b := sampleBackend()
	b.SecretsGate = make(chan struct{})
	w := vm.NewWorker(func(f func()) { f() }) // a real goroutine: the call blocks on the gate
	env := vm.NewEnvironment(b, w, b.Cols[0].Environments, "/c/environments/staging.yaml")

	env.Reloaded(b.Cols[0].Environments) // the UI goroutine, while Secrets is in flight
	close(b.SecretsGate)
	w.Wait()

	if env.Err() != "" {
		t.Fatalf("err %q", env.Err())
	}
}

func TestEnvVM_Given_save_fails_Then_edits_and_typed_secret_kept(t *testing.T) {
	env, b, w := newEnvVM(t)
	b.SaveErr = errors.New("disk full")
	rows := append(env.Rows(), vm.EnvVarRow{Name: "api_key", Value: "k-1", Secret: true})

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	if !env.Dirty() || env.Err() == "" || env.Rows()[2].Value != "k-1" {
		t.Fatalf("dirty %v err %q rows %+v", env.Dirty(), env.Err(), env.Rows())
	}
}

func TestEnvVM_Given_a_colour_is_chosen_When_saved_Then_the_file_carries_it(t *testing.T) {
	env, b, w := newEnvVM(t)

	env.SetColour("red")
	dirty := env.Dirty()
	env.Save(false)
	w.Wait()

	if !dirty || env.Colour() != "red" || b.SavedEnvs[0].Colour != "red" {
		t.Fatalf("dirty %v colour %q saved %+v", dirty, env.Colour(), b.SavedEnvs)
	}
}

func TestEnvVM_Given_protection_is_turned_on_When_saved_Then_the_file_carries_it(t *testing.T) {
	env, b, w := newEnvVM(t)

	// Before: nothing marked an environment as one that needs a second look before a write is sent.
	env.SetProtected(true)
	dirty := env.Dirty()
	env.Save(false)
	w.Wait()

	if !dirty || !env.Protected() || !b.SavedEnvs[0].Protected {
		t.Fatalf("dirty %v protected %v saved %+v", dirty, env.Protected(), b.SavedEnvs)
	}
}

func TestEnvVM_should_ignore_a_colour_outside_the_palette(t *testing.T) {
	env, _, _ := newEnvVM(t)

	env.SetColour("chartreuse")

	if env.Colour() != "" || env.Dirty() {
		t.Fatalf("colour %q dirty %v", env.Colour(), env.Dirty())
	}
}

func newExtendingEnvVM(t *testing.T) (*vm.Environment, *vmtest.Backend, *vm.Worker) {
	t.Helper()
	b := sampleBackend()
	w := vmtest.SyncWorker()
	envs := []model.Environment{
		{Meta: model.Meta{Name: "base"}, File: "/c/environments/base.yaml", Extends: "root"},
		{Meta: model.Meta{Name: "root"}, File: "/c/environments/root.yaml"},
		{Meta: model.Meta{Name: "staging"}, File: "/c/environments/staging.yaml", Extends: "base"},
		{Meta: model.Meta{Name: "other"}, File: "/c/environments/other.yaml"},
	}
	env := vm.NewEnvironment(b, w, envs, "/c/environments/base.yaml")
	w.Wait()
	return env, b, w
}

func TestEnvVM_Given_a_base_is_chosen_When_saved_Then_the_file_carries_it(t *testing.T) {
	env, b, w := newExtendingEnvVM(t)

	env.SetExtends("other")
	dirty := env.Dirty()
	env.Save(false)
	w.Wait()

	if !dirty || env.Extends() != "other" || b.SavedEnvs[0].Extends != "other" {
		t.Fatalf("dirty %v extends %q saved %+v", dirty, env.Extends(), b.SavedEnvs)
	}
}

func TestEnvVM_Bases_Then_it_leaves_out_itself_and_every_environment_that_extends_it(t *testing.T) {
	env, _, _ := newExtendingEnvVM(t)

	bases := env.Bases()

	// staging extends base, so offering it as base's own base would make a loop.
	want := []string{"other", "root"}
	if !slices.Equal(bases, want) {
		t.Fatalf("bases %v, want %v", bases, want)
	}
}

func TestEnvVM_should_ignore_a_base_that_does_not_exist(t *testing.T) {
	env, _, _ := newExtendingEnvVM(t)

	env.SetExtends("nope")

	if env.Extends() != "root" || env.Dirty() {
		t.Fatalf("extends %q dirty %v", env.Extends(), env.Dirty())
	}
}

func TestEnvVM_Given_a_typed_variable_When_saved_Then_the_file_keeps_its_kind(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows[0].Kind = model.VarNumber
	rows[0].Value = "8080"

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	if got := b.SavedEnvs[0].Vars[0]; got.Kind != model.VarNumber || got.Value != "8080" {
		t.Fatalf("saved %+v", got)
	}
}

func TestEnvVM_Given_a_value_that_does_not_fit_its_kind_When_saved_Then_nothing_is_written_and_the_variable_is_named(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows[0].Kind = model.VarNumber
	rows[0].Value = "five"

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	if len(b.SavedEnvs) != 0 || !strings.Contains(env.Err(), rows[0].Name) || !env.Dirty() {
		t.Fatalf("saved %d err %q dirty %v", len(b.SavedEnvs), env.Err(), env.Dirty())
	}
}

func TestEnvVM_Given_a_file_with_typed_variables_When_loaded_Then_rows_carry_the_kind(t *testing.T) {
	b := sampleBackend()
	w := vmtest.SyncWorker()
	envs := []model.Environment{{Meta: model.Meta{Name: "typed"}, File: "/c/environments/typed.yaml", Vars: []model.EnvVar{{Name: "count", Value: "5", Kind: model.VarNumber}}}}

	env := vm.NewEnvironment(b, w, envs, "/c/environments/typed.yaml")
	w.Wait()

	if rows := env.Rows(); len(rows) != 1 || rows[0].Kind != model.VarNumber {
		t.Fatalf("rows %+v", rows)
	}
}

func TestEnvVM_Given_a_renamed_secret_When_saved_Then_the_stored_value_is_kept_until_the_user_confirms(t *testing.T) {
	// Before: Save removed the vault value of the old name at once and stored nothing under the new name.
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows[1].Name = "passphrase"

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	if b.Called("DiscardSecret staging/password") || len(b.SavedEnvs) != 0 {
		t.Fatalf("the first Save went on: calls %v", b.CallLog())
	}
	if !strings.Contains(env.Err(), "password") || !env.Dirty() {
		t.Fatalf("err %q dirty %v", env.Err(), env.Dirty())
	}
	env.Save(false)
	w.Wait()
	if !b.Called("DiscardSecret staging/password") {
		t.Fatalf("the confirmed Save did not go on: %v", b.CallLog())
	}
}

func TestEnvVM_Given_a_confirmation_When_the_rows_change_Then_it_is_asked_again(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	env.SetRows(rows[:1])
	env.Save(false)

	env.SetRows(rows[:1]) // an edit after the question
	env.Save(false)
	w.Wait()

	if b.Called("DiscardSecret staging/password") {
		t.Fatalf("a changed edit was confirmed by the old answer: %v", b.CallLog())
	}
}

func TestEnvVM_Given_bad_variable_names_When_saved_Then_nothing_is_written_and_the_row_is_named(t *testing.T) {
	// Before: blank, invalid and repeated names were written as they were.
	cases := []struct {
		name string
		rows func(base []vm.EnvVarRow) []vm.EnvVarRow
		want string
	}{
		{"blank", func(b []vm.EnvVarRow) []vm.EnvVarRow { return append(b, vm.EnvVarRow{}) }, "row 3 has no name"},
		{"invalid", func(b []vm.EnvVarRow) []vm.EnvVarRow { return append(b, vm.EnvVarRow{Name: "1st", Value: "x"}) }, `row 3: "1st" is not a variable name`},
		{"repeated", func(b []vm.EnvVarRow) []vm.EnvVarRow { return append(b, vm.EnvVarRow{Name: "base_url", Value: "x"}) }, `row 3: "base_url" is already used by row 1`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env, b, w := newEnvVM(t)

			env.SetRows(c.rows(env.Rows()))
			env.Save(false)
			w.Wait()

			if len(b.SavedEnvs) != 0 || !strings.Contains(env.Err(), c.want) {
				t.Fatalf("saved %d, err %q, want %q", len(b.SavedEnvs), env.Err(), c.want)
			}
		})
	}
}

// Before: an editor with unsaved edits saved the group it had loaded, so a move made on the Manage environments screen
// in the meantime was undone by the next Save.
func TestEnvVM_Given_the_group_changed_while_edits_are_open_When_saved_Then_the_new_group_is_kept(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows()
	rows[0].Value = "https://edited"
	env.SetRows(rows)
	moved := slices.Clone(b.Cols[0].Environments)
	for i := range moved {
		if moved[i].File == "/c/environments/staging.yaml" {
			moved[i].Groups = []string{"checkout"}
		}
	}

	env.Reloaded(moved) // the workspace reloaded; the edits stay, the editor is flagged
	env.Save(false)
	w.Wait()

	if got := b.SavedEnvs[0].Groups; !slices.Equal(got, []string{"checkout"}) {
		t.Fatalf("saved groups %q, want the one the file has now", got)
	}
}

// Before: the editor had no way to reorder variables, so nothing showed that the order of the rows is the order
// of the file. A secret's row moves with the others and stays a secret.
func TestEnvVM_Given_the_rows_were_reordered_When_saved_Then_the_file_keeps_that_order(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := env.Rows() // base_url, then the secret password
	rows = append(rows, vm.EnvVarRow{Name: "region", Value: "eu"})

	env.SetRows([]vm.EnvVarRow{rows[2], rows[1], rows[0]})
	env.Save(false)
	w.Wait()

	var got []string
	for _, v := range b.SavedEnvs[0].Vars {
		got = append(got, v.Name)
	}
	if !slices.Equal(got, []string{"region", "password", "base_url"}) {
		t.Fatalf("saved order %v", got)
	}
	if v := b.SavedEnvs[0].Vars[1]; !v.Secret || v.Value != "" {
		t.Fatalf("the secret lost its flag or leaked its value: %+v", v)
	}
}

// Before: a secret could only be kept in the vault; the editor had no way to name a provider and a reference.
func TestEnvVM_Given_a_secret_with_a_provider_When_saved_Then_the_file_names_it_and_nothing_goes_to_the_vault(t *testing.T) {
	env, b, w := newEnvVM(t)
	rows := append(env.Rows(), vm.EnvVarRow{Name: "api_key", Value: "typed-by-mistake", Secret: true, Provider: "op", Ref: " op://Shared/pay/key "})

	env.SetRows(rows)
	env.Save(false)
	w.Wait()

	saved := b.SavedEnvs[0]
	i := slices.IndexFunc(saved.Vars, func(v model.EnvVar) bool { return v.Name == "api_key" })
	if i < 0 || saved.Vars[i].Provider != "op" || saved.Vars[i].Ref != "op://Shared/pay/key" || saved.Vars[i].Value != "" || b.Called("SetSecret staging/api_key") {
		t.Fatalf("saved %+v calls %v", saved.Vars, b.CallLog())
	}
}

func TestEnvVM_Given_a_provider_without_a_reference_or_a_plain_variable_When_saved_Then_it_is_refused(t *testing.T) {
	cases := map[string]vm.EnvVarRow{
		"no reference": {Name: "k", Secret: true, Provider: "op"},
		"no provider":  {Name: "k", Secret: true, Ref: "op://x"},
		"not a secret": {Name: "k", Provider: "op", Ref: "op://x"},
		"option":       {Name: "k", Secret: true, Provider: "op", Ref: "--help"},
	}
	for name, row := range cases {
		env, b, w := newEnvVM(t)

		env.SetRows(append(env.Rows(), row))
		env.Save(false)
		w.Wait()

		if env.Err() == "" || len(b.SavedEnvs) != 0 {
			t.Errorf("%s: err %q saved %d", name, env.Err(), len(b.SavedEnvs))
		}
	}
}

func TestSecretProviderNames_Given_the_personal_setting_When_listed_Then_only_names_come_back(t *testing.T) {
	b := &vmtest.Backend{Values: map[string]any{"secrets.providers": []any{"vault@30s=vault kv get -field=value", "op=op read", "broken"}}}

	names := vm.SecretProviderNames(b)

	if !slices.Equal(names, []string{"op", "vault"}) {
		t.Fatalf("names %v", names)
	}
	if note := vm.SecretProvidersNote(nil); !strings.Contains(note, "personal settings") || !strings.Contains(note, "No provider") {
		t.Fatalf("note %q", note)
	}
}

// Before: a token typed into an environment row was saved as plain text, with only a line under the row to say so.
func TestEnvironment_PendingSecrets_Given_typed_values_Then_secrets_and_new_plain_credentials_are_listed(t *testing.T) {
	envs := []model.Environment{{Name: "dev", File: "/e/dev.yaml", Vars: []model.EnvVar{{Name: "old_token", Value: "fake-old"}, {Name: "password", Secret: true}}}}
	e := vm.NewEnvironment(&vmtest.Backend{}, vmtest.SyncWorker(), envs, "/e/dev.yaml")

	e.SetRows([]vm.EnvVarRow{
		{Name: "old_token", Value: "fake-old"}, {Name: "password", Secret: true, Value: "fake-pw"},
		{Name: "api_key", Value: "fake-key"}, {Name: "base_url", Value: "http://a.example"}, {Name: "x_token", Value: "{{env.y}}"},
	})

	want := []vm.PendingSecret{{Name: "password", Value: "fake-pw", Secret: true}, {Name: "api_key", Value: "fake-key", Looks: true}, {Name: "base_url", Value: "http://a.example"}}
	if got := e.PendingSecrets(); !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

// Before: storing a secret in another environment reloaded the workspace, and an editor with unsaved edits said its own
// file had changed on disk.
func TestEnvironment_Reloaded_Given_unsaved_edits_When_another_environment_changes_Then_nothing_is_said(t *testing.T) {
	envs := []model.Environment{{Name: "dev", File: "/e/dev.yaml"}, {Name: "prod", File: "/e/prod.yaml"}}
	e := vm.NewEnvironment(&vmtest.Backend{}, vmtest.SyncWorker(), envs, "/e/dev.yaml")
	e.SetRows([]vm.EnvVarRow{{Name: "a", Value: "1"}})

	e.Reloaded([]model.Environment{envs[0], {Name: "prod", File: "/e/prod.yaml", Vars: []model.EnvVar{{Name: "t", Secret: true}}}})
	other := e.ChangedOnDisk()
	e.Reloaded([]model.Environment{{Name: "dev", File: "/e/dev.yaml", Vars: []model.EnvVar{{Name: "b"}}}, envs[1]})

	if other || !e.ChangedOnDisk() {
		t.Errorf("after the other file: %v; after its own: %v", other, e.ChangedOnDisk())
	}
}
