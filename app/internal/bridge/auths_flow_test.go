// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func flowAuthFixture(t *testing.T, trial engine.FlowAuthTrial) (*bridge.App, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = append(c.Flows, model.Flow{Meta: model.Meta{ID: "F9", Name: "Sign in"}, Path: "auth/sign-in"})
	c.Auths = []model.NamedAuth{{Meta: model.Meta{ID: "A9", Name: "session"},
		Auth: model.Auth{Type: model.AuthFlow, Params: []model.KeyValue{{Key: "flow", Value: "auth/sign-in"}, {Key: "value", Value: "Bearer {{outputs.token}}"}}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, FlowTrial: trial}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	return app, b
}

// Before: n/a. A flow authentication is a scheme of its own in the form, and the form names the flows the collection has.
func TestAuthsService_State_Given_a_flow_authentication_Then_it_has_a_label_and_its_fields_list_the_collections_flows(t *testing.T) {
	app, _ := flowAuthFixture(t, engine.FlowAuthTrial{})

	v := app.Auths().State()

	a := v.Auths[0]
	if a.Scheme != "scheme:flow" || !strings.HasPrefix(a.SchemeLabel, "Flow") || len(v.Forms["scheme:flow"]) != 7 {
		t.Fatalf("auth %+v", a)
	}
	if !strings.Contains(a.Fields[0].Help, "auth/sign-in") {
		t.Fatalf("the flow field does not name the flows: %q", a.Fields[0].Help)
	}
}

// Before: n/a. "Try it" runs the saved flow authentication and reports what it would send, masked.
func TestAuthsService_Try_Given_a_flow_authentication_When_tried_Then_the_backend_runs_it_and_the_result_comes_back_masked(t *testing.T) {
	exp := time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
	app, b := flowAuthFixture(t, engine.FlowAuthTrial{OK: true, Detail: "signed in", Expires: exp, Items: []engine.FlowAuthItem{{Where: "header", Name: "Authorization", Value: "Bearer ••••"}}})
	key := app.Auths().State().Auths[0].Key

	got, err := app.Auths().Try(key, "")

	if err != nil || !got.OK || len(got.Items) != 1 || got.Items[0].Value != "Bearer ••••" || got.Expires != exp.Format(time.RFC3339) || !b.Called("TryFlowAuth") {
		t.Fatalf("trial %+v err %v", got, err)
	}
	if _, err := app.Auths().Try("nope/nope", ""); err == nil {
		t.Fatal("an unknown authentication was tried")
	}
}

func TestAuthsService_Status_Given_a_tested_authentication_Then_its_status_says_how_long_the_sign_in_lasts(t *testing.T) {
	// Before: n/a. The list said nothing about whether a sign-in worked.
	app, _ := flowAuthFixture(t, engine.FlowAuthTrial{OK: true, Expires: time.Now().Add(42*time.Minute + 20*time.Second)})
	key := app.Auths().State().Auths[0].Key
	before := app.Auths().Status()

	if _, err := app.Auths().Try(key, ""); err != nil {
		t.Fatal(err)
	}
	after := app.Auths().Status()

	if len(before) != 1 || before[0].Text != "not tested" || len(after) != 1 || after[0].State != "ok" || after[0].Text != "token good for 42 min" {
		t.Fatalf("status before %+v after %+v", before, after)
	}
}
