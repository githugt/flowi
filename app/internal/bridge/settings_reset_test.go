// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func settingField(v bridge.SettingsView, name string) (bridge.SettingView, bool) {
	for _, g := range v.Groups {
		for _, f := range g.Fields {
			if f.Name == name {
				return f, true
			}
		}
	}
	return bridge.SettingView{}, false
}

func TestSettingsService_Reset_Given_a_changed_setting_Then_the_default_is_back_and_the_page_is_told(t *testing.T) {
	// Arrange
	b := &vmtest.Backend{Values: map[string]any{"appearance.theme": "dark"}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	before, _ := settingField(app.Settings().State(), "appearance.theme")

	// Act
	app.Settings().Reset("appearance.theme")

	// Assert
	after, _ := settingField(pub.last["settings"].(bridge.SettingsView), "appearance.theme")
	if before.Value != "dark" || !before.UserSet {
		t.Fatalf("before: %+v", before)
	}
	if after.Value == "dark" || after.UserSet || after.Source == "" {
		t.Fatalf("after: %+v", after)
	}
}

func TestSettingsService_ResetGroup_Given_a_group_with_changes_Then_only_that_groups_values_are_removed(t *testing.T) {
	b := &vmtest.Backend{Values: map[string]any{"appearance.theme": "dark", "appearance.density": "compact", "timeout": "45s"}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Settings().State()

	app.Settings().ResetGroup("appearance")

	got := pub.last["settings"].(bridge.SettingsView)
	theme, _ := settingField(got, "appearance.theme")
	timeout, _ := settingField(got, "timeout")
	if theme.UserSet || !timeout.UserSet || timeout.Value != "45s" {
		t.Fatalf("theme %+v timeout %+v", theme, timeout)
	}
	if got.Appearance.Theme == "dark" {
		t.Fatalf("the appearance still has the old theme: %+v", got.Appearance)
	}
}

func TestSettingsService_Set_Given_a_value_that_does_not_parse_Then_it_is_not_stored_and_the_field_shows_why(t *testing.T) {
	b := &vmtest.Backend{}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Settings().State()

	app.Settings().Set("appearance.font_size", "200")

	f, _ := settingField(pub.last["settings"].(bridge.SettingsView), "appearance.font_size")
	if f.Problem == "" || f.UserSet || b.Values["appearance.font_size"] != nil {
		t.Fatalf("field %+v values %v", f, b.Values)
	}
}

func TestSettingsService_Reset_Given_the_file_cannot_be_written_Then_the_field_keeps_its_value_and_shows_the_problem(t *testing.T) {
	b := &vmtest.Backend{Values: map[string]any{"appearance.theme": "dark"}, ResetErr: errors.New("settings.yaml is read-only")}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Settings().State()

	app.Settings().Reset("appearance.theme")

	f, _ := settingField(app.Settings().State(), "appearance.theme")
	if f.Value != "dark" || !f.UserSet || f.Problem == "" {
		t.Fatalf("a failed reset changed the value: %+v", f)
	}
}
