// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/card"
	"github.com/githugt/flowi/app/internal/vm"
)

func cardCollection() model.Collection {
	return model.Collection{
		Requests: []model.Request{
			{Meta: model.Meta{ID: "R1", Name: "Ditto"}, Path: "pokemon/ditto", Default: "1", Hooks: model.Hooks{Pre: []model.HookStep{{}}}, Versions: []model.RequestVersion{{
				Label: "1", Method: "get", URL: "{{env.base_url}}/pokemon/ditto?x=1",
				Query: []model.KeyValue{{Key: "a"}, {Key: "b"}}, Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.t}}"}, {Key: "X-A"}, {Key: "X-B"}, {Key: "X-C"}},
				Body:     model.Body{JSON: "{}"},
				Hooks:    model.Hooks{Post: []model.HookStep{{}, {}}},
				Settings: model.Settings{"retry.max": int64(2), "timeout": 10 * time.Second},
			}}},
			{Meta: model.Meta{ID: "R2"}, Path: "orders/placed", Versions: []model.RequestVersion{{
				Label: "1", Async: &model.Async{Protocol: "mqtt", Channel: "orders/placed", Send: &model.AsyncSend{Body: model.Body{JSON: "{}"}, Headers: []model.KeyValue{{Key: "type"}}},
					Binding: []model.KeyValue{{Key: "qos", Value: "1"}, {Key: "retain", Value: "true"}}},
			}}},
			{Meta: model.Meta{ID: "R3"}, Path: "svc/call", Versions: []model.RequestVersion{{
				Label: "1", GRPC: &model.GRPC{Server: "grpc://h:1", Method: "pkg.Service/Method", Body: model.Body{JSON: "{}"}},
				Headers: []model.KeyValue{{Key: "a"}, {Key: "b"}},
			}}},
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Shared login"}, Path: "shared/login", Outputs: []model.Output{{Name: "token"}, {Name: "id"}}}},
	}
}

func TestCardFacts_Given_an_http_request_step_Then_the_facts_come_from_its_version(t *testing.T) {
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}

	got := vm.CardFacts(cardCollection(), n, "")

	want := card.Facts{Kind: "http", Method: "get", Target: "/pokemon/ditto", Auth: "Bearer", Query: 2, Headers: 3, Body: "JSON", PreHooks: 1, PostHooks: 2, Retry: 2, Timeout: "10s"}
	if got.Kind != want.Kind || got.Method != want.Method || got.Target != want.Target || got.Auth != want.Auth ||
		got.Query != want.Query || got.Headers != want.Headers || got.Body != want.Body ||
		got.PreHooks != want.PreHooks || got.PostHooks != want.PostHooks || got.Retry != want.Retry || got.Timeout != want.Timeout {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestCardFacts_Given_a_message_request_Then_kind_target_and_extras_come_from_its_async_part(t *testing.T) {
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2"}}}

	got := vm.CardFacts(cardCollection(), n, "")

	if got.Kind != "mqtt" || got.Target != "orders/placed" || !got.Sends || got.Receives || got.Body != "JSON" || got.Props != 1 {
		t.Fatalf("got %+v", got)
	}
	if strings.Join(got.SendExtras, "|") != "QoS 1|retain" {
		t.Fatalf("extras %v", got.SendExtras)
	}
}

// Before: the pill of a message, gRPC or query step was coloured by its action word (PUBLISH, SQL), which has no colour,
// so only HTTP steps wore one.
func TestCardFacts_Given_each_kind_of_request_Then_the_facts_carry_the_verb_its_pill_is_coloured_as(t *testing.T) {
	cases := map[model.ID]string{"R1": "GET", "R2": "MQTT", "R3": "GRPC"}
	for id, want := range cases {
		n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: id}}}

		got := vm.CardFacts(cardCollection(), n, "")

		if got.Verb != want {
			t.Errorf("%s: verb %q, want %q", id, got.Verb, want)
		}
	}
	db := model.RequestVersion{Label: "1", Dataset: &model.Dataset{Driver: "postgres"}}
	if got := vm.VersionFacts(db); got.Verb != "POSTGRES" {
		t.Errorf("database verb %q", got.Verb)
	}
}

