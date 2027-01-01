// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// openWithOverlays opens Login in a collection that has the flowi overlay "vip" (adds a header).
func openWithOverlays(t *testing.T) (*bridge.RequestService, bridge.RequestView, *published, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.OverlayList = []model.Overlay{{Name: "vip", Description: "A VIP customer", Shared: []model.OverlayOp{{Verb: model.OverlaySet, Path: "headers.X-Tier", Value: "vip"}}}}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Version: "1"}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	var node bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
		for _, c := range n.Children {
			if c.Label == "Login" {
				node = c
			}
		}
	}
	reqs := app.Requests()
	v, err := reqs.Open(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	return reqs, v, pub, b
}

func lastRequestView(pub *published) bridge.RequestView {
	return pub.last["request"].(bridge.RequestView)
}

func TestRequestService_SelectFlowiOverlay_Given_an_overlay_When_it_is_laid_over_and_taken_off_Then_the_request_view_shows_its_header_only_while_it_is_on(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openWithOverlays(t)
	hasTier := func(rows []model.KeyValue) bool {
		for _, h := range rows {
			if h.Key == "X-Tier" && h.Value == "vip" {
				return true
			}
		}
		return false
	}

	// Act
	reqs.SelectFlowiOverlay(v.Node, "vip")
	on := lastRequestView(pub)
	reqs.SelectFlowiOverlay(v.Node, "")
	off := lastRequestView(pub)

	// Assert
	if len(v.FlowiOverlays) != 1 || v.FlowiOverlays[0].Name != "vip" || v.FlowiOverlays[0].Description != "A VIP customer" {
		t.Fatalf("the picker lists %+v", v.FlowiOverlays)
	}
	if on.FlowiOverlay != "vip" || !hasTier(on.Current.Headers) || len(on.FlowiOverlayMarks) == 0 || on.FlowiOverlayMarks[0].Key != "X-Tier" {
		t.Fatalf("with the overlay on: %q headers %v marks %+v", on.FlowiOverlay, on.Current.Headers, on.FlowiOverlayMarks)
	}
	if off.FlowiOverlay != "" || hasTier(off.Current.Headers) {
		t.Fatalf("with the overlay off: %q headers %v", off.FlowiOverlay, off.Current.Headers)
	}
}

func TestRequestService_SaveAsFlowiOverlay_Given_an_edit_When_its_diff_is_listed_and_saved_Then_the_chosen_changes_go_to_the_shared_part_and_the_request_is_clean(t *testing.T) {
	// Arrange
	reqs, v, pub, b := openWithOverlays(t)
	if err := reqs.SetRows(v.Node, "headers", []model.KeyValue{{Key: "X-Slow", Value: "1"}}); err != nil {
		t.Fatal(err)
	}

	// Act
	diff, err := reqs.FlowiOverlayDiff(v.Node)
	needsConfirm, saveErr := reqs.SaveAsFlowiOverlay(v.Node, "slow", "A slow call", []int{0}, false)

	// Assert
	if err != nil || len(diff.Ops) == 0 || !strings.Contains(diff.Ops[0].Summary, "X-Slow") || len(diff.Names) != 1 || diff.Names[0] != "vip" {
		t.Fatalf("diff %+v err %v", diff, err)
	}
	if needsConfirm || saveErr != nil || len(b.SavedOverlays) != 1 {
		t.Fatalf("needsConfirm %v err %v saved %+v", needsConfirm, saveErr, b.SavedOverlays)
	}
	saved := b.SavedOverlays[0]
	if saved.Name != "slow" || saved.Description != "A slow call" || len(saved.Shared) != 1 || saved.Shared[0] != 0 {
		t.Fatalf("saved %+v", saved)
	}
	if lastRequestView(pub).Dirty {
		t.Fatal("the edit lives in the overlay now, so the request is not dirty")
	}
}

