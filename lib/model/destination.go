// SPDX-License-Identifier: Apache-2.0

package model

import (
	"regexp"
	"slices"
	"strings"
)

// The kinds of destination a report can be sent to.
const (
	// DestWebhook posts the report as JSON to an address of your own.
	DestWebhook = "webhook"
	// DestSlack, DestDiscord and DestTeams post a chat message to an incoming webhook.
	DestSlack   = "slack"
	DestDiscord = "discord"
	DestTeams   = "teams"
	// DestPagerDuty opens an incident through the Events API v2 and closes it when the flow passes again.
	DestPagerDuty = "pagerduty"
	// DestOpsgenie opens an alert and closes it when the flow passes again.
	DestOpsgenie = "opsgenie"
	// DestRequest sends a saved request of the collection with the report as its values: the way to write a row to a
	// database, publish to SNS or SQS, or call any service that has no kind of its own.
	DestRequest = "request"
)

// DestinationKinds lists the kinds in the order a person picks them.
func DestinationKinds() []string {
	return []string{DestSlack, DestTeams, DestDiscord, DestPagerDuty, DestOpsgenie, DestWebhook, DestRequest}
}

// The severities a destination can give a failure. A kind that has a scale of its own gets the nearest value.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityError    = "error"
	SeverityCritical = "critical"
)

// Severities lists the severities from the mildest.
func Severities() []string {
	return []string{SeverityInfo, SeverityWarning, SeverityError, SeverityCritical}
}

// Destination is a place a report of a run can be sent, named once in a collection (flowi.yaml) so a flow's Report step
// and a schedule name it instead of holding an address.
//
// Where a destination is kept does not make it safe to commit an address that is a credential: a Slack or PagerDuty
// address holds a token, so URL and Key are templates and are meant to read a secret ({{secret.slack_hook}}).
type Destination struct {
	Name        string
	Description string
	Kind        string
	// URL is where a webhook, Slack, Teams or Discord kind posts, as a template.
	URL string
	// Headers are sent with a webhook's post, for a receiver that asks for a token or a key. Each value is a template
	// and is meant to read a secret when it is one ("Bearer {{secret.hook_token}}").
	Headers []KeyValue
	// Key is the routing key of PagerDuty or the API key of Opsgenie, as a template.
	Key string
	// Request is the path of the saved request a request kind sends, with the report in its values.
	Request string
	// Severity is how serious a failure is for kinds that rank it ("" is error).
	Severity string
}

// headerName is a header's name as HTTP allows it (an RFC 9110 token).
var headerName = regexp.MustCompile("^[!#$%&'*+.^_`|~0-9A-Za-z-]+$")

var destinationName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)

// IsDestinationName says v can be the name of a destination. An address cannot: a name holds no ':', '/' or '.'.
func IsDestinationName(v string) bool { return destinationName.MatchString(v) }

// Destination returns the destination of the collection called name.
func (m Manifest) Destination(name string) (Destination, bool) {
	for _, d := range m.Destinations {
		if d.Name == name {
			return d, true
		}
	}
	return Destination{}, false
}

// Problem says why d cannot be used, in words; "" when it can. A name is letters, digits, "-" and "_" (it is written
// into flows), the kind needs what it posts to, and a literal address is checked here so a typo shows when the
// destination is saved, not when a run fails at night.
func (d Destination) Problem() string {
	switch {
	case !destinationName.MatchString(d.Name):
		return "a destination's name is letters, digits, - and _"
	case !slices.Contains(DestinationKinds(), d.Kind):
		return "the kind is one of " + strings.Join(DestinationKinds(), ", ")
	case d.Severity != "" && !slices.Contains(Severities(), d.Severity):
		return "the severity is one of " + strings.Join(Severities(), ", ")
	}
	if problem := d.headerProblem(); problem != "" {
		return problem
	}
	return d.kindProblem()
}

// headerProblem checks the headers: only a webhook takes them, and each needs a name HTTP allows, given once, and a
// value on one line.
func (d Destination) headerProblem() string {
	if len(d.Headers) > 0 && d.Kind != DestWebhook {
		return "only a webhook takes headers"
	}
	seen := map[string]bool{}
	for _, h := range d.Headers {
		name := strings.ToLower(h.Key)
		switch {
		case !headerName.MatchString(h.Key):
			return "\"" + h.Key + "\" is not a header name: it takes no spaces or colons"
		case seen[name]:
			return "the header " + h.Key + " is given twice"
		case strings.TrimSpace(h.Value) == "":
			return "the header " + h.Key + " needs a value"
		case strings.ContainsAny(h.Value, "\r\n"):
			return "the header " + h.Key + " has a value over several lines"
		}
		seen[name] = true
	}
	return ""
}

func (d Destination) kindProblem() string {
	switch d.Kind {
	case DestPagerDuty, DestOpsgenie:
		if strings.TrimSpace(d.Key) == "" {
			return "this kind needs a key: use a secret, such as {{secret.pagerduty_key}}"
		}
	case DestRequest:
		if strings.TrimSpace(d.Request) == "" {
			return "this kind needs the request it sends"
		}
	default:
		return d.addressProblem()
	}
	return ""
}

// addressProblem checks the address of a kind that posts to one. A template is not looked into: it is only known when a
// run renders it.
func (d Destination) addressProblem() string {
	addr := strings.TrimSpace(d.URL)
	switch {
	case addr == "":
		return "this kind needs an address: use a secret, such as {{secret.slack_hook}}"
	case strings.Contains(addr, "{{"):
		return ""
	case !strings.HasPrefix(addr, "https://") && !strings.HasPrefix(addr, "http://"):
		return "the address starts with https:// (or is a template such as {{secret.slack_hook}})"
	}
	return ""
}

// FailureSeverity returns the severity d gives a failure.
func (d Destination) FailureSeverity() string {
	if d.Severity == "" {
		return SeverityError
	}
	return d.Severity
}
