// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestWorkspaceService_Tree_should_list_collections_with_their_flows(t *testing.T) {
	app, pub := fixture(t)

	app.Start(t.Context())
	tree := app.Workspace().Tree()

	flow, ok := findNode(tree.Roots, "flow")
	if !ok || flow.Label != "signup" {
		t.Fatalf("no flow node in %+v", tree.Roots)
	}
	if !slices.Contains(pub.names, "workspace") {
		t.Fatalf("no workspace event, got %v", pub.names)
	}
}

func TestWorkspaceService_Menu_should_offer_what_applies_to_the_row(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	menu := app.Workspace().Menu([]string{req.ID})

	var actions []string
	for _, e := range menu {
		actions = append(actions, e.Action)
	}
	// Rename used to ask for the whole path ("auth/login") under the title
	// "Rename / move", yet could not move to another collection. It now asks
	// for the name, and Move to… does the moving.
	// Delete asks nothing: the request goes to the trash and a toast offers Undo.
	if strings.Join(actions, ",") != "open,duplicate,rename,move,labels,delete" {
		t.Fatalf("menu %v", actions)
	}
	if menu[2].Prompt == nil || menu[2].Prompt.Initial != "login" || menu[3].Dialog != "move" || menu[4].Dialog != "labels" || menu[5].Confirm != "" {
		t.Fatalf("prompt %+v, move %+v, labels %+v, confirm %q", menu[2].Prompt, menu[3], menu[4], menu[5].Confirm)
	}
}

func TestWorkspaceService_Do_newRequest_should_create_it_and_ask_to_open_it(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().Do("newRequest", []string{coll.ID}, "health-check", "")

	if opened, _ := pub.last["open"].(string); opened == "" {
		t.Fatalf("no open event; events %v", pub.names)
	}
}

func TestWorkspaceService_NewIn_and_NewScratchRequest_should_create_and_ask_to_open(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	coll := app.Workspace().Tree().Roots[0]

	app.Workspace().NewScratchRequest()
	scratch, _ := pub.last["open"].(string)
	app.Workspace().NewIn("flow", coll.ID, "journeys/signup", "")
	flow, _ := pub.last["open"].(string)

	if scratch == "" || flow == "" || scratch == flow {
		t.Fatalf("opened %q then %q", scratch, flow)
	}
}

func TestWorkspaceService_NewIn_Given_no_collection_Then_a_message_or_gRPC_draft_opens_in_Scratch(t *testing.T) {
	for _, tc := range []struct{ kind, protocol string }{
		{"async", "mqtt"},
		{"grpc", ""},
	} {
		app, pub := fixture(t)
		app.Start(t.Context())

		app.Workspace().NewIn(tc.kind, "", "", tc.protocol)
		opened, _ := pub.last["open"].(string)

		if opened == "" {
			t.Fatalf("%s: nothing opened", tc.kind)
		}
	}
}

func TestWorkspaceService_Location_should_say_where_the_collection_of_a_node_lives(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	got := app.Workspace().Location(req.ID)
	none := app.Workspace().Location("screen:welcome")

	if got.Name == "" || got.Scratch || none.Name != "" {
		t.Fatalf("location %+v, of a screen %+v", got, none)
	}
}

func TestWorkspaceService_Reorder_should_keep_the_order_of_a_folder_and_show_it_in_the_tree(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	group, _ := findNode(app.Workspace().Tree().Roots, "requests")

	app.Workspace().Reorder(group.ID, []string{"verify", "login"}, false)

	if !b.Called("SetFolderOrder requests verify,login") {
		t.Fatal("the order was not set")
	}
}

func TestWorkspaceService_Reorder_Given_a_row_that_is_not_a_folder_Then_says_so(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	app.Workspace().Reorder(req.ID, []string{"x"}, false)

	n, ok := pub.last["notice"].(bridge.Notice)
	if !ok || n.Level != "error" {
		t.Fatalf("notice %+v", pub.last["notice"])
	}
}

func TestWorkspaceService_EnvironmentOffers_and_ImportEnvironments_should_copy_what_the_workspace_lacks(t *testing.T) {
	c := vmtest.SampleCollection() // the workspace has staging and local
	shipped := []model.Environment{
		{Meta: model.Meta{Name: "staging"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://other"}}},
		{Meta: model.Meta{Name: "qa"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://qa"}, {Name: "password", Secret: true}}},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, CollEnvs: map[model.ID][]model.Environment{"C1": shipped}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	ws := app.Workspace()

	offers := ws.EnvironmentOffers()
	added, err := ws.ImportEnvironments("C1")

	if len(offers) != 1 || offers[0].Collection != "C1" || !slices.Equal(offers[0].Environments, []string{"qa"}) {
		t.Fatalf("offers %+v", offers)
	}
	if err != nil || !slices.Equal(added, []string{"qa"}) {
		t.Fatalf("added %v, err %v", added, err)
	}
	if len(b.SavedEnvs) != 1 || b.SavedEnvs[0].File != "/d/qa.yaml" || !slices.Equal(b.SavedEnvs[0].Vars, shipped[1].Vars) {
		t.Fatalf("saved %+v", b.SavedEnvs)
	}
}

func TestWorkspaceService_ImportEnvironments_should_keep_colour_base_and_kinds(t *testing.T) {
	// Before: only names, values and the secret flag were copied: a shipped prod lost its colour, its base and its numbers.
	c := vmtest.SampleCollection()
	shipped := []model.Environment{
		// The child is listed first: it must still be written after its base.
		{Meta: model.Meta{Name: "prod"}, Colour: "red", Extends: "base", Vars: []model.EnvVar{{Name: "retries", Value: "3", Kind: model.VarNumber}}},
		{Meta: model.Meta{Name: "base"}, Vars: []model.EnvVar{{Name: "host", Value: "h"}}},
		{Meta: model.Meta{Name: "orphan"}, Extends: "missing"},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}, CollEnvs: map[model.ID][]model.Environment{"C1": shipped}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	added, err := app.Workspace().ImportEnvironments("C1")

	if err != nil || !slices.Equal(added, []string{"base", "orphan", "prod"}) {
		t.Fatalf("added %v, err %v", added, err)
	}
	got := map[string]model.Environment{}
	for _, e := range b.SavedEnvs {
		got[e.Name] = e
	}
	if got["prod"].Colour != "red" || got["prod"].Extends != "base" || got["prod"].Vars[0].Kind != model.VarNumber {
		t.Fatalf("prod %+v", got["prod"])
	}
	if got["orphan"].Extends != "" {
		t.Fatalf("orphan keeps a base that does not exist: %+v", got["orphan"])
	}
}