func TestCardFacts_Given_a_grpc_request_Then_it_is_unary_with_metadata_counted(t *testing.T) {
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R3"}}}

	got := vm.CardFacts(cardCollection(), n, "")

	if got.Kind != "grpc" || got.Method != "unary" || got.Target != "pkg.Service/Method" || got.Props != 2 || got.Body != "JSON" {
		t.Fatalf("got %+v", got)
	}
}

func TestCardFacts_Given_a_flow_step_Then_the_target_is_the_flow_name_and_returns_are_counted(t *testing.T) {
	n := model.Node{ID: "n", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{ID: "F1"}}}

	got := vm.CardFacts(cardCollection(), n, "")

	if got.Target != "Shared login" || got.Returns != 2 {
		t.Fatalf("got %+v", got)
	}
}

func TestCardFacts_Given_a_request_that_is_gone_Then_the_facts_are_empty_but_the_card_still_draws(t *testing.T) {
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "nope", Path: "old/path"}}}

	got := vm.CardFacts(cardCollection(), n, "")

	if got.Kind != "http" || got.Target != "old/path" {
		t.Fatalf("got %+v", got)
	}
}

func TestCardFacts_Given_the_hook_control_of_the_step_Then_only_the_hooks_that_run_are_counted(t *testing.T) {
	tests := []struct {
		name      string
		control   model.HookControl
		pre, post int
	}{
		{"all", model.HookControl{}, 1, 2},
		{"none", model.HookControl{Mode: "none"}, 0, 0},
		{"skip_pre", model.HookControl{Skip: []string{"pre"}}, 0, 2},
		{"skip_post", model.HookControl{Skip: []string{"post"}}, 1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}, Hooks: tt.control}}

			got := vm.CardFacts(cardCollection(), n, "")

			if got.PreHooks != tt.pre || got.PostHooks != tt.post {
				t.Fatalf("hooks %d before, %d after; want %d and %d", got.PreHooks, got.PostHooks, tt.pre, tt.post)
			}
		})
	}
}

func TestCardFacts_Given_a_version_with_written_outcomes_Then_the_facts_carry_them_in_order(t *testing.T) {
	c := cardCollection()
	c.Requests[0].Versions[0].Outcomes = []model.Outcome{{Name: "success"}, {Name: "failure", Disabled: true}, {Name: "ok", When: "status == 200"}}
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}

	got := vm.CardFacts(c, n, "").Outcomes
	none := vm.CardFacts(cardCollection(), n, "").Outcomes

	want := []card.OutcomeFact{{Name: "success"}, {Name: "failure", Disabled: true}, {Name: "ok"}}
	if !reflect.DeepEqual(got, want) || none != nil {
		t.Fatalf("got %+v (want %+v), without written outcomes %+v", got, want, none)
	}
}

func TestCardFacts_Given_a_step_with_its_own_outcomes_Then_they_win_over_the_requests(t *testing.T) {
	c := cardCollection()
	c.Requests[0].Versions[0].Outcomes = []model.Outcome{{Name: "success"}, {Name: "ok", When: "status == 200"}}
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}, Outcomes: []model.Outcome{{Name: "failure"}, {Name: "gone", When: "status == 410"}}}}

	got := vm.CardFacts(c, n, "").Outcomes

	want := []card.OutcomeFact{{Name: "failure"}, {Name: "gone"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Before: a request that expects a 401 looked like any other step, so a green step on a flow gave no hint that a
// 401 was the right answer.
func TestCardsOf_Given_a_version_that_expects_a_status_Then_its_card_says_so(t *testing.T) {
	c := cardCollection()
	c.Requests[0].Versions[0].Expect = "4xx, 401"
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}

	got := vm.CardsOf(c, model.Flow{Nodes: []model.Node{n}})["n"]

	var glyphs []string
	for _, g := range got.Guards {
		glyphs = append(glyphs, g.Glyph)
	}
	if !reflect.DeepEqual(glyphs, []string{"expects 400-499, 401"}) {
		t.Fatalf("guards %v", glyphs)
	}
}

func TestCardsOf_Given_a_version_with_no_expect_Then_there_is_no_mark(t *testing.T) {
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}

	got := vm.CardsOf(cardCollection(), model.Flow{Nodes: []model.Node{n}})["n"]

	if len(got.Guards) != 0 {
		t.Fatalf("guards %+v", got.Guards)
	}
}

