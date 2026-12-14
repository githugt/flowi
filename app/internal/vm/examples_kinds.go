// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strconv"

	"github.com/githugt/flowi/lib/model"
)

// The shapes of request an example follows. They are the three ways a request talks (send only, receive only, send
// and receive) over the six types: the example's "status" becomes the outcome that shape can have.
const (
	ShapeHTTP      = "http"
	ShapeGraphQL   = "graphql"
	ShapeGRPC      = "grpc"
	ShapePublish   = "publish"
	ShapeSubscribe = "subscribe"
	ShapeReply     = "reply"
	ShapeDataset   = "dataset"
)

// ExampleShapeOf is the shape of examples for a version of a request.
func ExampleShapeOf(v model.RequestVersion) string {
	switch TypeOf(v) {
	case TypeGraphQL:
		return ShapeGraphQL
	case TypeGRPC:
		return ShapeGRPC
	case TypeDB, TypeFile:
		return ShapeDataset
	case TypeMessage:
		switch {
		case v.Async.Send != nil && v.Async.Receive == nil:
			return ShapePublish
		case v.Async.Send == nil && v.Async.Receive != nil:
			return ShapeSubscribe
		}
		return ShapeReply
	}
	return ShapeHTTP
}

// ExampleOutcome is one way a request of a shape can end, as the outcome picker lists it.
type ExampleOutcome struct {
	Key   string `json:"key"`   // what the file keeps: "201", "ack", "NOT_FOUND"
	Label string `json:"label"` // "Created", "Accepted", "Not found"
	Tone  string `json:"tone"`  // ok, warn or bad
	// Status is the HTTP status the outcome has, 0 when it has none.
	Status int `json:"status"`
	// NoBody says nothing comes back with this outcome.
	NoBody bool `json:"noBody,omitempty"`
	// Note says in words what happens when there is no body to write.
	Note string `json:"note,omitempty"`
}

// ExampleKind is what the Examples tab of one shape of request says: the outcomes, the scenarios and the words that
// change with the shape. The screen renders it and decides nothing.
type ExampleKind struct {
	Shape        string           `json:"shape"`
	Outcomes     []ExampleOutcome `json:"outcomes"`
	OK           string           `json:"ok"`           // the outcome of a new example
	OutcomeLabel string           `json:"outcomeLabel"` // "Status", "What the broker does"
	Scenarios    []string         `json:"scenarios"`
	// Served says the replayer can serve examples of this shape. Only HTTP can: the others are kept for viewing and
	// for what a run answers with.
	Served      bool     `json:"served"`
	CallCard    bool     `json:"callCard"` // an example holds the call it answers
	CallTitle   string   `json:"callTitle"`
	CallNoun    string   `json:"callNoun"`
	Conditions  bool     `json:"conditions"` // "used when" can pick it from the call
	AnswerTitle string   `json:"answerTitle"`
	BodyTab     string   `json:"bodyTab"`
	HeadersTab  string   `json:"headersTab"`
	NoHeaders   bool     `json:"noHeaders"`
	More        string   `json:"more"` // "delay", "delivery" or ""
	Blank       string   `json:"blank"`
	FieldWord   string   `json:"fieldWord"`
	SavedNouns  []string `json:"savedNouns"` // singular and plural
	FromLabel   string   `json:"fromLabel"`  // the heading of the saved responses
	Ready       string   `json:"ready"`
	TryTitle    string   `json:"tryTitle"`
	TryIn       string   `json:"tryIn"`
	DefaultText string   `json:"defaultText"`
	DefaultHelp string   `json:"defaultHelp"`
	// Echo says the answer can use values of the call ({{request.body.name}}).
	Echo bool `json:"echo"`
	// Table says the body is rows to show as a table (a dataset).
	Table bool `json:"table"`
	// SchemaPart is how the schema of an example is kept: "response" (by status), "message" or "" for none.
	SchemaPart string `json:"schemaPart"`
}

func outcome(key, label, tone string, status int) ExampleOutcome {
	return ExampleOutcome{Key: key, Label: label, Tone: tone, Status: status}
}

func noBody(o ExampleOutcome, note string) ExampleOutcome {
	o.NoBody, o.Note = true, note
	return o
}

// httpOutcomes are the statuses the picker offers.
func httpOutcomes() []ExampleOutcome {
	statuses := []struct {
		code  int
		label string
	}{{200, "OK"}, {201, "Created"}, {204, "No Content"}, {400, "Bad Request"}, {401, "Unauthorized"}, {403, "Forbidden"},
		{404, "Not Found"}, {409, "Conflict"}, {422, "Unprocessable"}, {429, "Too Many Requests"}, {500, "Server Error"}, {503, "Service Unavailable"}}
	out := make([]ExampleOutcome, len(statuses))
	for i, s := range statuses {
		out[i] = outcome(strconv.Itoa(s.code), strconv.Itoa(s.code)+" "+s.label, HTTPTone(s.code), s.code)
	}
	return out
}