func TestRequestService_SaveAsFlowiOverlay_Given_the_library_refuses_Then_the_error_comes_back_and_the_edit_stays(t *testing.T) {
	reqs, v, pub, b := openWithOverlays(t)
	b.OverlayErr = errors.New("an overlay with that name is open in another program")
	if err := reqs.SetRows(v.Node, "headers", []model.KeyValue{{Key: "X-Slow", Value: "1"}}); err != nil {
		t.Fatal(err)
	}

	needsConfirm, err := reqs.SaveAsFlowiOverlay(v.Node, "slow", "", nil, false)

	if needsConfirm || err == nil || !strings.Contains(err.Error(), "another program") {
		t.Fatalf("needsConfirm %v err %v", needsConfirm, err)
	}
	if !lastRequestView(pub).Dirty {
		t.Fatal("the edit was dropped though the overlay was not saved")
	}
}

// Before: FlowiOverlayDiff, SaveAsFlowiOverlay and DeleteVersion on a request whose tab had closed waited for an answer
// that nobody gave, so the dialog hung for good.
func TestRequestService_FlowiOverlay_Given_a_request_that_is_not_open_Then_each_call_says_so(t *testing.T) {
	reqs, _, _, _ := openWithOverlays(t)
	const gone = "r:C1:nothing"
	calls := map[string]func() error{
		"FlowiOverlayText":     func() error { _, err := reqs.FlowiOverlayText(gone, "vip"); return err },
		"FlowiOverlayUses":     func() error { _, err := reqs.FlowiOverlayUses(gone, "vip"); return err },
		"DeleteFlowiOverlay":   func() error { return reqs.DeleteFlowiOverlay(gone, "vip") },
		"ExportFlowiOverlay":   func() error { _, err := reqs.ExportFlowiOverlay(gone, "vip"); return err },
		"FlowiOverlayDiff":     func() error { _, err := reqs.FlowiOverlayDiff(gone); return err },
		"DeleteVersion":        func() error { _, err := reqs.DeleteVersion(gone, false); return err },
		"SaveAsFlowiOverlay":   func() error { _, err := reqs.SaveAsFlowiOverlay(gone, "x", "", nil, false); return err },
		"SaveFlowiOverlayText": func() error { return errors.New(reqs.SaveFlowiOverlayText(gone, "vip", "x")) },
	}

	for name, call := range calls {
		if err := call(); err == nil || !strings.Contains(err.Error(), "not open") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestRequestService_FlowiOverlayText_Given_an_overlay_file_Then_it_is_read_and_a_new_overlay_starts_from_a_template(t *testing.T) {
	reqs, v, _, b := openWithOverlays(t)
	b.OverlayFiles = map[string]string{"vip": "name: vip\n"}

	text, err := reqs.FlowiOverlayText(v.Node, "vip")
	fresh, errFresh := reqs.FlowiOverlayText(v.Node, "")

	if err != nil || text != "name: vip\n" {
		t.Fatalf("text %q err %v", text, err)
	}
	if errFresh != nil || fresh == "" || fresh == text {
		t.Fatalf("the template for a new overlay: %q err %v", fresh, errFresh)
	}
}

func TestRequestService_SaveFlowiOverlayText_Given_text_Then_it_is_stored_and_a_refusal_comes_back_as_the_problem_to_show(t *testing.T) {
	reqs, v, _, b := openWithOverlays(t)

	ok := reqs.SaveFlowiOverlayText(v.Node, "vip", "name: vip\n")
	b.OverlayErr = errors.New("the overlay file has a tab where YAML wants spaces")
	problem := reqs.SaveFlowiOverlayText(v.Node, "vip", "\tname: vip\n")

	if ok != "" || b.OverlayFiles["vip"] != "name: vip\n" {
		t.Fatalf("saved: problem %q files %v", ok, b.OverlayFiles)
	}
	if !strings.Contains(problem, "tab") || b.OverlayFiles["vip"] != "name: vip\n" {
		t.Fatalf("problem %q files %v", problem, b.OverlayFiles)
	}
}

func TestRequestService_DeleteFlowiOverlay_Then_the_library_removes_it_and_the_picker_reads_the_collection_again(t *testing.T) {
	reqs, v, _, b := openWithOverlays(t)

	err := reqs.DeleteFlowiOverlay(v.Node, "vip")

	if err != nil || !b.Called("DeleteOverlay vip") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
	if n := countCalls(b, "Overlays"); n < 2 {
		t.Fatalf("the open request did not read its overlays again after the delete (%d reads)", n)
	}
}

func TestRequestService_FlowiOverlayUses_Given_a_flow_step_that_names_the_overlay_Then_the_flow_is_listed(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}, Overlay: "vip"}},
	}}}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	used, err := app.Requests().FlowiOverlayUses(v.Node, "vip")
	unused, _ := app.Requests().FlowiOverlayUses(v.Node, "other")

	if err != nil || len(used) != 1 || used[0] != "signup" {
		t.Fatalf("used %v err %v", used, err)
	}
	if unused == nil || len(unused) != 0 {
		t.Fatalf("unused %#v", unused)
	}
}

