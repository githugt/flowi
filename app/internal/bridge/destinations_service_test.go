// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// memoryDestinations keeps what the screen saves, and answers a test send as told.
type memoryDestinations struct {
	saved  map[string][]model.Destination
	opts   flowi.SaveOptions
	err    error
	tested flowi.DestinationTest
	env    string // the environment the last test was sent in
}

func (m *memoryDestinations) SetDestinations(id model.ID, d []model.Destination, o flowi.SaveOptions) error {
	if m.saved == nil {
		m.saved = map[string][]model.Destination{}
	}
	m.saved[string(id)], m.opts = d, o
	return m.err
}

func (m *memoryDestinations) TestDestination(_ context.Context, _ model.ID, _, env string) (flowi.DestinationTest, error) {
	m.env = env
	return m.tested, m.err
}

func destinationsFixture(t *testing.T, mem *memoryDestinations) *bridge.App {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Manifest.Destinations = []model.Destination{
		{Name: "on-call", Kind: model.DestPagerDuty, Key: "{{secret.pd_key}}"},
		{Name: "bad", Kind: model.DestSlack, URL: "https://hooks.example/fake-token"},
	}
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Nightly"}, Path: "nightly", File: "/c/flows/nightly.arazzo.yaml", Nodes: []model.Node{
		{ID: "tell", Name: "Page the team", Type: "report", Params: []model.Field{{Key: "destination", Value: "on-call"}}},
	}}}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithDestinations(mem))
	app.Start(t.Context())
	return app
}

// Before: n/a. There was no screen for the places a report goes.
func TestDestinationsService_State_Given_a_collection_with_destinations_Then_each_lists_its_uses_and_a_warning_for_a_written_out_credential(t *testing.T) {
	app := destinationsFixture(t, &memoryDestinations{})

	v := app.Destinations().State()

	if len(v.Scopes) != 1 || len(v.Scopes[0].Destinations) != 2 || len(v.Kinds) != 7 {
		t.Fatalf("view %+v", v)
	}
	onCall, bad := v.Scopes[0].Destinations[0], v.Scopes[0].Destinations[1]
	if len(onCall.Uses) != 1 || onCall.Uses[0] != "nightly (Page the team (tell))" || onCall.Note != "" {
		t.Errorf("on-call %+v", onCall)
	}
	if bad.Note == "" || strings.Contains(bad.Note, "fake-token") {
		t.Errorf("a literal address should be flagged without repeating it: %q", bad.Note)
	}
}

func TestDestinationsService_Save_Given_rows_Then_names_are_trimmed_and_the_library_gets_the_collection_and_the_rows(t *testing.T) {
	mem := &memoryDestinations{}
	app := destinationsFixture(t, mem)

	confirm, err := app.Destinations().Save("C1", []bridge.DestinationView{{Name: " team ", Kind: "slack", URL: " {{secret.hook}} "}}, false)

	if err != nil || confirm {
		t.Fatalf("confirm %v err %v", confirm, err)
	}
	got := mem.saved["C1"]
	if len(got) != 1 || got[0].Name != "team" || got[0].URL != "{{secret.hook}}" || mem.opts.DropComments {
		t.Fatalf("saved %+v opts %+v", got, mem.opts)
	}
}

func TestDestinationsService_Save_Given_a_file_with_comments_Then_it_asks_before_dropping_them_and_writes_when_told(t *testing.T) {
	// Before: n/a. Writing flowi.yaml again drops its comments, so the screen asks first.
	mem := &memoryDestinations{err: diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{File: "/c/flowi.yaml"}, map[string]string{"file": "flowi.yaml"})}.Err()}
	app := destinationsFixture(t, mem)

	confirm, err := app.Destinations().Save("C1", nil, false)

	if err != nil || !confirm {
		t.Fatalf("confirm %v err %v", confirm, err)
	}
	mem.err = nil
	if confirm, err = app.Destinations().Save("C1", nil, true); err != nil || confirm || !mem.opts.DropComments {
		t.Fatalf("confirm %v err %v opts %+v", confirm, err, mem.opts)
	}
}

