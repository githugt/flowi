// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// The methods of this file are offered to the window and were not called by any test.

func TestHooksService_Given_an_open_editor_When_a_blueprint_is_added_and_the_editor_is_closed_Then_the_edit_is_gone(t *testing.T) {
	app, _, node := openSampleRequest(t)
	v, err := app.Hooks().Open(node)
	if err != nil {
		t.Fatal(err)
	}
	if v.Dirty || len(v.Blueprints) != len(blueprint.AddOns()) {
		t.Fatalf("view %+v", v)
	}

	app.Hooks().AddBlueprint(node, v.Blueprints[0].ID)
	added, err := app.Hooks().Open(node)
	app.Hooks().Close(node)
	app.Hooks().Close(node) // closing twice is what a fast second click does
	again, errAgain := app.Hooks().Open(node)

	if err != nil || !added.Dirty {
		t.Errorf("after adding: dirty %v err %v", added.Dirty, err)
	}
	if errAgain != nil || again.Dirty {
		t.Errorf("after closing and opening again: dirty %v err %v, want the unsaved step dropped", again.Dirty, errAgain)
	}
}

func TestHooksService_Given_no_open_editor_Then_saving_says_so(t *testing.T) {
	app, _, node := openSampleRequest(t)

	app.Hooks().AddBlueprint(node, "no-such-blueprint")

	for _, got := range []string{app.Hooks().Save(node), app.Hooks().SaveDroppingComments(node)} {
		if !strings.Contains(got, "not open") {
			t.Errorf("save said %q", got)
		}
	}
}

func TestHooksService_Given_an_edited_hook_When_saved_dropping_comments_Then_it_is_saved(t *testing.T) {
	app, b, node := openSampleRequest(t)
	v, err := app.Hooks().Open(node)
	if err != nil {
		t.Fatal(err)
	}
	app.Hooks().AddBlueprint(node, v.Blueprints[0].ID)

	got := app.Hooks().SaveDroppingComments(node)

	if got != "" || len(b.Saved) == 0 {
		t.Errorf("save said %q, saved %d", got, len(b.Saved))
	}
}

func TestCollectionService_VariableTable_Given_a_collection_Then_its_values_are_listed_and_an_unknown_one_is_refused(t *testing.T) {
	app, _ := checksApp(t)
	col := vmtest.SampleCollection().Manifest.ID

	got, err := app.Collection().VariableTable(string(col), "")
	_, errUnknown := app.Collection().VariableTable("no-such-collection", "")

	if err != nil {
		t.Errorf("table %+v: %v", got, err)
	}
	if errUnknown == nil || !strings.Contains(errUnknown.Error(), "not in the workspace") {
		t.Errorf("unknown collection: %v", errUnknown)
	}
}

func TestCollectionService_Given_a_replay_that_is_not_open_Then_cancel_and_dismiss_do_nothing(t *testing.T) {
	app, _ := checksApp(t)

	app.Collection().ReplayCancel("no-such-token")
	app.Collection().ReplayDismiss("no-such-token")
}

func TestRequestService_CompareDisk_Given_an_open_request_Then_it_answers_and_a_closed_one_is_refused(t *testing.T) {
	app, _, node := openSampleRequest(t)

	_, err := app.Requests().CompareDisk(node)
	_, errClosed := app.Requests().CompareDisk("r:no-such-node")

	if err != nil {
		t.Errorf("open request: %v", err)
	}
	if errClosed == nil || !strings.Contains(errClosed.Error(), "not open") {
		t.Errorf("closed request: %v", errClosed)
	}
}

func TestRequestService_OverlayYAML_Given_no_spec_support_Then_it_is_refused(t *testing.T) {
	reqs, v, _, _, _ := openLoginOptions(t)

	if _, err := reqs.OverlayYAML(v.Node, []int{0}); err == nil {
		t.Error("want an error without specs")
	}
}

