// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// Where the services that have one address for everybody are. A destination's URL replaces it (a regional endpoint, or a
// test server).
const (
	pagerDutyEndpoint = "https://events.pagerduty.com/v2/enqueue"
	opsgenieEndpoint  = "https://api.opsgenie.com"
)

// Message limits of the receivers, in characters; the chat services refuse or cut a longer one.
const (
	discordLimit   = 2000
	slackLimit     = 39000
	teamsLimit     = 20000
	pagerDutyLimit = 1024
	opsgenieTitle  = 130
	opsgenieBody   = 15000
	truncated      = "\n… (truncated)"
)

// Resolved is what a destination's templates came to: the address and the key, already rendered by the run so a secret
// is read where secrets are read, and masked wherever it could show.
type Resolved struct {
	URL string
	Key string
	// Headers are a webhook's.
	Headers map[string]string
}

// Call is the HTTP request that delivers a message.
type Call struct {
	Method  string
	URL     string
	Headers map[string]string
	// Body is sent as JSON.
	Body any
	// NotFoundIsFine says a 404 means there was nothing to do (closing an alert that is not open).
	NotFoundIsFine bool
}

// Build is the call that tells m to d. A destination of kind request is not built here: the saved request is sent by
// the engine, with Values as its values.
func Build(d model.Destination, m Message, rv Resolved) (Call, error) {
	switch d.Kind {
	case model.DestSlack:
		return jsonPost(rv.URL, map[string]any{"text": clip(slackText(m), slackLimit)}), nil
	case model.DestDiscord:
		return jsonPost(rv.URL, map[string]any{"content": clip(m.Text, discordLimit)}), nil
	case model.DestTeams:
		return jsonPost(rv.URL, teamsCard(m)), nil
	case model.DestWebhook:
		call := jsonPost(rv.URL, Values(m))
		call.Headers = rv.Headers
		return call, nil
	case model.DestPagerDuty:
		return pagerDuty(d, m, rv)
	case model.DestOpsgenie:
		return opsgenie(d, m, rv)
	}
	return Call{}, fmt.Errorf("a destination of kind %q is not delivered by HTTP", d.Kind)
}

func jsonPost(addr string, body any) Call {
	return Call{Method: "POST", URL: addr, Body: body}
}

// Values is the report as the values of a request kind's request, and the body of a webhook: flat and named, so a SQL
// insert or an SNS message reads {{with.status}} or {{with.report.failures}}.
func Values(m Message) map[string]any {
	failures := make([]any, 0, len(m.Failures))
	for _, f := range m.Failures {
		failures = append(failures, map[string]any{"step": f.Step, "reason": f.Reason, "kind": f.Kind})
	}
	return map[string]any{
		"title": m.Title, "text": m.Text, "status": m.Status, "failed": m.Failed(), "flow": m.Flow,
		"collection": m.Collection, "env": m.Env, "run": m.RunID, "trigger": m.Trigger, "failures": failures,
	}
}

func slackText(m Message) string {
	if d := m.Details(); d != "" {
		return "*" + m.Title + "*\n" + d
	}
	return "*" + m.Title + "*"
}

func teamsCard(m Message) map[string]any {
	color := "107C10"
	if m.Failed() {
		color = "D13438"
	}
	return map[string]any{
		"@type": "MessageCard", "@context": "https://schema.org/extensions",
		"summary": m.Title, "themeColor": color, "title": m.Title,
		// A card is markdown: a single newline does not break a line.
		"text": clip(strings.ReplaceAll(m.Details(), "\n", "\n\n"), teamsLimit),
	}
}

// pagerDuty opens an incident when the run failed and resolves it when it passed. Both carry the same dedup key, so
// repeated failures stay one incident and the pass closes it.
func pagerDuty(d model.Destination, m Message, rv Resolved) (Call, error) {
	endpoint := rv.URL
	if endpoint == "" {
		endpoint = pagerDutyEndpoint
	}
	body := map[string]any{"routing_key": rv.Key, "dedup_key": m.Key()}
	switch {
	case m.Failed():
		body["event_action"] = "trigger"
		body["payload"] = map[string]any{
			"summary":  clip(m.Title+firstReason(m), pagerDutyLimit),
			"source":   sourceOf(m),
			"severity": d.FailureSeverity(), // PagerDuty names its severities the same way
			"custom_details": map[string]any{
				"run": m.RunID, "env": m.Env, "failures": Values(m)["failures"],
			},
		}
	case m.Status == "passed":
		body["event_action"] = "resolve"
	default:
		return Call{}, fmt.Errorf("a run that ended %s opens and closes no incident", m.Status)
	}
	return jsonPost(endpoint, body), nil
}

func firstReason(m Message) string {
	if len(m.Failures) == 0 {
		return ""
	}
	return ": " + m.Failures[0].Step + ": " + m.Failures[0].Reason
}

func sourceOf(m Message) string {
	if m.Collection != "" {
		return m.Collection
	}
	return "flowi"
}

// opsgenie creates an alert when the run failed and closes it when it passed, both by the alias that is the message's
// key.
func opsgenie(d model.Destination, m Message, rv Resolved) (Call, error) {
	base := rv.URL
	if base == "" {
		base = opsgenieEndpoint
	}
	headers := map[string]string{"Authorization": "GenieKey " + rv.Key}
	switch {
	case m.Failed():
		return Call{Method: "POST", URL: base + "/v2/alerts", Headers: headers, Body: map[string]any{
			"message": clip(m.Title, opsgenieTitle), "alias": m.Key(), "description": clip(m.Details(), opsgenieBody),
			"priority": opsgeniePriority(d.FailureSeverity()), "source": sourceOf(m),
		}}, nil
	case m.Status == "passed":
		closeURL := base + "/v2/alerts/" + url.PathEscape(m.Key()) + "/close?identifierType=alias"
		return Call{Method: "POST", URL: closeURL, Headers: headers, Body: map[string]any{"note": m.Title}, NotFoundIsFine: true}, nil
	}
	return Call{}, fmt.Errorf("a run that ended %s opens and closes no alert", m.Status)
}

// opsgeniePriority maps a severity onto Opsgenie's P1 (most urgent) to P5.
func opsgeniePriority(severity string) string {
	switch severity {
	case model.SeverityCritical:
		return "P1"
	case model.SeverityWarning:
		return "P3"
	case model.SeverityInfo:
		return "P5"
	}
	return "P2"
}

// clip shortens text to at most limit characters, ending with a marker.
func clip(text string, limit int) string {
	r := []rune(text)
	if len(r) <= limit {
		return text
	}
	marker := []rune(truncated)
	return string(r[:limit-len(marker)]) + string(marker)
}