func TestDestinationsService_Save_Given_a_refusal_Then_the_reason_comes_back_as_the_error(t *testing.T) {
	app := destinationsFixture(t, &memoryDestinations{err: errors.New("on-call: a PagerDuty destination needs a routing key")})

	_, err := app.Destinations().Save("C1", []bridge.DestinationView{{Name: "on-call", Kind: "pagerduty"}}, false)

	if err == nil || !strings.Contains(err.Error(), "routing key") {
		t.Fatalf("err %v", err)
	}
}

func TestDestinationsService_Test_Given_a_send_that_was_refused_Then_the_problem_is_shown_and_given_one_that_worked_it_says_sent(t *testing.T) {
	mem := &memoryDestinations{tested: flowi.DestinationTest{Problem: "the receiver answered 403"}}
	app := destinationsFixture(t, mem)

	refused := app.Destinations().Test("C1", "on-call")
	mem.tested = flowi.DestinationTest{Sent: true}
	sent := app.Destinations().Test("C1", "on-call")

	if refused.Sent || refused.Problem != "the receiver answered 403" || !sent.Sent {
		t.Fatalf("refused %+v sent %+v", refused, sent)
	}
}

// Before: Test read secrets in no environment, so a destination whose address or header is a secret stored for the
// environment in use said the secret was undefined.
func TestDestinationsService_Test_Given_a_selected_environment_Then_the_message_is_sent_in_it(t *testing.T) {
	mem := &memoryDestinations{tested: flowi.DestinationTest{Sent: true}}
	app := destinationsFixture(t, mem)
	app.Workspace().SelectEnvironment("staging")

	app.Destinations().Test("C1", "on-call")

	if mem.env != "staging" {
		t.Fatalf("env %q", mem.env)
	}
}

func TestDestinationsService_Given_an_app_built_without_destinations_Then_saving_and_testing_say_so_instead_of_panicking(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	_, err := app.Destinations().Save("C1", nil, false)
	got := app.Destinations().Test("C1", "x")

	if err == nil || got.Sent || got.Problem == "" {
		t.Fatalf("err %v test %+v", err, got)
	}
}

// Before: a test's answer was shown once and forgotten when the screen was closed.
func TestDestinationsService_Test_Given_a_test_was_sent_When_the_screen_is_read_again_Then_it_says_how_it_went(t *testing.T) {
	app := destinationsFixture(t, &memoryDestinations{tested: flowi.DestinationTest{Sent: true}})

	app.Destinations().Test("C1", "on-call")
	rows := app.Destinations().State().Scopes[0].Destinations

	if rows[0].LastTest == nil || !rows[0].LastTest.Sent || rows[1].LastTest != nil || rows[0].Flows != 1 {
		t.Errorf("rows %+v", rows)
	}
}

// Before: a webhook had an address and nothing else, so a token its receiver asks for could not be given.
func TestDestinationsService_Save_Given_headers_as_lines_Then_the_library_gets_them_and_a_bad_line_saves_nothing(t *testing.T) {
	mem := &memoryDestinations{}
	app := destinationsFixture(t, mem)
	row := bridge.DestinationView{Name: "own", Kind: "webhook", URL: "https://ci.example/hook", Headers: "Authorization: Bearer {{secret.hook}}"}

	_, err := app.Destinations().Save("C1", []bridge.DestinationView{row}, false)
	row.Headers = "fake-token"
	_, bad := app.Destinations().Save("C1", []bridge.DestinationView{row}, false)

	got := mem.saved["C1"]
	if err != nil || len(got) != 1 || len(got[0].Headers) != 1 || got[0].Headers[0] != (model.KeyValue{Key: "Authorization", Value: "Bearer {{secret.hook}}"}) {
		t.Fatalf("saved %+v, %v", got, err)
	}
	if bad == nil || !strings.Contains(bad.Error(), "own: header line 1") {
		t.Fatalf("bad line: %v", bad)
	}
}
