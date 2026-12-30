// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

func TestRequestService_FlowiOverlayDiff_Given_an_edited_header_Then_the_dialog_lists_the_change_and_the_overlays_to_save_into(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	b.OverlayList = []model.Overlay{{Name: "vip"}, {Name: "slow"}}
	reqs.Edit(v.Node, withHeader(v.Current, "X-Tier", "gold"))

	got, err := reqs.FlowiOverlayDiff(v.Node)

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Ops) != 1 || !strings.Contains(got.Ops[0].Summary, "X-Tier") {
		t.Fatalf("ops %+v", got.Ops)
	}
	if got.Unsupported == nil || got.Names == nil || got.Open != "" {
		t.Fatalf("lists must be empty, not null, and no overlay is open: %+v", got)
	}
}

func TestRequestService_SelectFlowiOverlay_Given_a_name_Then_the_request_shows_the_effect_and_an_empty_name_takes_it_off(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	b.OverlayList = []model.Overlay{{Name: "vip", Shared: []model.OverlayOp{{Verb: model.OverlaySet, Path: "headers.X-Tier", Value: "vip"}}}}

	reqs.SelectFlowiOverlay(v.Node, "vip")
	with, _ := reqs.Open(v.Node)
	reqs.SelectFlowiOverlay(v.Node, "")
	without, _ := reqs.Open(v.Node)

	if !slices.ContainsFunc(with.Current.Headers, func(h model.KeyValue) bool { return h.Key == "X-Tier" && h.Value == "vip" }) {
		t.Errorf("the overlay's header is not on the request: %+v", with.Current.Headers)
	}
	if slices.ContainsFunc(without.Current.Headers, func(h model.KeyValue) bool { return h.Key == "X-Tier" }) {
		t.Errorf("the header stayed after the overlay was taken off: %+v", without.Current.Headers)
	}
}

func TestRequestService_SaveAsFlowiOverlay_Given_a_name_Then_the_chosen_changes_are_saved_and_a_save_that_fails_says_so(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	reqs.Edit(v.Node, withHeader(v.Current, "X-Tier", "gold"))

	needs, err := reqs.SaveAsFlowiOverlay(v.Node, "gold", "the gold tier", []int{0}, false)

	if err != nil || needs {
		t.Fatalf("needs confirm %v, err %v", needs, err)
	}
	if len(b.SavedOverlays) != 1 || b.SavedOverlays[0].Name != "gold" || !slices.Equal(b.SavedOverlays[0].Shared, []int{0}) {
		t.Fatalf("saved %+v", b.SavedOverlays)
	}
	b.OverlayErr = errors.New("the overlay file is read-only")
	_, err = reqs.SaveAsFlowiOverlay(v.Node, "gold", "", nil, false)
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("a failed save must reach the window: %v", err)
	}
}

func TestRequestService_FlowiOverlayText_Given_a_name_Then_the_file_is_read_and_saved_and_a_problem_is_text_for_the_dialog(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	b.OverlayFiles = map[string]string{"vip": "flowi_overlay: 1\n"}

	existing, errExisting := reqs.FlowiOverlayText(v.Node, "vip")
	fresh, errFresh := reqs.FlowiOverlayText(v.Node, "")
	_, errClosed := reqs.FlowiOverlayText("not-open", "vip")
	saved := reqs.SaveFlowiOverlayText(v.Node, "vip", "flowi_overlay: 1\ndescription: VIP\n")
	b.OverlayErr = errors.New("FLW-OVERLAY-001: line 2 is not a change")
	problem := reqs.SaveFlowiOverlayText(v.Node, "vip", "nonsense")

	if errExisting != nil || existing != "flowi_overlay: 1\n" {
		t.Errorf("existing %q, %v", existing, errExisting)
	}
	if errFresh != nil || fresh != flowi.NewOverlayText() {
		t.Errorf("a new overlay starts with %q, %v", fresh, errFresh)
	}
	if errClosed == nil {
		t.Error("the text of an overlay of a request that is not open must be an error")
	}
	if saved != "" || b.OverlayFiles["vip"] != "flowi_overlay: 1\ndescription: VIP\n" {
		t.Errorf("save said %q, file %q", saved, b.OverlayFiles["vip"])
	}
	if !strings.Contains(problem, "line 2 is not a change") {
		t.Errorf("the problem shown is %q", problem)
	}
}

func TestRequestService_DeleteFlowiOverlay_and_ExportFlowiOverlay_Given_an_unopened_request_Then_an_error_and_nothing_is_deleted(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	b.OverlayExports = map[string]flowi.OverlayExport{"vip": {NotCarried: []flowi.ExportNote{{What: "the checks", Why: "no place"}}}}

	errDelete := reqs.DeleteFlowiOverlay("not-open", "vip")
	_, errExport := reqs.ExportFlowiOverlay("not-open", "vip")
	exported, errOK := reqs.ExportFlowiOverlay(v.Node, "vip")
	errOKDelete := reqs.DeleteFlowiOverlay(v.Node, "vip")

	if errDelete == nil || errExport == nil {
		t.Fatalf("delete %v, export %v", errDelete, errExport)
	}
	if slices.Contains(b.CallLog(), "DeleteOverlay vip") != (errOKDelete == nil) || errOKDelete != nil {
		t.Errorf("delete of an open request's overlay: %v, calls %v", errOKDelete, b.CallLog())
	}
	if errOK != nil || len(exported.NotCarried) != 1 {
		t.Errorf("export %+v, %v", exported, errOK)
	}
}

// withHeader is v with the header set.
func withHeader(v model.RequestVersion, key, value string) model.RequestVersion {
	v.Headers = append(slices.Clone(v.Headers), model.KeyValue{Key: key, Value: value})
	return v
}
