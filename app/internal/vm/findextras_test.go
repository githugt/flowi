// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "testing"

// Before: a notebook opened from search said "cannot be shown in this window": the entry named no tab the window knows.
func TestNotebookEntry(t *testing.T) {
	// Before: Find anything knew no notebooks.
	e := NotebookEntry("C1", "Shop", "guides/start", "Sign up and verify")
	if e.Kind != SearchNotebook || e.Title != "start" || e.Screen != "notebook:C1/guides/start" || e.Where != "Shop" {
		t.Errorf("entry = %+v", e)
	}
	// Before: a page could not be found by its heading.
	if len(e.Fields) != 2 || e.Fields[1].Label != "Heading" || e.Fields[1].Text != "Sign up and verify" {
		t.Errorf("fields = %+v", e.Fields)
	}
}

func TestWindowHint(t *testing.T) {
	// Before: a problem row told the window's reader to run flowi schema.
	got := windowHint("check the spelling; flowi schema <kind> prints the keys a file may have")
	if got != "check the spelling" {
		t.Errorf("hint = %q", got)
	}
}

func TestBreakTitle(t *testing.T) {
	// Before: "2 things that works today would break".
	if got := breakTitle(2); got != "2 things that work today would break" {
		t.Errorf("title = %q", got)
	}
	if got := breakTitle(1); got != "1 thing that works today would break" {
		t.Errorf("title = %q", got)
	}
}
