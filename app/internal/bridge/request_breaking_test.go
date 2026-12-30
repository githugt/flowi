// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// breakingBackend answers the impact of the edited request with another report than the saved one.
type breakingBackend struct {
	*vmtest.Backend
	edited analysis.Report
}

func (b breakingBackend) ImpactOfDraft(flowi.RequestTarget, model.Request) (analysis.Report, diag.List, error) {
	return b.edited, nil, nil
}

func stepUsing(node string, s analysis.Status) analysis.Consumer {
	return analysis.Consumer{Kind: analysis.KindNode, File: "flows/signup.flow.yaml", Flow: "signup", Node: node, Version: "1", Status: s, Reason: "the field is gone"}
}

func TestRequestService_BreakingChanges_Given_an_edit_that_breaks_a_step_that_works_today_Then_the_window_gets_one_line_for_it(t *testing.T) {
	// Arrange
	inner := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()},
		ImpactReport: analysis.Report{Versions: []analysis.VersionUsage{{Version: "1", Consumers: []analysis.Consumer{stepUsing("a", analysis.Compatible)}}}}}
	b := breakingBackend{Backend: inner, edited: analysis.Report{Versions: []analysis.VersionUsage{{Version: "1", Consumers: []analysis.Consumer{stepUsing("a", analysis.Broken)}}}}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	lines := app.Requests().BreakingChanges(v.Node)

	// Assert
	if len(lines) != 1 || !strings.Contains(lines[0], "node a") {
		t.Fatalf("lines %q", lines)
	}
}

func TestRequestService_BreakingChanges_Given_nothing_breaks_or_the_request_is_not_open_Then_the_list_is_empty_not_null(t *testing.T) {
	reqs, v, _, _ := openLogin(t)

	none := reqs.BreakingChanges(v.Node)
	gone := reqs.BreakingChanges("r:C1:nothing")

	if none == nil || len(none) != 0 || gone == nil || len(gone) != 0 {
		t.Fatalf("none %#v gone %#v", none, gone)
	}
}
