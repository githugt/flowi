// SPDX-License-Identifier: Apache-2.0

package replay_test

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"
)

func createService() spec {
	return spec{
		path:     "services/create",
		versions: []ver{{label: "1", method: "POST", url: "{{env.base_url}}/services"}},
		examples: map[string]string{
			"created":  `{"status": 201, "title": "Created", "body": {"id": "{{uuid}}", "name": "{{request.body.name}}", "at": "{{now}}"}}`,
			"conflict": `{"status": 409, "title": "Already exists", "default": true, "body": {"code": 409}}`,
			"nameless": `{"status": 400, "when": [{"path": "body.name", "test": "missing"}], "delay_ms": 250, "body": {"code": 400}}`,
			"kong":     `{"status": 422, "when": [{"path": "body.name", "test": "equals", "value": "kong"}], "body": {"code": 422}}`,
		},
	}
}

func post(f *fixture, body string, headers ...string) reply {
	req := httptest.NewRequestWithContext(context.Background(), "POST", "/services", strings.NewReader(body))
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	return f.doRequest(req)
}

func TestHandler_Given_an_example_marked_default_When_nothing_decides_Then_it_is_served_over_the_lowest_2xx(t *testing.T) {
	f := newFixture(t, createService()).materialise().start()

	got := post(f, `{"name": "orders"}`)

	// Before: the default was always status 200, else the lowest 2xx, so a marked example was never the default.
	if got.status != 409 || got.header.Get("X-Flowi-Example") != "conflict" {
		t.Fatalf("got %d from %s", got.status, got.header.Get("X-Flowi-Example"))
	}
}

func TestHandler_Given_used_when_conditions_When_the_call_matches_Then_that_example_answers(t *testing.T) {
	f := newFixture(t, createService()).materialise().start()

	missing := post(f, `{"host": "a"}`)
	equals := post(f, `{"name": "kong"}`)

	if missing.status != 400 || missing.header.Get("X-Flowi-Example") != "nameless" {
		t.Errorf("missing name: %d %s", missing.status, missing.header.Get("X-Flowi-Example"))
	}
	if equals.status != 422 {
		t.Errorf("name kong: %d %s", equals.status, equals.body)
	}
}

func TestHandler_Given_an_example_with_a_delay_When_it_answers_Then_the_wait_is_added_to_the_latency(t *testing.T) {
	f := newFixture(t, createService())
	f.options.Latency = 100 * time.Millisecond
	f.materialise().start()

	post(f, `{"host": "a"}`)

	if len(f.sleeps) != 1 || f.sleeps[0] != 350*time.Millisecond {
		t.Fatalf("slept %v", f.sleeps)
	}
}

func TestHandler_Given_values_in_a_body_When_the_example_answers_Then_they_come_from_the_call(t *testing.T) {
	f := newFixture(t, createService()).materialise().start()

	got := post(f, `{"name": "orders"}`, "X-Flowi-Example", "created")

	body := got.json(t)
	if got.status != 201 || body["name"] != "orders" || len(body["id"].(string)) != 36 || !strings.HasSuffix(body["at"].(string), "Z") {
		t.Fatalf("got %d %s", got.status, got.body)
	}
}

func TestHandler_Given_requests_of_other_kinds_When_the_index_is_built_Then_only_HTTP_ones_are_served(t *testing.T) {
	f := newFixture(t, createService())
	f.options.Collections = func() []model.Collection {
		cs := f.collections()
		cs[0].Requests = append(cs[0].Requests, model.Request{Meta: model.Meta{ID: "RX"}, Path: "events/publish", Versions: []model.RequestVersion{
			{Label: "1", Async: &model.Async{Protocol: "kafka", Channel: "events"}}}})
		return cs
	}
	f.materialise().start()

	// Before: a message request had an empty URL and was served as GET /.
	got := f.do("GET", "/")

	if got.status != 404 {
		t.Fatalf("a message request answered a call: %d %s", got.status, got.body)
	}
}

func TestExplain_Given_a_call_with_no_name_When_asked_Then_the_condition_is_the_reason(t *testing.T) {
	f := newFixture(t, createService()).materialise()
	c := f.collections()[0]
	dataDir := func(id model.ID) string { return filepath.Join(f.dir, "data", string(id)) }
	call := examplefile.CallData{Body: map[string]any{"host": "a"}}

	got := replay.Explain(c, c.Requests[0], "1", dataDir, call, replay.Steer{}, false)

	if !got.Found || got.Name != "nameless" || got.Why != replay.WhyWhen || got.DelayMs != 250 {
		t.Fatalf("got %+v", got)
	}
	if len(got.Steps) != 3 || got.Steps[1].Mark != replay.StepNo || got.Steps[2].Mark != replay.StepYes {
		t.Fatalf("steps %+v", got.Steps)
	}
}

func TestExplain_Given_a_steering_header_that_names_nothing_When_asked_Then_nothing_answers(t *testing.T) {
	f := newFixture(t, createService()).materialise()
	c := f.collections()[0]
	dataDir := func(id model.ID) string { return filepath.Join(f.dir, "data", string(id)) }

	got := replay.Explain(c, c.Requests[0], "1", dataDir, examplefile.CallData{}, replay.Steer{Status: 500}, false)

	if got.Found || len(got.Steps) != 1 || got.Steps[0].Mark != replay.StepNo {
		t.Fatalf("got %+v", got)
	}
}