// Before: loop_control had no card; its wording has to follow the nearest loop, however deep in conditions.
func TestCardsOf_Given_a_loop_control_in_a_condition_Then_it_says_round_in_a_run_till_and_item_in_a_batch(t *testing.T) {
	// Arrange
	route := func(id, inner string) model.Node {
		return model.Node{ID: id, Type: "condition", Params: []model.Field{{Key: "check", Value: "true"}}, Then: []model.Node{{ID: inner, Type: "loop_control"}}}
	}
	till := model.Node{ID: "till", Type: "run_till", Body: []model.Node{route("r1", "in-till")}}
	each := model.Node{ID: "each", Type: "batch", Body: []model.Node{route("r2", "in-batch")}}
	nested := model.Node{ID: "outer", Type: "run_till", Body: []model.Node{{ID: "mid", Type: "batch", Body: []model.Node{{ID: "in-nested", Type: "loop_control"}}}}}

	// Act
	cards := vm.CardsOf(cardCollection(), model.Flow{Nodes: []model.Node{till, each, nested}})

	// Assert
	got := []string{cards["in-till"].Subline, cards["in-batch"].Subline, cards["in-nested"].Subline}
	if !reflect.DeepEqual(got, []string{"Next round", "Next item", "Next item"}) {
		t.Fatalf("sublines %q: the nearest loop decides the wording", got)
	}
}

func TestCardFacts_Given_a_receive_with_no_timeout_Then_the_wait_says_until_stopped(t *testing.T) {
	c := cardCollection()
	c.Requests[1].Versions[0].Async.Receive = &model.AsyncReceive{Count: -1, NoTimeout: true}
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2"}}}

	got := vm.CardFacts(c, n, "")

	if got.ReceiveCount != -1 || got.ReceiveWait != "until stopped" {
		t.Fatalf("got count %d wait %q", got.ReceiveCount, got.ReceiveWait)
	}
}

func TestCardFacts_Given_a_fallback_in_the_address_Then_the_target_keeps_the_whole_template(t *testing.T) {
	// Before: the card showed "/orders/{{orderId ", cut at the "?" of "??".
	// Arrange
	c := cardCollection()
	c.Requests[0].Versions[0].URL = "https://shop.test/orders/{{orderId ?? 'ord_1'}}?full=1"
	n := model.Node{ID: "n", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}

	// Act
	got := vm.CardFacts(c, n, "")

	// Assert
	if want := "/orders/{{orderId ?? 'ord_1'}}"; got.Target != want {
		t.Errorf("Target = %q, want %q", got.Target, want)
	}
}

// Before: the card showed the default version's address while the flow ran the version it prefers.
func TestCardsOf_Given_a_flow_that_prefers_a_version_Then_the_card_shows_that_one(t *testing.T) {
	c := model.Collection{Requests: []model.Request{{Meta: model.Meta{ID: "R1"}, Path: "auth/login", Default: "1", Versions: []model.RequestVersion{
		{Label: "1", Method: "POST", URL: "http://x/v1/login"}, {Label: "2", Method: "POST", URL: "http://x/v2/login"}}}}}
	f := model.Flow{PreferVersion: "2", Nodes: []model.Node{{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R1"}}}}}

	got := vm.CardsOf(c, f)["login"]

	if all := fmt.Sprintf("%+v", got); !strings.Contains(all, "/v2/login") || strings.Contains(all, "/v1/login") {
		t.Errorf("card %s", all)
	}
}
