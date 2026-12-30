// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// blueprintApp is an app over a collection with one flow blueprint and one hook blueprint of its own.
func blueprintApp(t *testing.T) (*bridge.App, *vmtest.Backend, *published, string) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Blueprints = []model.Blueprint{
		{Meta: model.Meta{ID: "B1", Name: "Login journey"}, Path: "login-journey", Params: []model.Param{{Name: "user", Default: "ann"}}},
		{Meta: model.Meta{ID: "H1", Name: "My checks"}, Path: "my-checks", Phase: "post", Body: model.Flow{Nodes: []model.Node{{ID: "s", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}}}}},
	}
	be := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(be, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, be, pub, string(c.Manifest.ID)
}

func noticeOf(pub *published) bridge.Notice {
	pub.mu.Lock()
	defer pub.mu.Unlock()
	n, _ := pub.last["notice"].(bridge.Notice)
	return n
}

func TestBlueprintsService_CreateFlow_Given_a_blueprint_and_values_Then_the_flow_is_made_and_the_window_is_asked_to_open_it(t *testing.T) {
	app, be, pub, col := blueprintApp(t)

	app.Blueprints().CreateFlow(col+"/B1", col, "journeys/login", map[string]string{"user": "bo"})

	if !slices.Contains(be.CallLog(), "NewFlowFromBlueprint B1 journeys/login user=bo") {
		t.Errorf("calls %v", be.CallLog())
	}
	if _, ok := pub.last["open"]; !ok {
		t.Errorf("the new flow was not opened: %v", pub.names)
	}
}

func TestBlueprintsService_CreateFlow_Given_a_blueprint_that_is_gone_Then_a_notice_says_so_and_nothing_is_made(t *testing.T) {
	app, be, pub, col := blueprintApp(t)

	app.Blueprints().CreateFlow(col+"/GONE", col, "journeys/login", nil)

	if n := noticeOf(pub); n.Level != "error" || !strings.Contains(n.Text, "gone") {
		t.Errorf("notice %+v", n)
	}
	if slices.ContainsFunc(be.CallLog(), func(c string) bool { return strings.HasPrefix(c, "NewFlowFromBlueprint") }) {
		t.Errorf("a flow was made from a blueprint that is gone: %v", be.CallLog())
	}
}

func TestBlueprintsService_CreateFlow_Given_the_library_refuses_Then_the_reason_is_a_notice_and_nothing_opens(t *testing.T) {
	app, be, pub, col := blueprintApp(t)
	be.NewErr = errors.New("a flow already has that path")

	app.Blueprints().CreateFlow(col+"/B1", col, "journeys/login", nil)

	if n := noticeOf(pub); n.Level != "error" || !strings.Contains(n.Text, "already has that path") {
		t.Errorf("notice %+v", n)
	}
	if _, opened := pub.last["open"]; opened {
		t.Error("a refused flow was opened")
	}
}

func TestBlueprintsService_Delete_Given_a_blueprint_Then_it_is_removed_and_a_failure_is_reported(t *testing.T) {
	app, be, pub, col := blueprintApp(t)

	app.Blueprints().Delete(col + "/B1")
	app.Blueprints().Delete(col + "/GONE")

	if !slices.Contains(be.CallLog(), "DeleteBlueprint B1") {
		t.Errorf("calls %v", be.CallLog())
	}
	if n := slices.Index(be.CallLog(), "DeleteBlueprint GONE"); n >= 0 {
		t.Errorf("something that is not there was deleted: %v", be.CallLog())
	}
	be.NewErr = errors.New("the file is read-only")

	app.Blueprints().Delete(col + "/H1")

	if n := noticeOf(pub); n.Level != "error" || !strings.Contains(n.Text, "read-only") {
		t.Errorf("a failed delete must say why: %+v", n)
	}
}

func TestBlueprintsService_Source_and_SaveSource_Given_a_blueprint_of_the_collection_Then_the_text_is_read_and_written(t *testing.T) {
	app, be, _, col := blueprintApp(t)
	be.BlueprintText = "nodes: []\n"

	text, err := app.Blueprints().Source(col + "/H1")
	problems, saveErr := app.Blueprints().SaveSource(col+"/H1", "nodes: [a]\n")

	if err != nil || text != "nodes: []\n" {
		t.Errorf("source %q err %v", text, err)
	}
	if saveErr != nil || problems != "" || be.BlueprintText != "nodes: [a]\n" {
		t.Errorf("save: problems %q err %v stored %q", problems, saveErr, be.BlueprintText)
	}
}

