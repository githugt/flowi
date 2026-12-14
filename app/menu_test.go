// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Before: the Edit menu came from the EditMenu role, whose Delete item has Backspace as its shortcut: the menu
// took the key, and Backspace in a text field deleted nothing unless something was selected.
func TestEditRoles_Given_the_edit_menu_off_the_Mac_When_listed_Then_it_has_no_Delete_item(t *testing.T) {
	roles := editRoles()

	if slices.Contains(roles, application.Delete) {
		t.Fatalf("the Edit menu has Delete, which takes Backspace: %v", roles)
	}
	for _, want := range []application.Role{application.Undo, application.Redo, application.Cut, application.Copy, application.Paste, application.SelectAll} {
		if !slices.Contains(roles, want) {
			t.Fatalf("the Edit menu lost %v: %v", want, roles)
		}
	}
}

// Before: the environment screens were reachable from the tab strip's menu only, so a person using the window's menu
// bar found no Manage environments. Each screen the menu opens has its action here as well as in the front end.
func TestBuildMenu_Given_the_environment_screens_Then_the_window_menu_names_their_actions(t *testing.T) {
	src, err := os.ReadFile("menu.go")
	if err != nil {
		t.Fatal(err)
	}

	for _, action := range []string{"envmanage", "envcompare"} {
		if !strings.Contains(string(src), `"`+action+`"`) {
			t.Errorf("menu.go has no %q action", action)
		}
	}
}

// Before: the native menu listed the tools flat, in an order of its own, and named the Checks screen "Checks…". The
// tools sit in the four areas of screens.ts, each with the screen's own name.
func TestBuildMenu_Given_the_areas_of_screens_ts_Then_the_native_menu_groups_the_same_names(t *testing.T) {
	src, err := os.ReadFile("menu.go")
	if err != nil {
		t.Fatal(err)
	}
	ts, err := os.ReadFile("frontend/src/lib/app/screens.ts")
	if err != nil {
		t.Fatal(err)
	}
	screen := regexp.MustCompile(`title: '([^']+)', icon: '[a-z]+', menu: '([a-z]+)', rail: (?:true|false), area: '([A-Za-z]+)'`)

	found := screen.FindAllStringSubmatch(string(ts), -1)

	if len(found) < 10 {
		t.Fatalf("only %d screens with an area found in screens.ts", len(found))
	}
	for _, m := range found {
		title, action, area := m[1], m[2], m[3]
		block := menuBlock(t, string(src), area)
		if !strings.Contains(block, `{"`+title+`…", `) || !strings.Contains(block, `, "`+action+`"}`) {
			t.Errorf("the %s submenu of menu.go lacks %q (%s)", area, title+"…", action)
		}
	}
}

// menuBlock is the text of the add(...) call that fills the submenu of an area.
func menuBlock(t *testing.T, src, area string) string {
	t.Helper()
	start := strings.Index(src, `AddSubmenu("`+area+`")`)
	if start < 0 {
		t.Fatalf("menu.go has no %s submenu", area)
	}
	end := strings.Index(src[start:], "\n\t)")
	if end < 0 {
		t.Fatalf("the %s submenu is not closed", area)
	}
	return src[start : start+end]
}

func TestMenuLabel_Given_an_ampersand_Then_it_is_kept_as_text(t *testing.T) {
	got := menuLabel("API coverage & contract…")

	if runtime.GOOS == "windows" {
		if got != "API coverage && contract…" {
			t.Fatalf("got %q", got)
		}
	} else if got != "API coverage & contract…" {
		t.Fatalf("got %q", got)
	}
}