func TestRequestService_ExportFlowiOverlay_Given_an_export_Then_each_spec_gets_a_file_name_and_the_failure_of_the_library_is_returned(t *testing.T) {
	reqs, v, _, b := openWithOverlays(t)
	b.OverlayExports = map[string]flowi.OverlayExport{"vip": {Documents: []flowi.SpecOverlayDocument{{Spec: flowi.KeptSpec{Name: "petstore"}, YAML: "overlay: 1.0.0\n", Requests: []string{"pets/get"}}}}}

	got, err := reqs.ExportFlowiOverlay(v.Node, "vip")
	b.OverlayErr = errors.New("the kept specs could not be read")
	_, failed := reqs.ExportFlowiOverlay(v.Node, "vip")

	if err != nil || len(got.Documents) != 1 || got.Documents[0].File != "vip.petstore.overlay.yaml" || got.Documents[0].Requests[0] != "pets/get" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if failed == nil || !strings.Contains(failed.Error(), "kept specs") {
		t.Fatalf("failed %v", failed)
	}
}

func TestRequestService_SaveSpecExport_Given_a_chosen_file_Then_the_text_is_written_privately_and_a_cancel_or_no_dialog_writes_nothing(t *testing.T) {
	// Arrange
	reqs, _, _, _ := openWithOverlays(t)
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	target := filepath.Join(t.TempDir(), "vip.petstore.overlay.yaml")

	// Act
	_, noDialog := app.Requests().SaveSpecExport("x.yaml", "overlay: 1.0.0\n")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", nil }}) // cancelled
	cancelled, errCancel := app.Requests().SaveSpecExport("x.yaml", "overlay: 1.0.0\n")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return target, nil }})
	path, err := app.Requests().SaveSpecExport("vip.petstore.overlay.yaml", "overlay: 1.0.0\n")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) {
		return filepath.Join(t.TempDir(), "no-such-folder", "x.yaml"), nil
	}})
	_, errWrite := app.Requests().SaveSpecExport("x.yaml", "overlay: 1.0.0\n")
	_ = reqs

	// Assert
	if noDialog == nil || !strings.Contains(noDialog.Error(), "type the path") {
		t.Fatalf("without dialogs: %v", noDialog)
	}
	if cancelled != "" || errCancel != nil {
		t.Fatalf("a cancelled dialog: %q %v", cancelled, errCancel)
	}
	data, readErr := os.ReadFile(target)
	info, _ := os.Stat(target)
	if err != nil || path != target || readErr != nil || string(data) != "overlay: 1.0.0\n" {
		t.Fatalf("path %q err %v data %q read %v", path, err, data, readErr)
	}
	// Before: the mode was also asked for on Windows, which has none and answers 0666 for every file.
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
	if errWrite == nil || !strings.Contains(errWrite.Error(), "saving the OpenAPI Overlay") {
		t.Fatalf("write error %v", errWrite)
	}
}