func TestBlueprintsService_SaveSource_Given_text_with_errors_Then_nothing_is_written_and_the_problems_come_back(t *testing.T) {
	app, be, _, col := blueprintApp(t)
	be.BlueprintText = "nodes: []\n"
	be.BlueprintDiags = diag.List{diag.New(diag.CodeBlueprintParamName, diag.Location{}, map[string]string{"name": "user name"})}

	problems, err := app.Blueprints().SaveSource(col+"/H1", "broken")

	if err != nil || problems == "" {
		t.Errorf("problems %q err %v", problems, err)
	}
	if be.BlueprintText != "nodes: []\n" {
		t.Errorf("text with errors was written: %q", be.BlueprintText)
	}
}

func TestBlueprintsService_Source_Given_a_built_in_or_a_blueprint_that_is_gone_Then_it_cannot_be_edited(t *testing.T) {
	app, be, _, col := blueprintApp(t)
	builtIn := ""
	for _, b := range app.Blueprints().State().Blueprints {
		if b.BuiltIn {
			builtIn = b.Key
			break
		}
	}
	if builtIn == "" {
		t.Fatal("no built-in blueprint is listed")
	}

	for name, key := range map[string]string{"a built-in": builtIn, "one that is gone": col + "/GONE"} {
		_, srcErr := app.Blueprints().Source(key)
		_, saveErr := app.Blueprints().SaveSource(key, "x")

		if srcErr == nil || saveErr == nil || !strings.Contains(srcErr.Error(), "cannot be edited") {
			t.Errorf("%s: source %v save %v", name, srcErr, saveErr)
		}
	}
	if be.BlueprintText != "" {
		t.Errorf("a built-in was written: %q", be.BlueprintText)
	}
}

func TestBlueprintsService_New_Given_a_name_Then_a_hook_blueprint_with_one_step_is_made_and_its_key_returned(t *testing.T) {
	app, be, _, col := blueprintApp(t)

	key, err := app.Blueprints().New(col, "  My Checks 2 ", "post")

	if err != nil || key != col+"/new" {
		t.Fatalf("key %q err %v", key, err)
	}
	if !slices.Contains(be.CallLog(), "CreateHookBlueprint "+col+" my-checks-2 My Checks 2 post 1") {
		t.Errorf("calls %v", be.CallLog())
	}
}

func TestBlueprintsService_New_Given_a_blank_name_or_a_refusal_Then_an_error_and_nothing_is_made(t *testing.T) {
	app, be, _, col := blueprintApp(t)

	_, blank := app.Blueprints().New(col, "   ", "post")
	be.NewErr = errors.New("that name is taken")
	_, refused := app.Blueprints().New(col, "Taken", "pre")

	if blank == nil || !strings.Contains(blank.Error(), "needs a name") {
		t.Errorf("blank: %v", blank)
	}
	if refused == nil || !strings.Contains(refused.Error(), "name is taken") {
		t.Errorf("refused: %v", refused)
	}
}

func TestBlueprintsService_Customize_Given_a_built_in_default_Then_the_collection_gets_its_own_copy(t *testing.T) {
	app, be, _, col := blueprintApp(t)

	key, err := app.Blueprints().Customize("built-in/http-write-post", col)

	if err != nil || key != col+"/http-write-post" {
		t.Fatalf("key %q err %v", key, err)
	}
	if !slices.Contains(be.CallLog(), "CustomizeDefault "+col+" http-write post") {
		t.Errorf("calls %v", be.CallLog())
	}
}

func TestBlueprintsService_Customize_Given_a_key_that_is_not_a_built_in_default_Then_it_is_refused(t *testing.T) {
	app, be, _, col := blueprintApp(t)

	for _, key := range []string{"built-in/http-write", "somewhere/B1", ""} {
		_, err := app.Blueprints().Customize(key, col)

		if err == nil || !strings.Contains(err.Error(), "not a built-in blueprint") {
			t.Errorf("%q: %v", key, err)
		}
	}
	if slices.ContainsFunc(be.CallLog(), func(c string) bool { return strings.HasPrefix(c, "CustomizeDefault") }) {
		t.Errorf("a copy was made for a key that is no default: %v", be.CallLog())
	}
}

func TestBlueprintsService_UseAsDefault_Given_a_flow_blueprint_Then_it_is_refused_with_a_notice_and_a_hook_blueprint_says_what_new_requests_do(t *testing.T) {
	app, _, pub, col := blueprintApp(t)

	app.Blueprints().UseAsDefault(col + "/B1")
	refused := noticeOf(pub)
	app.Blueprints().UseAsDefault(col + "/H1")
	done := noticeOf(pub)

	if refused.Level != "error" {
		t.Errorf("a flow cannot be what new requests start with: %+v", refused)
	}
	if done.Level != "info" || !strings.Contains(done.Text, "New requests now start with these hooks") {
		t.Errorf("notice %+v", done)
	}
}
