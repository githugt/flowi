// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/importers"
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
		{Kind: model.DestWebhook, Label: "Webhook", Short: "Webhook", Hint: "Any address. It receives the report as JSON: status, flow, run, env and the failed steps. Add the headers it asks for, such as a token.", Fields: []string{"url", "headers"}},
		{Kind: model.DestRequest, Label: "A saved request", Short: "Saved request", Hint: "Sends a request of this collection with the report as its values: a database insert, an SNS or SQS message, anything.", Fields: []string{"request"}},
	}
}

// FormatHeaders writes a webhook's headers one "Name: value" line each.
func FormatHeaders(headers []model.KeyValue) string {
	lines := make([]string, len(headers))
	for i, h := range headers {
		lines[i] = h.Key + ": " + h.Value
	}
	return strings.Join(lines, "\n")
}

// ParseHeaders reads "Name: value" lines: blank ones are skipped, and the value is everything after the first colon.
// Whether the name and value can be sent is model.Destination.Problem's to say.
func ParseHeaders(text string) ([]model.KeyValue, error) {
	var out []model.KeyValue
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "" {
			// The line is not quoted: it may be a token pasted on its own.
			return nil, fmt.Errorf("header line %d: write it as Name: value", i+1)
		}
		out = append(out, model.KeyValue{Key: strings.TrimSpace(name), Value: strings.TrimSpace(value)})
	}
	return out, nil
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
	case model.DestWebhook:
		for _, h := range d.Headers {
			if importers.SensitiveHeader(h.Key) && literal(h.Value) {
				return "The header " + h.Key + " holds a credential and would be committed with the collection. Store it as a secret and write {{secret.NAME}} in its place."
			}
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

// DestinationPlainSecrets lists the credentials typed into draft that saved does not hold already: the address of a
// chat service, the key of an incident service, and any header whose name says it carries one. A webhook's own
// address is often a plain one and is not asked about.
func DestinationPlainSecrets(draft, saved model.Destination) []PlainSecret {
	fields := func(d model.Destination) []PlainSecret {
		var out []PlainSecret
		add := func(id, field, use, value string) {
			if read := ReadSecretField(value); read.Kind == FieldPlain {
				out = append(out, PlainSecret{ID: id, Field: field, Use: use + " of destination " + d.Name, Prefix: read.Prefix, Literal: read.Literal})
			}
		}
		switch d.Kind {
		case model.DestSlack, model.DestTeams, model.DestDiscord:
			add("url", "hook", "The address", d.URL)
		case model.DestPagerDuty, model.DestOpsgenie:
			add("key", "key", "The key", d.Key)
		case model.DestWebhook:
			for _, h := range d.Headers {
				if importers.SensitiveHeader(h.Key) {
					add("header:"+h.Key, h.Key, "Header "+h.Key, h.Value)
				}
			}
		}
		return out
	}
	before := fields(saved)
	return slices.DeleteFunc(fields(draft), func(p PlainSecret) bool {
		return slices.ContainsFunc(before, func(b PlainSecret) bool { return b.ID == p.ID && b.Literal == p.Literal })
	})
}