func TestRunnerService_SaveK6_Given_a_picked_file_a_cancel_or_no_dialogs_Then_only_the_first_writes(t *testing.T) {
	app, _, _ := runShop(t)
	target := filepath.Join(t.TempDir(), "load.js")

	_, errNone := app.Run().SaveK6("load.js", "export default function () {}")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", nil }})
	cancelled, errCancel := app.Run().SaveK6("load.js", "x")
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return target, nil }})
	saved, err := app.Run().SaveK6("load.js", "export default function () {}")

	if errNone == nil {
		t.Error("saving without dialogs gave no error")
	}
	if cancelled != "" || errCancel != nil {
		t.Errorf("cancel: %q %v", cancelled, errCancel)
	}
	if data, rerr := os.ReadFile(target); err != nil || saved != target || rerr != nil || string(data) != "export default function () {}" {
		t.Errorf("saved %q %v, file %q %v", saved, err, data, rerr)
	}
}

func TestFlowService_SaveStandaloneArazzo_Given_no_dialogs_Then_it_is_refused(t *testing.T) {
	flows, v, _ := openTwoUnits(t)

	if path, err := flows.SaveStandaloneArazzo(v.Node); err == nil || path != "" {
		t.Errorf("path %q err %v", path, err)
	}
}

func TestImportService_SetOverlay_Given_an_overlay_file_that_is_not_there_When_previewed_Then_it_says_so(t *testing.T) {
	svc, _, _ := importFixture(t, flowi.ImportPlan{})
	svc.State()
	svc.SetKind("openapi")
	svc.SetPaste("openapi: 3.0.3\ninfo: {title: Shop, version: '1'}\npaths: {}\n")
	svc.SetOverlay(filepath.Join(t.TempDir(), "no-such.overlay.yaml"))

	svc.Preview()

	if got := svc.State(); !strings.Contains(got.Error, "no-such.overlay.yaml") {
		t.Errorf("error %q", got.Error)
	}
}

func TestImportService_SetActionAll_Given_duplicates_When_one_action_is_chosen_for_all_Then_each_has_it(t *testing.T) {
	svc, _, _ := importFixture(t, flowi.ImportPlan{Duplicates: []flowi.Duplicate{
		{Rel: "requests/a.req.yaml", Base: "a", BaseName: "A", Proposed: "scenario"},
		{Rel: "requests/b.req.yaml", Base: "b", BaseName: "B", Proposed: "version"},
	}})
	svc.State()
	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/a")
	svc.Preview()

	svc.SetActionAll("overwrite")

	got := svc.State().Duplicates
	if len(got) != 2 || got[0].Action != "overwrite" || got[1].Action != "overwrite" {
		t.Errorf("duplicates %+v", got)
	}
}

func TestRequestService_Given_a_gRPC_request_When_its_call_is_set_and_a_path_is_picked_without_dialogs_Then_it_holds_and_refuses(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: "R9", Name: "Rpc"}, Path: "rpc", File: "/c/requests/rpc.req.yaml", Default: "1",
		Versions: []model.RequestVersion{{Label: "1", GRPC: &model.GRPC{Server: "grpc://localhost:9"}}}})
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	node := requestRow(t, app.Workspace().Tree().Roots, "Rpc")
	if _, err := app.Requests().Open(node); err != nil {
		t.Fatal(err)
	}

	app.Requests().SetGRPC(node, model.GRPC{Server: "grpc://localhost:10", Method: "shop.Orders/Get"})
	v := requestNow(t, app, node)
	_, errPick := app.Requests().PickDataPath(node, false)

	if v.Current.GRPC == nil || v.Current.GRPC.Server != "grpc://localhost:10" || !v.Dirty {
		t.Errorf("grpc %+v dirty %v", v.Current.GRPC, v.Dirty)
	}
	if errPick == nil {
		t.Error("picking a file without dialogs gave no error")
	}
}
