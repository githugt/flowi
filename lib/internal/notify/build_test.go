// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func failedMessage() Message {
	return Message{
		Title: "Flowi: checkout failed in prod", Status: "failed", Flow: "checkout", Collection: "shop", Env: "prod", RunID: "r-9",
		Failures: []Failure{{Step: "pay", Reason: "the server answered 502", Kind: KindServer}},
		Text:     "Flowi: checkout failed in prod\n• pay: the server answered 502\nrun r-9",
	}
}

func passedMessage() Message {
	return Message{Title: "Flowi: checkout passed in prod", Status: "passed", Flow: "checkout", Collection: "shop", Env: "prod"}
}

func bodyOf(t *testing.T, c Call) map[string]any {
	t.Helper()
	data, err := json.Marshal(c.Body)
	if err != nil {
		t.Fatalf("a body must be JSON: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decoding %s: %v", data, err)
	}
	return out
}

func TestBuild_Given_slack_When_built_Then_posts_bold_title_and_steps(t *testing.T) {
	// Act
	c, err := Build(model.Destination{Kind: model.DestSlack}, failedMessage(), Resolved{URL: "https://hooks.example/slack"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if c.Method != "POST" || c.URL != "https://hooks.example/slack" {
		t.Errorf("call = %s %s", c.Method, c.URL)
	}
	want := "*Flowi: checkout failed in prod*\n• pay: the server answered 502\nrun r-9"
	if got := bodyOf(t, c)["text"]; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
}

func TestBuild_Given_discord_and_a_long_message_When_built_Then_stays_under_its_limit(t *testing.T) {
	// Arrange
	m := failedMessage()
	m.Text = strings.Repeat("x", 5000)

	// Act
	c, err := Build(model.Destination{Kind: model.DestDiscord}, m, Resolved{URL: "https://hooks.example/d"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	// Before: the digest webhook clipped Discord text, but a message built another way would have been refused with a 400.
	if got := []rune(bodyOf(t, c)["content"].(string)); len(got) != discordLimit {
		t.Errorf("content has %d characters, want exactly %d", len(got), discordLimit)
	}
}

func TestBuild_Given_teams_When_built_Then_a_card_coloured_by_the_outcome(t *testing.T) {
	failed, _ := Build(model.Destination{Kind: model.DestTeams}, failedMessage(), Resolved{URL: "https://hooks.example/t"})
	passed, _ := Build(model.Destination{Kind: model.DestTeams}, passedMessage(), Resolved{URL: "https://hooks.example/t"})

	if bodyOf(t, failed)["themeColor"] != "D13438" || bodyOf(t, passed)["themeColor"] != "107C10" {
		t.Errorf("colours: failed %v, passed %v", bodyOf(t, failed)["themeColor"], bodyOf(t, passed)["themeColor"])
	}
	if text := bodyOf(t, failed)["text"].(string); !strings.Contains(text, "\n\n") {
		t.Errorf("a card is markdown, so lines need a blank line between them: %q", text)
	}
}

func TestBuild_Given_a_webhook_When_built_Then_posts_the_named_report(t *testing.T) {
	// Act
	c, err := Build(model.Destination{Kind: model.DestWebhook}, failedMessage(), Resolved{URL: "https://hooks.example/any"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	body := bodyOf(t, c)
	if body["status"] != "failed" || body["failed"] != true || body["flow"] != "checkout" || body["run"] != "r-9" {
		t.Errorf("body = %v", body)
	}
	if fs := body["failures"].([]any); len(fs) != 1 || fs[0].(map[string]any)["kind"] != "server" {
		t.Errorf("failures = %v", body["failures"])
	}
}

func TestBuild_Given_pagerduty_When_a_run_fails_Then_triggers_with_the_flows_dedup_key(t *testing.T) {
	// Arrange
	d := model.Destination{Kind: model.DestPagerDuty, Severity: model.SeverityCritical}

	// Act
	c, err := Build(d, failedMessage(), Resolved{Key: "fake-routing-key"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if c.URL != pagerDutyEndpoint {
		t.Errorf("url = %s", c.URL)
	}
	body := bodyOf(t, c)
	if body["event_action"] != "trigger" || body["routing_key"] != "fake-routing-key" || body["dedup_key"] != failedMessage().Key() {
		t.Errorf("body = %v", body)
	}
	if p := body["payload"].(map[string]any); p["severity"] != "critical" || p["source"] != "shop" {
		t.Errorf("payload = %v", p)
	}
}

func TestBuild_Given_pagerduty_When_the_flow_passes_again_Then_resolves_the_same_incident(t *testing.T) {
	// Act
	c, err := Build(model.Destination{Kind: model.DestPagerDuty}, passedMessage(), Resolved{Key: "fake-routing-key"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	body := bodyOf(t, c)
	if body["event_action"] != "resolve" || body["dedup_key"] != passedMessage().Key() {
		t.Errorf("body = %v", body)
	}
	if _, has := body["payload"]; has {
		t.Error("a resolve carries no payload")
	}
}

func TestBuild_Given_pagerduty_and_a_cancelled_run_When_built_Then_refuses(t *testing.T) {
	m := passedMessage()
	m.Status = "cancelled"

	if _, err := Build(model.Destination{Kind: model.DestPagerDuty}, m, Resolved{Key: "fake"}); err == nil {
		t.Error("somebody stopping a run neither opens nor closes an incident")
	}
}

func TestBuild_Given_opsgenie_When_a_run_fails_Then_creates_an_alert_with_the_priority(t *testing.T) {
	// Arrange
	d := model.Destination{Kind: model.DestOpsgenie, Severity: model.SeverityWarning}

	// Act
	c, err := Build(d, failedMessage(), Resolved{Key: "fake-api-key"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if c.URL != "https://api.opsgenie.com/v2/alerts" || c.Headers["Authorization"] != "GenieKey fake-api-key" {
		t.Errorf("call = %s %v", c.URL, c.Headers)
	}
	if body := bodyOf(t, c); body["priority"] != "P3" || body["alias"] != failedMessage().Key() {
		t.Errorf("body = %v", body)
	}
}

func TestBuild_Given_opsgenie_When_the_flow_passes_Then_closes_by_alias_and_a_missing_alert_is_fine(t *testing.T) {
	// Act
	c, err := Build(model.Destination{Kind: model.DestOpsgenie}, passedMessage(), Resolved{URL: "https://api.eu.opsgenie.com", Key: "fake"})

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(c.URL, "https://api.eu.opsgenie.com/v2/alerts/flowi:shop:checkout:prod/close") || !strings.HasSuffix(c.URL, "identifierType=alias") {
		t.Errorf("url = %s", c.URL)
	}
	// Before: a pass with no alert open answered 404 and would have failed the step.
	if !c.NotFoundIsFine {
		t.Error("closing an alert that is not open must not fail")
	}
}

func TestBuild_Given_a_request_kind_When_built_Then_it_is_not_an_http_call_of_ours(t *testing.T) {
	if _, err := Build(model.Destination{Kind: model.DestRequest}, failedMessage(), Resolved{}); err == nil {
		t.Error("a request kind is sent by the engine, not built here")
	}
}

func TestBuild_Given_a_webhook_with_headers_When_built_Then_the_call_carries_them(t *testing.T) {
	c, err := Build(model.Destination{Kind: model.DestWebhook}, failedMessage(),
		Resolved{URL: "https://hooks.example/any", Headers: map[string]string{"X-Api-Key": "fake-key"}})

	if err != nil || c.Headers["X-Api-Key"] != "fake-key" {
		t.Errorf("call %+v, %v", c, err)
	}
}
