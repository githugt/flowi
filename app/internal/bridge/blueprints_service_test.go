// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// blueprintApp is the sample collection with one flow template ("B1", asks for a user) and one hook blueprint ("B2").
func blueprintApp(t *testing.T) (*bridge.App, *vmtest.Backend, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Blueprints = []model.Blueprint{
		{Meta: model.Meta{ID: "B1", Name: "Login journey"}, Path: "login-journey", Params: []model.Param{{Name: "user", Default: "ann"}}},
		{Meta: model.Meta{ID: "B2", Name: "Trace id"}, Path: "trace-id", Phase: "post", Body: model.Flow{Nodes: []model.Node{{ID: "log", Type: "log"}}}},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, BlueprintText: "name: Login journey\n"}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	return app, b, pub
}

func TestBlueprintsService_CreateFlow_Given_a_template_and_values_Then_the_flow_is_made_with_them_and_opened(t *testing.T) {
	app, b, pub := blueprintApp(t)

	app.Blueprints().CreateFlow("C1/B1", "C1", "journeys/login", map[string]string{"user": "bob"})

	if opened, _ := pub.last["open"].(string); opened == "" || !b.Called("NewFlowFromBlueprint B1 journeys/login user=bob") {
		t.Fatalf("open %q, calls %v", opened, b.CallLog())
	}
}

func TestBlueprintsService_CreateFlow_Given_a_blueprint_that_is_gone_or_a_refusal_Then_an_error_notice_says_so(t *testing.T) {
	app, b, pub := blueprintApp(t)

	app.Blueprints().CreateFlow("C1/nope", "C1", "x", nil)
	gone, _ := pub.last["notice"].(bridge.Notice)
	b.NewErr = errors.New("a flow is at that path already")
	app.Blueprints().CreateFlow("C1/B1", "C1", "x", nil)
	refused, _ := pub.last["notice"].(bridge.Notice)

	if gone.Level != "error" || !strings.Contains(gone.Text, "gone") {
		t.Fatalf("gone: %+v", gone)
	}
	if refused.Level != "error" || !strings.Contains(refused.Text, "already") {
		t.Fatalf("refused: %+v", refused)
	}
	if _, opened := pub.last["open"]; opened {
		t.Fatal("a flow that was not made was opened")
	}
}

func TestBlueprintsService_SaveSource_Given_valid_text_Then_it_is_stored_and_Given_problems_Then_they_come_back_and_nothing_is_stored(t *testing.T) {
	// Arrange
	app, b, _ := blueprintApp(t)

	// Act
	saved, err := app.Blueprints().SaveSource("C1/B1", "name: Renamed\n")
	b.BlueprintDiags = diag.List{{Code: diag.CodeFileUnreadable, Severity: diag.SeverityError, Args: map[string]string{"name": "login-journey", "detail": "the step log has no value"}}}
	problems, err2 := app.Blueprints().SaveSource("C1/B1", "name: Broken\n")

	// Assert
	if saved != "" || err != nil || b.BlueprintText != "name: Renamed\n" {
		t.Fatalf("saved %q err %v text %q", saved, err, b.BlueprintText)
	}
	if err2 != nil || !strings.Contains(problems, "the step log has no value") {
		t.Fatalf("problems %q err %v", problems, err2)
	}
	if b.BlueprintText != "name: Renamed\n" {
		t.Fatalf("text with errors was stored: %q", b.BlueprintText)
	}
}

func TestBlueprintsService_SaveSource_and_Source_Given_a_built_in_or_missing_blueprint_Then_it_is_refused(t *testing.T) {
	app, b, _ := blueprintApp(t)
	builtIn := ""
	for _, bp := range app.Blueprints().State().Blueprints {
		if bp.BuiltIn {
			builtIn = bp.Key
			break
		}
	}

	_, saveBuiltIn := app.Blueprints().SaveSource(builtIn, "x")
	_, saveMissing := app.Blueprints().SaveSource("C1/nope", "x")
	_, readBuiltIn := app.Blueprints().Source(builtIn)

	if builtIn == "" {
		t.Fatal("no built-in blueprint is listed")
	}
	for name, err := range map[string]error{"save built-in": saveBuiltIn, "save missing": saveMissing, "read built-in": readBuiltIn} {
		if err == nil || !strings.Contains(err.Error(), "cannot be edited") {
			t.Errorf("%s: err %v", name, err)
		}
	}
	if b.Called("SaveBlueprintSource " + builtIn) {
		t.Error("the library was asked to write a built-in blueprint")
	}
}

func TestBlueprintsService_Customize_Given_a_built_in_default_Then_the_collection_gets_its_own_copy_once(t *testing.T) {
	// Arrange
	app, b, _ := blueprintApp(t)

	// Act
	key, err := app.Blueprints().Customize("built-in/http-post", "C1")

	// Assert
	if err != nil || key != "C1/http-post" || !b.Called("CustomizeDefault C1 http post") {
		t.Fatalf("key %q err %v calls %v", key, err, b.CallLog())
	}
}

func TestBlueprintsService_Customize_Given_a_key_that_is_not_a_built_in_default_Then_it_is_refused(t *testing.T) {
	app, b, _ := blueprintApp(t)

	_, err := app.Blueprints().Customize("C1/B1", "C1")

	if err == nil || !strings.Contains(err.Error(), "not a built-in") || callContains(b, "CustomizeDefault") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
}

func TestBlueprintsService_UseAsDefault_Given_a_hook_blueprint_Then_new_requests_start_with_it_and_the_person_is_told(t *testing.T) {
	app, b, pub := blueprintApp(t)

	app.Blueprints().UseAsDefault("C1/B2")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "info" || !strings.Contains(notice.Text, "New requests now start with these hooks") {
		t.Fatalf("notice %+v", notice)
	}
	if !callContains(b, "SetUserSetting requests.seed_blueprint=") || !strings.Contains(strings.Join(b.CallLog(), "\n"), "trace-id") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestBlueprintsService_UseAsDefault_Given_a_flow_template_Then_it_is_refused_with_the_reason(t *testing.T) {
	app, b, pub := blueprintApp(t)

	app.Blueprints().UseAsDefault("C1/B1")

	notice, _ := pub.last["notice"].(bridge.Notice)
	if notice.Level != "error" || !strings.Contains(notice.Text, "only a blueprint of hooks") || callContains(b, "SetUserSetting requests.seed_blueprint") {
		t.Fatalf("notice %+v calls %v", notice, b.CallLog())
	}
}

func TestBlueprintsService_UseAsDefault_Given_an_unknown_blueprint_Then_nothing_happens(t *testing.T) {
	app, b, pub := blueprintApp(t)

	app.Blueprints().UseAsDefault("C1/nope")

	if _, noticed := pub.last["notice"]; noticed || callContains(b, "SetUserSetting") {
		t.Fatalf("notice %v calls %v", pub.last["notice"], b.CallLog())
	}
}

func TestBlueprintsService_Customize_Given_the_collection_already_has_its_copy_Then_that_one_is_returned_and_none_is_made(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Blueprints = []model.Blueprint{{Meta: model.Meta{ID: "D1", Name: "HTTP post"}, Path: flowi.DefaultBlueprintPath("http", "post"), Body: model.Flow{Nodes: []model.Node{{ID: "log", Type: "log"}}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	key, err := app.Blueprints().Customize("built-in/http-post", "C1")

	if err != nil || key != "C1/D1" || callContains(b, "CustomizeDefault") {
		t.Fatalf("key %q err %v calls %v", key, err, b.CallLog())
	}
}
