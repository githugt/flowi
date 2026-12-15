// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import "testing"

func TestDrawsOwnFrame(t *testing.T) {
	none := func(string) string { return "" }
	native := func(k string) string {
		if k == ownFrameEnv {
			return "1"
		}
		return ""
	}
	cases := []struct {
		name string
		goos string
		env  func(string) string
		want bool
	}{
		{"Linux draws its own", "linux", none, true},
		{"Windows draws its own", "windows", none, true},
		{"Linux keeps the system's when asked", "linux", native, false},
		{"Windows keeps the system's when asked", "windows", native, false},
		{"macOS never does, it has the hidden inset title bar", "darwin", none, false},
	}
	for _, c := range cases {
		if got := drawsOwnFrame(c.goos, c.env); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestStartURLTellsThePage(t *testing.T) {
	if got := startURL(true, false); got != "/?frame=own" {
		t.Errorf("own frame: got %q", got)
	}
	if got := startURL(true, true); got != "/?frame=own&round=1" {
		t.Errorf("own frame with a clear window: got %q", got)
	}
	if got := startURL(false, true); got != "/" {
		t.Errorf("system frame: got %q", got)
	}
}
