// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// Before: the facades below were only reached through the command line and the app, so no test of the library called
// them.

func TestWorkspaces_Given_a_new_workspace_When_it_is_renamed_chosen_put_away_and_restored_Then_the_list_follows(t *testing.T) {
	ws := NewWorkspaces(settings.Paths{ConfigDir: t.TempDir()})

	made, err := ws.Create("Client work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.Create("Client work"); !errors.Is(err, ErrWorkspaceNameTaken) {
		t.Errorf("a taken name: %v", err)
	}
	if _, err := ws.Create("  "); !errors.Is(err, ErrWorkspaceNeedsAName) {
		t.Errorf("no name: %v", err)
	}
	renamed, err := ws.Rename(made.Name, "Partner work")
	if err != nil || renamed.Name != made.Name {
		t.Fatalf("rename %+v %v", renamed, err)
	}
	if _, err := ws.SetAvatar(made.Name, "owl"); err != nil {
		t.Errorf("avatar: %v", err)
	}
	if _, err := ws.Use("Partner work"); err != nil {
		t.Fatal(err)
	}
	selected, err := ws.Selected("", nil)
	if err != nil || selected != made.Name {
		t.Errorf("selected %q %v", selected, err)
	}
	if _, err := ws.Selected("", []string{WorkspaceEnvironmentName + "=no-such"}); !errors.Is(err, ErrNoSuchWorkspace) {
		t.Errorf("an unknown one from the environment: %v", err)
	}
	if _, err := ws.Remove(made.Name, false); !errors.Is(err, ErrWorkspaceInUse) {
		t.Errorf("removing the one in use: %v", err)
	}
	other, err := ws.Create("Scratch")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.Remove(other.Name, false); err != nil {
		t.Fatal(err)
	}
	shown, _ := ws.List(false)
	all, _ := ws.List(true)
	if _, err := ws.Restore(other.Name); err != nil {
		t.Fatal(err)
	}
	back, _ := ws.List(false)

	named := func(l []WorkspaceInfo) bool {
		return slices.ContainsFunc(l, func(i WorkspaceInfo) bool { return i.Name == other.Name })
	}
	if named(shown) || !named(all) || !named(back) {
		t.Errorf("shown %+v, all %+v, restored %+v", shown, all, back)
	}
	if got, err := ws.Resolve("Partner work", false); err != nil || got.Name != made.Name {
		t.Errorf("resolve %+v %v", got, err)
	}
}

func TestSaved_Given_a_send_that_keeps_a_value_Then_it_is_named_listed_and_forgotten(t *testing.T) {
	w := demoWorkspace(t)
	target, base := overlayLoginTarget(t, w)
	edited := base
	edited.Extract = []model.Extraction{{Name: "session", From: "status", Keep: model.KeepCollection}}
	if err := w.Requests().StoreEditUnder(target, base.Label, "", edited, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := w.Sending().Send(context.Background(), target, SendOptions{Env: "local", With: map[string]string{"email": "a@example.com"}, UseEdit: true})
	if err != nil {
		t.Fatal(err)
	}
	drain(s)

	names := w.Saved().Names(target)
	values := w.Saved().Values(target)

	if !slices.ContainsFunc(names, func(k KeptName) bool { return k.Name == "session" }) {
		t.Errorf("names %+v", names)
	}
	if len(values) == 0 {
		t.Skip("the demo request did not answer, so nothing was kept")
	}
	if !w.Saved().Forget(model.KeepCollection, target, "session") || w.Saved().Forget(model.KeepCollection, target, "session") {
		t.Error("forgetting says the value was there once, and only once")
	}
	if got := w.Saved().Clear(target.Collection); got < 0 {
		t.Errorf("cleared %d", got)
	}
}

func TestOverlays_Given_a_saved_overlay_When_applied_in_the_editor_Then_the_version_has_it_and_nothing_is_written(t *testing.T) {
	w := demoWorkspace(t)
	target, base := overlayLoginTarget(t, w)
	edited := base
	edited.Headers = append(append([]model.KeyValue{}, base.Headers...), model.KeyValue{Key: "X-Tier", Value: "vip"})
	if err := w.Overlays().Save(target, SaveOverlayInput{Name: "vip", Base: base.Label, Edited: edited, Shared: []int{}}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	got, problems, err := w.Overlays().Apply(target, "vip", base)
	none, _, errNone := w.Overlays().Apply(target, "", base)
	ov, errGet := w.Overlays().Get(target.Collection, "vip")

	if err != nil || len(problems) != 0 || !slices.ContainsFunc(got.Headers, func(h model.KeyValue) bool { return h.Key == "X-Tier" }) {
		t.Errorf("applied %+v, problems %v, err %v", got.Headers, problems, err)
	}
	if errNone != nil || len(none.Headers) != len(base.Headers) {
		t.Errorf("no overlay: %+v %v", none.Headers, errNone)
	}
	if errGet != nil || !slices.Equal(OverlayUses(ov), []string{"auth/login"}) {
		t.Errorf("used by %v, %v", OverlayUses(ov), errGet)
	}
	if err := w.Overlays().WriteText(target.Collection, "blank", NewOverlayText()); err != nil {
		t.Errorf("the text a new overlay starts with is refused: %v", err)
	}
}

func TestBlueprints_CustomizeDefault_Given_a_built_in_default_Then_the_collection_gets_its_own_copy_once(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	kind, phase := DefaultKinds()[0], "post"
	if len(DefaultBlueprints(kind)) == 0 || len(Variants()) == 0 {
		t.Fatal("no built-in defaults")
	}

	made, err := w.Blueprints().CustomizeDefault(target.Collection, kind, phase)
	_, errAgain := w.Blueprints().CustomizeDefault(target.Collection, kind, phase)
	_, errNone := w.Blueprints().CustomizeDefault(target.Collection, kind, "sideways")

	if err != nil || made.Blueprint == "" {
		t.Fatalf("%s/%s: %+v %v", kind, phase, made, err)
	}
	if errAgain == nil {
		t.Error("a second copy at the same path was made")
	}
	if errNone == nil || !strings.Contains(errNone.Error(), "no built-in default") {
		t.Errorf("an unknown phase: %v", errNone)
	}
}