// HTTPTone is the tone of a status: 2xx and 3xx are ok, 4xx warn, 5xx bad.
func HTTPTone(status int) string {
	switch {
	case status >= 500:
		return "bad"
	case status >= 400:
		return "warn"
	}
	return "ok"
}

// ExampleKindOf is the Examples tab's description of a shape.
func ExampleKindOf(shape string) ExampleKind {
	k := ExampleKind{Shape: shape, Blank: "{\n  \n}", FieldWord: "Field", SavedNouns: []string{"saved response", "saved responses"}, FromLabel: "From your sends",
		Scenarios: []string{"Success", "Validation error", "Server error"}, CallCard: true, Conditions: true, More: "delay",
		BodyTab: "Body", HeadersTab: "Headers", AnswerTitle: "The answer", CallTitle: "The call it answers", CallNoun: "call", OutcomeLabel: "Status",
		Ready: "Used when a run answers from saved responses.", TryTitle: "Try a call", TryIn: "Body of the call",
		DefaultText: "Use this when nothing else decides", DefaultHelp: "The default for this request. Only one example is the default.", SchemaPart: "response"}
	switch shape {
	case ShapeHTTP:
		k.Outcomes, k.OK, k.Served, k.Echo = httpOutcomes(), "201", true, true
		k.Ready = "The replayer can serve this request."
		k.DefaultText = "Serve this when nothing else decides"
	case ShapeGraphQL:
		k.Outcomes = []ExampleOutcome{outcome("data", "Data", "ok", 200), outcome("partial", "Data with errors", "warn", 200), outcome("errors", "Errors only", "warn", 200),
			outcome("unauthorized", "HTTP 401 Unauthorized", "warn", 401), outcome("unavailable", "HTTP 503 Unavailable", "bad", 503)}
		k.OK, k.OutcomeLabel, k.CallTitle, k.CallNoun, k.AnswerTitle, k.BodyTab, k.TryTitle, k.TryIn = "data", "Result", "The variables it answers", "variables", "The response", "Response", "Try a query", "Variables"
		k.Blank, k.Echo = "{\n  \"data\": {}\n}", true
		k.DefaultHelp = "The default for this operation. Only one example is the default."
	case ShapeGRPC:
		k.Outcomes = []ExampleOutcome{outcome("OK", "OK", "ok", 0), outcome("NOT_FOUND", "NOT_FOUND", "warn", 0), outcome("INVALID_ARGUMENT", "INVALID_ARGUMENT", "warn", 0),
			outcome("PERMISSION_DENIED", "PERMISSION_DENIED", "warn", 0), outcome("UNAVAILABLE", "UNAVAILABLE", "bad", 0), outcome("DEADLINE_EXCEEDED", "DEADLINE_EXCEEDED", "bad", 0)}
		k.OK, k.OutcomeLabel, k.CallTitle, k.CallNoun, k.AnswerTitle, k.BodyTab, k.Conditions = "OK", "gRPC status", "The message it answers", "message", "The reply message", "Message", false
		k.TryTitle, k.TryIn, k.DefaultHelp = "Try a message", "The message", "The default for this method. Only one example is the default."
		k.Scenarios = []string{"Success", "Invalid message", "Server error"}
		k.SchemaPart = ""
	case ShapePublish:
		k.Outcomes = []ExampleOutcome{outcome("ack", "Accepted", "ok", 0), outcome("rejected", "Rejected · INVALID_RECORD", "warn", 0),
			outcome("unknown_topic", "Rejected · UNKNOWN_TOPIC_OR_PARTITION", "bad", 0), outcome("timeout", "Timed out · REQUEST_TIMED_OUT", "bad", 0)}
		k.OK, k.OutcomeLabel, k.CallCard, k.Conditions, k.AnswerTitle, k.BodyTab, k.HeadersTab, k.More = "ack", "What the broker does", false, false, "The message sent", "Payload", "Key & headers", ""
		k.Scenarios = []string{"Valid message", "Invalid message", "Broker rejects"}
		k.FromLabel, k.SavedNouns = "From your sends", []string{"sent message", "sent messages"}
		k.Ready, k.TryTitle, k.TryIn = "Checked against the schema and acknowledged from these when a run uses saved responses.", "Try publishing", "Message to publish"
		k.DefaultText, k.DefaultHelp = "Use this message when nothing else decides", "The default for this topic. Only one example is the default."
		k.SchemaPart = "message"
	case ShapeSubscribe:
		k.Outcomes = []ExampleOutcome{outcome("messages", "Messages arrive", "ok", 0),
			noBody(outcome("none", "Nothing arrives", "warn", 0), "No message arrives while it listens. The step waits for its timeout."),
			noBody(outcome("drop", "Connection drops", "bad", 0), "The connection to the broker closes.")}
		k.OK, k.OutcomeLabel, k.CallCard, k.Conditions, k.AnswerTitle, k.BodyTab, k.More = "messages", "What happens", false, false, "What arrives", "Payload", "delivery"
		k.Scenarios = []string{"Valid message", "No messages", "Server error"}
		k.FromLabel, k.SavedNouns = "From what arrived", []string{"received message", "received messages"}
		k.Ready, k.TryTitle, k.TryIn = "Delivered from these when a run uses saved responses.", "Try listening", ""
		k.DefaultText, k.DefaultHelp = "Deliver this when nothing else decides", "The default for this topic. Only one example is the default."
		k.SchemaPart = "message"
	case ShapeReply:
		k.Outcomes = []ExampleOutcome{outcome("replied", "Replied", "ok", 0), outcome("error", "Error reply", "warn", 0),
			noBody(outcome("no_responders", "No responders · 503", "bad", 0), "The broker answers “no responders” straight away (NATS status 503). Nothing else comes back."),
			noBody(outcome("timeout", "Timed out", "bad", 0), "Nothing comes back. The request waits until its timeout, set under Delay.")}
		k.OK, k.OutcomeLabel, k.CallTitle, k.CallNoun, k.AnswerTitle, k.BodyTab, k.Echo = "replied", "Outcome", "The request it answers", "request", "The reply", "Payload", true
		k.Scenarios = []string{"Valid message", "Invalid message", "No reply"}
		k.FromLabel, k.SavedNouns = "From your requests", []string{"saved reply", "saved replies"}
		k.Ready, k.TryTitle, k.TryIn = "Answered from these when a run uses saved responses.", "Try a request", "Payload of the request"
		k.DefaultText, k.DefaultHelp = "Reply with this when nothing else decides", "The default for this subject. Only one example is the default."
		k.SchemaPart = "message"
	case ShapeDataset:
		k.Outcomes = []ExampleOutcome{outcome("rows", "Rows returned", "ok", 0), outcome("empty", "No rows", "ok", 0), outcome("undefined_table", "Error · 42P01 no such table", "bad", 0),
			outcome("denied", "Error · 42501 not allowed", "bad", 0), noBody(outcome("timeout", "Error · 57014 timed out", "bad", 0), "The query is cancelled after the delay set under Delay (SQLSTATE 57014). No rows come back.")}
		k.OK, k.OutcomeLabel, k.CallTitle, k.CallNoun, k.AnswerTitle, k.BodyTab, k.NoHeaders, k.Blank, k.FieldWord = "rows", "Result", "The parameters it answers", "parameters", "The rows", "Rows", true, "[\n  \n]", "Column"
		k.Scenarios = []string{"Rows", "No rows", "Query error"}
		k.FromLabel, k.SavedNouns, k.Table = "From your runs", []string{"saved result", "saved results"}, true
		k.TryTitle, k.TryIn = "Try a query", "Parameters"
		k.DefaultText, k.DefaultHelp = "Return this when nothing else decides", "The default for this query. Only one example is the default."
		k.SchemaPart = "message"
	}
	return k
}

// OutcomeOf finds the outcome of a shape by its key; a key it does not know (a status the picker does not list, a
// code from a hand-written file) is shown as it is, with the tone its status says.
func (k ExampleKind) OutcomeOf(key string) ExampleOutcome {
	for _, o := range k.Outcomes {
		if o.Key == key {
			return o
		}
	}
	if n, err := strconv.Atoi(key); err == nil && k.Shape == ShapeHTTP {
		return outcome(key, key, HTTPTone(n), n)
	}
	return outcome(key, key, "ok", 0)
}

// ScenarioFor is the scenario a new example of an outcome starts with: success, a client problem or a server one.
func (k ExampleKind) ScenarioFor(key string) string {
	switch k.OutcomeOf(key).Tone {
	case "warn":
		return k.Scenarios[1]
	case "bad":
		return k.Scenarios[2]
	}
	return k.Scenarios[0]
}

// KeyOf is the outcome key an example file stands for: its status for an HTTP request, else its outcome.
func (k ExampleKind) KeyOf(status int, outcomeKey string) string {
	if k.Shape == ShapeHTTP {
		if status == 0 {
			return k.OK
		}
		return strconv.Itoa(status)
	}
	if outcomeKey == "" {
		return k.OK
	}
	return outcomeKey
}
