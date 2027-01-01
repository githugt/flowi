// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/announce"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/buildinfo"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

const welcomeChangelog = "# Changelog\n\n" +
	"## [2.0.0] - 2026-12-01\n\n### Features\n\n- **flows:** a canvas\n\n" +
	"## [1.5.0] - 2026-11-01\n\n### Bug Fixes\n\n- **runs:** a run no longer hangs\n\n" +
	"## [1.0.0] - 2026-10-01\n\n### Features\n\n- **requests:** first release\n"

func newsOf(ids ...string) announce.Result {
	var r announce.Result
	for _, id := range ids {
		r.Items = append(r.Items, announce.Item{ID: id, Title: "Notice " + id, Level: "info"})
	}
	return r
}

func TestWelcomeService_Dismiss_Given_two_announcements_When_one_is_dismissed_Then_it_stays_gone_after_a_restart(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Session: t.TempDir(), News: newsOf("a", "b")}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	before := app.Welcome().State()

	// Act
	app.Welcome().Dismiss("a")
	seen, _ := pub.last["welcome"].(bridge.WelcomeView)
	again := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Welcome().State()

	// Assert
	if len(before.Announcements) != 2 {
		t.Fatalf("before: %+v", before.Announcements)
	}
	if len(seen.Announcements) != 1 || seen.Announcements[0].ID != "b" {
		t.Fatalf("the welcome event after the dismissal: %+v", seen.Announcements)
	}
	if len(again.Announcements) != 1 || again.Announcements[0].ID != "b" {
		t.Fatalf("after a restart: %+v", again.Announcements)
	}
}

func TestWelcomeService_TurnOffAnnouncements_Then_the_list_empties_and_the_setting_is_stored(t *testing.T) {
	b := &vmtest.Backend{Session: t.TempDir(), News: newsOf("a")}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Welcome().State()

	app.Welcome().TurnOffAnnouncements()

	got, _ := pub.last["welcome"].(bridge.WelcomeView)
	if len(got.Announcements) != 0 || !b.Called("SetUserSetting announcements=false") {
		t.Fatalf("announcements %+v, calls %v", got.Announcements, b.CallLog())
	}
}

func TestWelcomeService_Dismiss_Given_the_setting_cannot_be_stored_Then_the_person_is_told_and_the_notice_stays(t *testing.T) {
	b := &vmtest.Backend{Session: t.TempDir(), News: newsOf("a"), SetErr: errors.New("settings.yaml is read-only")}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Welcome().State()

	app.Welcome().Dismiss("a")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || !strings.Contains(notice.Text, "read-only") {
		t.Fatalf("notice %+v", notice)
	}
	if got := app.Welcome().State().Announcements; len(got) != 1 {
		t.Fatalf("the notice was dropped though it was not remembered: %+v", got)
	}
}

func TestWelcomeService_State_Given_a_first_launch_Then_there_is_no_upgrade_note_and_the_version_is_remembered(t *testing.T) {
	dir := t.TempDir()
	app := bridge.NewApp(&vmtest.Backend{Session: dir}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithChangelog(welcomeChangelog))

	v := app.Welcome().State()

	seen, err := vm.NewSessionStore(dir).SeenVersion()
	if v.Upgraded != "" || len(v.Notes) != 0 {
		t.Fatalf("a first launch shows the welcome page, not upgrade notes: %q %+v", v.Upgraded, v.Notes)
	}
	if err != nil || seen != buildinfo.Version() {
		t.Fatalf("seen %q err %v, want %q", seen, err, buildinfo.Version())
	}
}

func TestWelcomeService_State_Given_an_older_version_was_seen_Then_the_notes_since_it_are_shown_until_dismissed(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	if err := vm.NewSessionStore(dir).MarkVersionSeen("1.0.0"); err != nil {
		t.Fatal(err)
	}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Session: dir}, bridge.NewInlineActor(), pub.emit, bridge.WithChangelog(welcomeChangelog))

	// Act
	upgraded := app.Welcome().State()
	app.Welcome().DismissUpgrade()
	dismissed, _ := pub.last["welcome"].(bridge.WelcomeView)
	next := bridge.NewApp(&vmtest.Backend{Session: dir}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithChangelog(welcomeChangelog)).Welcome().State()

	// Assert
	if !strings.Contains(upgraded.Upgraded, "a canvas") || !strings.Contains(upgraded.Upgraded, "a run no longer hangs") || strings.Contains(upgraded.Upgraded, "first release") {
		t.Fatalf("upgrade notes %q: want the releases after 1.0.0 only", upgraded.Upgraded)
	}
	if len(upgraded.Notes) != 2 {
		t.Fatalf("notes %+v", upgraded.Notes)
	}
	if dismissed.Upgraded != "" || len(dismissed.Notes) != 0 {
		t.Fatalf("after dismissing the strip is still there: %q", dismissed.Upgraded)
	}
	if next.Upgraded != "" {
		t.Fatalf("the notes came back on the next launch: %q", next.Upgraded)
	}
}

func TestWelcomeService_DismissUpgrade_Given_the_marker_cannot_be_written_Then_the_person_is_told(t *testing.T) {
	// A session folder that is a file: the marker cannot be written under it.
	dir := t.TempDir() + "/not-a-folder"
	if err := os.WriteFile(dir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Session: dir}, bridge.NewInlineActor(), pub.emit)

	app.Welcome().DismissUpgrade()

	notice, ok := pub.last["notice"].(bridge.Notice)
	if !ok || notice.Level != "error" || notice.Text == "" {
		t.Fatalf("notice %+v", pub.last["notice"])
	}
}

func TestWelcomeService_ChooseTelemetry_Then_the_choice_is_stored_and_every_level_has_its_preview(t *testing.T) {
	b := &vmtest.Backend{}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	before := app.Welcome().Telemetry()

	app.Welcome().ChooseTelemetry("minimal")
	after, _ := pub.last["telemetry"].(bridge.TelemetryView)

	if before.Level != "off" || before.Previews["off"] != "" || !strings.Contains(before.Previews["full"], "command_run") || strings.Contains(before.Previews["minimal"], "command_run") {
		t.Fatalf("before: %+v", before)
	}
	if after.Level != "minimal" || !b.Called("SetUserSetting telemetry=minimal") || after.Problem != "" {
		t.Fatalf("after: %+v, calls %v", after, b.CallLog())
	}
}

func TestWelcomeService_ChooseTelemetry_Given_a_refused_level_Then_the_level_does_not_change_and_the_problem_is_shown(t *testing.T) {
	b := &vmtest.Backend{SetErr: errors.New("not a telemetry level")}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Welcome().Telemetry()

	app.Welcome().ChooseTelemetry("everything")
	got, _ := pub.last["telemetry"].(bridge.TelemetryView)

	if got.Level != "off" || !strings.Contains(got.Problem, "not a telemetry level") {
		t.Fatalf("view %+v", got)
	}
}
