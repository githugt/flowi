// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"net/http/httptest"
	"testing"

	"github.com/githugt/flowi/lib/examples/demoserver"
)

// Before: the draft flow was only checked against a fake backend, which accepts any flow; the real library validates it.
// A collection of two real requests is run from its row, kept as a flow, and the flow is run from its own row.
func TestRunner_integration_Given_a_collection_of_two_requests_When_run_and_kept_Then_the_real_flow_runs_here_and_again_from_the_saved_flow(t *testing.T) {
	// Arrange
	srv := httptest.NewServer(demoserver.Handler(demoserver.Options{Password: "demo"}))
	t.Cleanup(srv.Close)
	app, events, ws := emptyWorkspace(t)
	var nodes []string
	for _, path := range []string{"/v1/config", "/v1/config"} {
		if _, err := app.Workspace().NewScratchFrom("url", srv.URL+path); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range app.Welcome().Home().Drafts {
		nodes = append(nodes, d.Node)
	}
	row := app.Workspace().NewPlaceCollection("Shop")
	if row == "" || !app.Requests().Keep(nodes) {
		t.Fatalf("no collection or edits: %v", events.last["notice"])
	}
	for _, n := range nodes {
		app.Requests().Close(n)
	}
	app.Workspace().SaveDrafts(nodes, row)

	// Act
	opened, err := app.Run().Open(row, "")
	ran, runErr := ended(app)(app.Run().Start(false))
	kept, keepErr := app.Run().SaveAsFlow("Shop smoke")

	// Assert
	if err != nil || opened.Ticked != 2 || runErr != nil {
		t.Fatalf("open %+v %v, run %v", opened.Ticked, err, runErr)
	}
	if ran.Phase != "finished" || ran.Result == nil || ran.Result.Done != 2 || ran.Result.Total != 2 || ran.Notice != "" {
		t.Fatalf("result %+v notice %q rows %+v", ran.Result, ran.Notice, ran.Groups)
	}
	if keepErr != nil || !kept.Kept.Saved || kept.Notice != "" {
		t.Fatalf("kept %+v notice %q err %v", kept.Kept, kept.Notice, keepErr)
	}
	flows := ws.Collections().List()
	var flowRow string
	for _, c := range flows {
		for _, f := range c.Flows {
			if f.Path == "shop-smoke" && len(f.Nodes) == 2 {
				flowRow = kept.Kept.Node
			}
		}
	}
	if flowRow == "" {
		t.Fatalf("the flow was not written: %+v", flows)
	}
	again, err := app.Run().Open(flowRow, "")
	if err != nil || again.Scope != "flow" || again.Ticked != 2 {
		t.Fatalf("flow window %+v %v", again.Ticked, err)
	}
	second, err := ended(app)(app.Run().Start(false))
	if err != nil || second.Result == nil || second.Result.Done != 2 || second.Notice != "" {
		t.Fatalf("flow run %+v notice %q err %v", second.Result, second.Notice, err)
	}
}
