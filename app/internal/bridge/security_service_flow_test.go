// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: n/a. There was no security check page.

func TestSecurityService_Given_a_protected_environment_and_a_finding_Then_it_is_not_offered_and_the_report_says_what_was_sent(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Environments = []model.Environment{{Name: "staging"}, {Name: "prod", Protected: true}}
	b := &vmtest.Backend{
		Cols:         []model.Collection{c},
		SecurityList: []flowi.SecurityRequest{{ID: "R1", Path: "orders", Method: "GET", URL: "{{env.base_url}}/orders?a=1"}},
		SecurityFound: &flowi.SecurityResult{Cells: []secprobe.Cell{{Check: secprobe.NoToken, Verdict: secprobe.Open, Why: "It answered 200 without the token.",
			Finding: &secprobe.Finding{Title: "it answers without a token", Sent: "GET /orders", Got: "200 OK", Remove: []string{"Authorization"}}}}},
	}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	s := app.Security()

	// Act
	cols := s.Collections()
	_, early := s.Report("R1", "token", "GET /orders", "why")
	row, err := s.Check(t.Context(), bridge.SecurityAsk{Collection: string(c.Manifest.ID), Env: "staging", Checks: []string{"token"}}, "R1")
	report, reportErr := s.Report("R1", "token", "GET /orders", row.Cells[0].Why)

	// Assert
	if len(cols) != 1 || !slices.Equal(cols[0].Envs, []string{"staging"}) || !slices.Equal(cols[0].Protected, []string{"prod"}) || cols[0].Requests[0].Address != "/orders" {
		t.Errorf("collections %+v", cols)
	}
	if early == nil || err != nil || reportErr != nil || !row.Cells[0].CanKeep {
		t.Fatalf("early %v, check %v, report %v, row %+v", early, err, reportErr, row)
	}
	if !strings.Contains(report, "## GET /orders: it answers without a token") || !strings.Contains(report, "Check: No token") || !strings.Contains(report, "200 OK") {
		t.Errorf("report %q", report)
	}
}
