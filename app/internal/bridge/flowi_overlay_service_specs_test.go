// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// overlayApp opens the first request of the sample collection and returns the app, the request's node and the backend.

// overlayApp opens the first request of the sample collection and returns the app, the request's node and the backend.
func overlayApp(t *testing.T) (*bridge.App, string, *vmtest.Backend) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app, v.Node, b
}

func TestRequestService_ExportFlowiOverlay_Given_an_overlay_Then_a_document_for_each_kept_spec_and_what_was_left_out_come_back(t *testing.T) {
	app, node, b := overlayApp(t)
	b.OverlayExports = map[string]flowi.OverlayExport{"vip": {
		Documents:  []flowi.SpecOverlayDocument{{Spec: flowi.KeptSpec{Name: "pets"}, YAML: "overlay: 1.0.0\n", Requests: []string{"pets/list"}}},
		NotCarried: []flowi.ExportNote{{Request: "pets/list", What: "the checks", Why: "the spec has no place for them"}},
	}}

	got, err := app.Requests().ExportFlowiOverlay(node, "vip")

	if err != nil || len(got.Documents) != 1 || got.Documents[0].File != "vip.pets.overlay.yaml" || got.Documents[0].YAML != "overlay: 1.0.0\n" {
		t.Fatalf("got %+v err %v", got, err)
	}
	if len(got.NotCarried) != 1 || !strings.Contains(got.NotCarried[0], "the spec has no place for them") {
		t.Errorf("what is left out must be said with the reason: %v", got.NotCarried)
	}
}

func TestRequestService_ExportFlowiOverlay_Given_a_request_not_open_or_a_refusal_Then_an_error_and_no_document(t *testing.T) {
	app, node, b := overlayApp(t)

	_, notOpen := app.Requests().ExportFlowiOverlay("r:C1:nothing", "vip")
	b.OverlayErr = errors.New("the collection keeps no spec")
	got, refused := app.Requests().ExportFlowiOverlay(node, "vip")

	if notOpen == nil || !strings.Contains(notOpen.Error(), "not open") {
		t.Errorf("not open: %v", notOpen)
	}
	if refused == nil || len(got.Documents) != 0 {
		t.Errorf("refused: %+v %v", got, refused)
	}
}

func TestRequestService_SaveSpecExport_Given_a_place_to_save_Then_the_file_is_written_and_a_cancel_or_a_failure_writes_nothing(t *testing.T) {
	app, _, _ := overlayApp(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "vip.pets.overlay.yaml")
	var offered string
	app.SetPickers(bridge.Pickers{Save: func(_, name string) (string, error) { offered = name; return target, nil }})

	path, err := app.Requests().SaveSpecExport("vip.pets.overlay.yaml", "overlay: 1.0.0\n")

	data, _ := os.ReadFile(target)
	if err != nil || path != target || string(data) != "overlay: 1.0.0\n" || offered != "vip.pets.overlay.yaml" {
		t.Fatalf("path %q err %v data %q offered %q", path, err, data, offered)
	}
	// Windows has no permission bits to look at: a file there is as private as the folder it is in.
	if info, _ := os.Stat(target); info == nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("an exported overlay is for the person who saved it: %v", info)
	}

	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", nil }})
	cancelled, cancelErr := app.Requests().SaveSpecExport("x.yaml", "text")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return filepath.Join(dir, "no", "such", "x.yaml"), nil }})
	_, writeErr := app.Requests().SaveSpecExport("x.yaml", "text")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", errors.New("the dialog failed") }})
	_, dialogErr := app.Requests().SaveSpecExport("x.yaml", "text")

	if cancelled != "" || cancelErr != nil {
		t.Errorf("cancelling is not an error: %q %v", cancelled, cancelErr)
	}
	if writeErr == nil || !strings.Contains(writeErr.Error(), "saving the OpenAPI Overlay") {
		t.Errorf("an unwritable file: %v", writeErr)
	}
	if dialogErr == nil {
		t.Error("a dialog that fails must say so")
	}
}

func TestRequestService_SaveSpecExport_Given_no_dialogs_Then_it_says_so(t *testing.T) {
	app, _, _ := overlayApp(t)

	path, err := app.Requests().SaveSpecExport("x.yaml", "text")

	if err == nil || path != "" {
		t.Errorf("path %q err %v", path, err)
	}
}

func TestRequestService_FlowiOverlayText_and_SaveFlowiOverlayText_Given_an_overlay_Then_the_file_is_read_and_a_save_says_nothing_or_why_not(t *testing.T) {
	app, node, b := overlayApp(t)
	b.OverlayFiles = map[string]string{"vip": "flowi_overlay: 1\n"}

	text, err := app.Requests().FlowiOverlayText(node, "vip")
	fresh, freshErr := app.Requests().FlowiOverlayText(node, "")
	saved := app.Requests().SaveFlowiOverlayText(node, "vip", "flowi_overlay: 1\nshared: []\n")
	b.OverlayErr = errors.New("the overlay sets a header twice")
	refused := app.Requests().SaveFlowiOverlayText(node, "vip", "bad")
	missing := app.Requests().SaveFlowiOverlayText("r:C1:nothing", "vip", "x")

	if err != nil || text != "flowi_overlay: 1\n" {
		t.Errorf("text %q err %v", text, err)
	}
	if freshErr != nil || !strings.Contains(fresh, "flowi_overlay") {
		t.Errorf("a new overlay starts from a template: %q %v", fresh, freshErr)
	}
	if saved != "" || b.OverlayFiles["vip"] != "flowi_overlay: 1\nshared: []\n" {
		t.Errorf("saved %q file %q", saved, b.OverlayFiles["vip"])
	}
	if !strings.Contains(refused, "sets a header twice") || b.OverlayFiles["vip"] == "bad" {
		t.Errorf("refused %q file %q", refused, b.OverlayFiles["vip"])
	}
	if !strings.Contains(missing, "not open") {
		t.Errorf("a request that is not open: %q", missing)
	}
}

func TestRequestService_DeleteFlowiOverlay_Given_an_overlay_Then_it_is_deleted_and_a_request_not_open_is_refused(t *testing.T) {
	app, node, b := overlayApp(t)

	err := app.Requests().DeleteFlowiOverlay(node, "vip")
	missing := app.Requests().DeleteFlowiOverlay("r:C1:nothing", "vip")

	if err != nil || !slices.Contains(b.CallLog(), "DeleteOverlay vip") {
		t.Errorf("err %v calls %v", err, b.CallLog())
	}
	if missing == nil || slices.Contains(b.CallLog(), "DeleteOverlay vip vip") {
		t.Errorf("missing: %v", missing)
	}
}

func TestRequestService_FlowiOverlayUses_Given_a_flow_that_names_the_overlay_Then_it_is_listed_and_a_request_not_open_is_refused(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{
		{Meta: model.Meta{ID: "F1", Name: "Checkout"}, Path: "checkout", Nodes: []model.Node{{ID: "a", Type: "request", Request: &model.RequestCall{Overlay: "vip"}}}},
		{Meta: model.Meta{ID: "F2", Name: "Other"}, Path: "other", Nodes: []model.Node{{ID: "a", Type: "request", Request: &model.RequestCall{Overlay: "slow"}}}},
	}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	uses, err := app.Requests().FlowiOverlayUses(v.Node, "vip")
	_, missing := app.Requests().FlowiOverlayUses("r:C1:nothing", "vip")

	if err != nil || !slices.Equal(uses, []string{"checkout"}) {
		t.Errorf("uses %v err %v", uses, err)
	}
	if missing == nil {
		t.Error("a request that is not open has no collection to look in")
	}
}
