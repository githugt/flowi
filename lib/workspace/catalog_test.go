// SPDX-License-Identifier: Apache-2.0

package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/settings"
)

func newCatalog(t *testing.T) (*Catalog, settings.Paths) {
	t.Helper()
	p := settings.Paths{ConfigDir: t.TempDir()}
	c := NewCatalog(p, codec(), testIDs())
	c.trash = os.RemoveAll // stands for the system's trash
	return c, p
}

func names(in []Info) []string {
	var out []string
	for _, i := range in {
		out = append(out, i.Name)
	}
	return out
}

func TestCatalogList_Given_a_fresh_install_Then_the_default_workspace_is_listed_and_active(t *testing.T) {
	c, _ := newCatalog(t)

	got, err := c.List(false)

	if err != nil || len(got) != 1 || got[0].Name != DefaultName || !got[0].Active {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestCatalogCreate_Given_a_name_Then_it_gets_a_folder_of_its_own_and_a_number_when_that_is_taken(t *testing.T) {
	c, p := newCatalog(t)

	a, err := c.Create("Client Work")
	if err != nil {
		t.Fatal(err)
	}
	// Another display name that makes the same folder name: it gets a number, not the first one's folder.
	b, err := c.Create("client-work")
	if err != nil {
		t.Fatal(err)
	}
	// The same display name again (ignoring case) would be two workspaces the command line cannot tell apart.
	_, same := c.Create("client WORK")

	if a.Name != "client-work" || a.Display != "Client Work" || b.Name != "client-work-2" {
		t.Fatalf("folders: %q %q", a.Name, b.Name)
	}
	if !errors.Is(same, ErrNameTaken) {
		t.Fatalf("same display name: %v", same)
	}
	if _, err := os.Stat(filepath.Join(Dir(p, "client-work"), "workspace.yaml")); err != nil {
		t.Fatal(err)
	}
	if a.ID == "" || a.ID == b.ID {
		t.Fatalf("ids %q %q", a.ID, b.ID)
	}
}

func TestCatalogCreate_Given_no_name_Then_it_is_refused(t *testing.T) {
	c, _ := newCatalog(t)

	if _, err := c.Create("   "); !errors.Is(err, ErrNoName) {
		t.Fatalf("got %v", err)
	}
}

func TestCatalogRename_Given_a_workspace_Then_only_its_display_name_changes_and_it_is_found_by_either(t *testing.T) {
	c, _ := newCatalog(t)
	w, _ := c.Create("Old name")

	got, err := c.Rename("Old name", "Fresh name")

	if err != nil || got.Name != w.Name || got.Display != "Fresh name" {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, ref := range []string{w.Name, "fresh NAME"} {
		if r, err := c.Resolve(ref, false); err != nil || r.Name != w.Name {
			t.Fatalf("Resolve(%q) = %+v, %v", ref, r, err)
		}
	}
	if _, err := c.Resolve("Old name", false); !errors.Is(err, ErrUnknown) {
		t.Fatalf("the old name still resolves: %v", err)
	}
}

func TestCatalogRename_Given_a_name_another_workspace_has_Then_it_is_refused(t *testing.T) {
	c, _ := newCatalog(t)
	_, _ = c.Create("One")
	_, _ = c.Create("Two")

	if _, err := c.Rename("Two", "one"); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("got %v", err)
	}
	if _, err := c.Rename("Two", "Two"); err != nil {
		t.Fatalf("keeping its own name is not a clash: %v", err)
	}
}

func TestCatalogUse_Given_a_workspace_Then_it_is_the_one_Selected_returns_unless_the_environment_or_a_flag_says_otherwise(t *testing.T) {
	c, _ := newCatalog(t)
	a, _ := c.Create("Alpha")
	b, _ := c.Create("Beta")
	if _, err := c.Use("Beta"); err != nil {
		t.Fatal(err)
	}

	chosen, _ := c.Selected("", nil)
	byEnv, _ := c.Selected("", []string{"FLOWI_WORKSPACE=Alpha"})
	byFlag, _ := c.Selected(a.Name, []string{"FLOWI_WORKSPACE=Beta"})
	_, typo := c.Selected("alpah", nil)

	if chosen != b.Name || byEnv != a.Name || byFlag != a.Name {
		t.Fatalf("chosen %q, env %q, flag %q", chosen, byEnv, byFlag)
	}
	if !errors.Is(typo, ErrUnknown) {
		t.Fatalf("a typo must not make a new workspace: %v", typo)
	}
	list, _ := c.List(false)
	if list[0].Name != b.Name || !list[0].Active {
		t.Fatalf("active first: %v", names(list))
	}
}

func TestCatalogRemove_Given_no_files_flag_Then_the_workspace_is_put_away_and_its_folder_stays(t *testing.T) {
	c, p := newCatalog(t)
	w, _ := c.Create("Scratchpad")

	res, err := c.Remove("Scratchpad", false)

	if err != nil || res.Files || res.Trashed {
		t.Fatalf("got %+v, %v", res, err)
	}
	if !pathExists(Dir(p, w.Name)) {
		t.Fatal("the folder was removed")
	}
	if list, _ := c.List(false); slices.Contains(names(list), w.Name) {
		t.Fatalf("still listed: %v", names(list))
	}
	if list, _ := c.List(true); !slices.Contains(names(list), w.Name) {
		t.Fatalf("not listed with hidden: %v", names(list))
	}
}

func TestCatalogRestore_Given_a_put_away_workspace_Then_it_is_listed_again(t *testing.T) {
	c, _ := newCatalog(t)
	w, _ := c.Create("Scratchpad")
	_, _ = c.Remove(w.Name, false)

	got, err := c.Restore("Scratchpad")

	if err != nil || got.Hidden {
		t.Fatalf("got %+v, %v", got, err)
	}
	if list, _ := c.List(false); !slices.Contains(names(list), w.Name) {
		t.Fatalf("not listed: %v", names(list))
	}
}

func TestCatalogRemove_Given_the_files_flag_Then_the_folder_goes_to_the_trash_and_is_not_listed(t *testing.T) {
	c, p := newCatalog(t)
	w, _ := c.Create("Gone")
	var trashed string
	c.trash = func(path string) error { trashed = path; return os.RemoveAll(path) }

	res, err := c.Remove(w.Name, true)

	if err != nil || !res.Files || !res.Trashed || trashed != Dir(p, w.Name) {
		t.Fatalf("got %+v, %v (trashed %q)", res, err, trashed)
	}
	if list, _ := c.List(true); slices.Contains(names(list), w.Name) {
		t.Fatalf("still listed: %v", names(list))
	}
}

func TestCatalogRemove_Given_the_files_flag_and_no_trash_Then_the_folder_is_erased(t *testing.T) {
	c, p := newCatalog(t)
	w, _ := c.Create("Gone")
	c.trash = func(string) error { return errors.New("no trash here") }

	res, err := c.Remove(w.Name, true)

	if err != nil || !res.Files || res.Trashed {
		t.Fatalf("got %+v, %v", res, err)
	}
	if pathExists(Dir(p, w.Name)) {
		t.Fatal("the folder is still there")
	}
}

func TestCatalogRemove_Given_the_active_workspace_Then_it_is_refused_and_nothing_changes(t *testing.T) {
	c, p := newCatalog(t)
	w, _ := c.Create("Busy")
	_, _ = c.Use(w.Name)

	_, err := c.Remove(w.Name, true)

	if !errors.Is(err, ErrActive) || !pathExists(Dir(p, w.Name)) {
		t.Fatalf("got %v, folder there: %v", err, pathExists(Dir(p, w.Name)))
	}
}

func TestCatalogResolve_Given_a_reference_that_climbs_out_of_the_folder_Then_it_is_unknown(t *testing.T) {
	c, _ := newCatalog(t)

	if _, err := c.Resolve("../..", true); !errors.Is(err, ErrUnknown) {
		t.Fatalf("got %v", err)
	}
}

func TestCatalogSetAvatar_Given_a_character_When_set_Then_it_is_listed_and_survives_a_reload(t *testing.T) {
	c, _ := newCatalog(t)
	w, err := c.Create("Payments")
	if err != nil {
		t.Fatal(err)
	}

	info, err := c.SetAvatar(w.Name, "frog")

	if err != nil || info.Avatar != "frog" {
		t.Fatalf("got %+v, %v", info, err)
	}
	again, err := c.Resolve(w.Name, false)
	if err != nil || again.Avatar != "frog" {
		t.Fatalf("a fresh read lost it: %+v, %v", again, err)
	}
}

func TestCatalogSetAvatar_Given_an_empty_id_Then_the_automatic_character_is_back(t *testing.T) {
	c, _ := newCatalog(t)
	w, _ := c.Create("Payments")
	if _, err := c.SetAvatar(w.Name, "wizard"); err != nil {
		t.Fatal(err)
	}

	info, err := c.SetAvatar(w.Name, "  ")

	if err != nil || info.Avatar != "" {
		t.Fatalf("got %+v, %v", info, err)
	}
}

func TestCatalogSetAvatar_Given_a_malformed_id_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	for _, bad := range []string{"Frog", "../x", "1frog", "a b", "frog\nwizard", "this-is-a-very-long-character-id-indeed"} {
		t.Run(bad, func(t *testing.T) {
			c, _ := newCatalog(t)
			w, _ := c.Create("Payments")

			_, err := c.SetAvatar(w.Name, bad)

			if !errors.Is(err, ErrBadAvatar) {
				t.Fatalf("got %v", err)
			}
			if got, _ := c.Resolve(w.Name, false); got.Avatar != "" {
				t.Fatalf("it was written: %q", got.Avatar)
			}
		})
	}
}

func TestCatalogSetAvatar_Given_an_unknown_workspace_Then_it_is_not_found(t *testing.T) {
	c, _ := newCatalog(t)

	_, err := c.SetAvatar("nope", "frog")

	if err == nil {
		t.Fatal("expected an error")
	}
}

func TestCatalogRename_Given_an_avatar_Then_renaming_keeps_it(t *testing.T) {
	c, _ := newCatalog(t)
	w, _ := c.Create("Payments")
	if _, err := c.SetAvatar(w.Name, "owl"); err != nil {
		t.Fatal(err)
	}

	info, err := c.Rename(w.Name, "Billing")

	if err != nil || info.Avatar != "owl" {
		t.Fatalf("got %+v, %v", info, err)
	}
}
