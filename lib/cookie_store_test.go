// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/vault"
	"github.com/githugt/flowi/lib/workspace"
)

func jarPath(w *Workspace) string {
	return filepath.Join(w.Collections().DataDir(w.Collections().List()[0].Manifest.ID), "cookies", "jar.json")
}

func storeCookiesIn(t *testing.T, w *Workspace, where string) {
	t.Helper()
	if err := w.Settings().Set(settings.LayerUser, "cookies.storage", where); err != nil {
		t.Fatal(err)
	}
}

// Before: a saved jar was always a plain file.
func TestCookies_Given_storage_memory_Then_nothing_is_written_and_the_jar_lasts_for_the_process(t *testing.T) {
	w := demoWorkspace(t)
	storeCookiesIn(t, w, "memory")
	store := w.cookieStore(w.Collections().List()[0].Manifest.ID)

	seed := seededCookies(t)
	if err := store.Write(seed); err != nil {
		t.Fatal(err)
	}
	got, err := w.Sending().Cookies("")

	if err != nil || len(got) != 2 {
		t.Fatalf("cookies %+v err %v", got, err)
	}
	if _, err := os.Stat(jarPath(w)); !os.IsNotExist(err) {
		t.Errorf("memory storage wrote the jar file: %v", err)
	}
}

func TestCookies_Given_storage_encrypted_Then_the_jar_is_in_the_vault_and_not_in_a_file(t *testing.T) {
	w := demoWorkspace(t)
	w.opts.Environ = []string{"FLOWI_VAULT_KEY=test-passphrase"}
	storeCookiesIn(t, w, "encrypted")
	store := w.cookieStore(w.Collections().List()[0].Manifest.ID)

	if err := store.Write(seededCookies(t)); err != nil {
		t.Fatal(err)
	}
	got, err := w.Sending().Cookies("")

	if err != nil || len(got) != 2 || got[0].Value != "abc" {
		t.Fatalf("cookies %+v err %v", got, err)
	}
	if _, err := os.Stat(jarPath(w)); !os.IsNotExist(err) {
		t.Errorf("encrypted storage wrote the jar file: %v", err)
	}
	raw, _ := os.ReadFile(filepath.Join(workspace.Dir(w.opts.Paths, w.opts.Name), "vault.enc"))
	if strings.Contains(string(raw), "abc") {
		t.Errorf("the cookie value is readable in vault.enc")
	}
}

// Before: switching to a stricter place would have left the old plain file, and the cookies in it, behind.
func TestCookies_Given_the_setting_changes_from_file_Then_the_next_write_moves_the_cookies_and_removes_the_file(t *testing.T) {
	w := demoWorkspace(t)
	seedJar(t, w)
	storeCookiesIn(t, w, "memory")

	before, _ := w.Sending().Cookies("") // still read from the plain file
	err := w.Sending().DeleteCookie("", before[0].Key)
	after, _ := w.Sending().Cookies("")

	if err != nil || len(before) != 2 || len(after) != 1 || after[0].Name != "theme" {
		t.Fatalf("before %+v after %+v err %v", before, after, err)
	}
	if _, err := os.Stat(jarPath(w)); !os.IsNotExist(err) {
		t.Errorf("the plain file stayed: %v", err)
	}
}

func TestClearCookies_should_clear_whichever_place_holds_them(t *testing.T) {
	w := demoWorkspace(t)
	seedJar(t, w)
	storeCookiesIn(t, w, "memory")
	_ = w.cookieStore(w.Collections().List()[0].Manifest.ID).Write(seededCookies(t))

	if err := w.Sending().ClearCookies(""); err != nil {
		t.Fatal(err)
	}
	got, _ := w.Sending().Cookies("")

	if len(got) != 0 {
		t.Fatalf("cookies %+v", got)
	}
}

// Before: the vault's orphan sweep or secret list could have taken a jar for a stray secret.
func TestVault_should_not_list_or_prune_cookie_jars(t *testing.T) {
	w := demoWorkspace(t)
	w.opts.Environ = []string{"FLOWI_VAULT_KEY=test-passphrase"}
	v := w.secrets()
	if err := v.Set(vault.Entry{Collection: vault.CookieScope, Name: "x"}, "[]"); err != nil {
		t.Fatal(err)
	}

	stored, err := v.Stored()
	gone, perr := v.Prune(func(vault.Entry) bool { return false })

	if err != nil || perr != nil {
		t.Fatalf("errs %v %v", err, perr)
	}
	for _, e := range append(stored, gone...) {
		if e.Collection == vault.CookieScope {
			t.Errorf("a cookie jar was listed or pruned: %+v", e)
		}
	}
	if _, ok, _ := v.Get(vault.Entry{Collection: vault.CookieScope, Name: "x"}, ""); !ok {
		t.Error("the jar was removed by the sweep")
	}
}
