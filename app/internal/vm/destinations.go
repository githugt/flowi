// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"regexp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// DestinationKind describes what a kind of destination needs, so the screen asks for exactly that and nothing else.
type DestinationKind struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Short is the name on its tile.
	Short string `json:"short"`
	// Hint says in one line where the value comes from.
	Hint string `json:"hint"`
	// Fields are the fields the kind uses, of url, key, request and severity.
	Fields []string `json:"fields"`
	// Opens says the kind opens an incident or an alert on a failure, which the next pass of the flow closes.
	Opens bool `json:"opens"`
}

// DestinationKinds lists the kinds in the order a person picks them, with what each asks for.
func DestinationKinds() []DestinationKind {
	return []DestinationKind{
		{Kind: model.DestSlack, Label: "Slack", Short: "Slack", Hint: "An incoming webhook address. Keep it as a secret: {{secret.slack_hook}}.", Fields: []string{"url"}},
		{Kind: model.DestTeams, Label: "Microsoft Teams", Short: "Teams", Hint: "A workflow or incoming webhook address. Keep it as a secret.", Fields: []string{"url"}},
		{Kind: model.DestDiscord, Label: "Discord", Short: "Discord", Hint: "A channel webhook address. Keep it as a secret.", Fields: []string{"url"}},
		{Kind: model.DestPagerDuty, Label: "PagerDuty", Short: "PagerDuty", Hint: "The routing key of an Events API v2 integration. A failure opens an incident and the next pass closes it.", Fields: []string{"key", "severity", "url"}, Opens: true},
		{Kind: model.DestOpsgenie, Label: "Opsgenie", Short: "Opsgenie", Hint: "An API key of an API integration. A failure opens an alert and the next pass closes it.", Fields: []string{"key", "severity", "url"}, Opens: true},
		{Kind: model.DestWebhook, Label: "Webhook", Short: "Webhook", Hint: "Any address. It receives the report as JSON: status, flow, run, env and the failed steps.", Fields: []string{"url"}},
		{Kind: model.DestRequest, Label: "A saved request", Short: "Saved request", Hint: "Sends a request of this collection with the report as its values: a database insert, an SNS or SQS message, anything.", Fields: []string{"request"}},
	}
}

// DestinationUses names the flows of collection c that have a Report step for destination name, as "path (step)".
func DestinationUses(c model.Collection, name string) []string {
	var out []string
	for _, f := range c.Flows {
		for n := range model.Walk(f.Nodes) {
			if n.Type != "report" {
				continue
			}
			for _, p := range n.Params {
				if p.Key == "destination" && p.Value == name {
					out = append(out, f.Path+" ("+model.NodeLabel(f.Nodes, n.ID)+")")
				}
			}
		}
	}
	return out
}

// DestinationRequests lists the paths of the requests of c a request kind can send, in the collection's order.
func DestinationRequests(c model.Collection) []string {
	out := make([]string, 0, len(c.Requests))
	for _, r := range c.Requests {
		out = append(out, r.Path)
	}
	slices.Sort(out)
	return out
}

// DestinationNote says what is worth knowing about d before it is saved, "" for nothing: a credential written out in
// a file that is committed. A template reads a secret, which is what it should do.
func DestinationNote(d model.Destination) string {
	literal := func(v string) bool { return strings.TrimSpace(v) != "" && !strings.Contains(v, "{{") }
	switch d.Kind {
	case model.DestSlack, model.DestTeams, model.DestDiscord:
		if literal(d.URL) {
			return "This address is a credential and would be committed with the collection. Store it as a secret and write {{secret.NAME}} here."
		}
	case model.DestPagerDuty, model.DestOpsgenie:
		if literal(d.Key) {
			return "This key is a credential and would be committed with the collection. Store it as a secret and write {{secret.NAME}} here."
		}
	}
	return ""
}

// DestinationFlows counts the flows of collection c with a Report step for destination name.
func DestinationFlows(c model.Collection, name string) int {
	n := 0
	for _, f := range c.Flows {
		if len(DestinationUses(model.Collection{Flows: []model.Flow{f}}, name)) > 0 {
			n++
		}
	}
	return n
}

// What is known of the secret a destination's address or key reads.
const (
	SecretFound   = "found"   // a value is kept for it in at least one environment
	SecretNoValue = "unset"   // an environment declares it and none has a value
	SecretUnknown = "unknown" // no environment declares it
)

var secretRef = regexp.MustCompile(`\{\{\s*secret\.([A-Za-z0-9_.-]+)\s*\}\}`)

// SecretRefState says how the secrets the template value reads stand: the worst of them, or "" when it reads none.
// It never reads a value, only the names and whether each has one.
func SecretRefState(value string, secrets []flowi.SecretInfo) string {
	out := ""
	for _, m := range secretRef.FindAllStringSubmatch(value, -1) {
		state := SecretUnknown
		for _, s := range secrets {
			if s.Name != m[1] {
				continue
			}
			if s.Set || s.Override {
				state = SecretFound
				break
			}
			state = SecretNoValue
		}
		if out == "" || state == SecretUnknown || (state == SecretNoValue && out == SecretFound) {
			out = state
		}
	}
	return out
}
