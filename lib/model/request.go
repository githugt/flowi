// SPDX-License-Identifier: Apache-2.0

package model

import "time"

// Body is a request body. At most one field is set.
type Body struct {
	JSON      string
	Text      string
	File      string
	Form      []KeyValue
	Multipart []Field
	// GraphQL is a GraphQL operation: the body is then the JSON object {query, variables, operationName} (for a
	// GET, the same three parameters in the URL). Only an HTTP request has it.
	GraphQL *GraphQL
}

// Empty reports whether the body has no content of any kind.
func (b Body) Empty() bool {
	return b.JSON == "" && b.Text == "" && b.File == "" && len(b.Form) == 0 && len(b.Multipart) == 0 && b.GraphQL == nil
}

// Extraction names a value taken from a response. From is one of body,
// header, cookie or status; the matching selector field is set.
type Extraction struct {
	Name   string
	From   string
	Path   string
	Header string
	Cookie string
	Regex  string
	// Keep says where else the value is remembered, for later sends and runs to read as {{name}}: "request" (this
	// request's own later sends), "collection" (every request and flow of the collection) or "global" (everything in
	// the workspace). "" keeps it for this send only. Kept values live in memory while Flowi runs: they are never
	// written to a file. See KeepScopes.
	Keep string
}

// The scopes a value can be kept in (Extraction.Keep, SetValue.Keep).
const (
	KeepRequest    = "request"
	KeepCollection = "collection"
	KeepGlobal     = "global"
)

// KeepScopes lists the values Extraction.Keep takes, widest last. A set step has no request of its own, so it takes
// only the last two.
func KeepScopes() []string { return []string{KeepRequest, KeepCollection, KeepGlobal} }

// RequestVersion is one complete definition of a request.
type RequestVersion struct {
	Label string
	// Name is a short title for the version ("Before the tax change"); the label
	// ("1.1") stays what it is called everywhere else. Docs is its description.
	Name   string
	Method string
	URL    string
	// Connection names the connection (flowi.yaml or workspace.yaml) the start of the address is taken from. It is a note
	// for Flowi: the address itself is written out above, so the file means the same without it (see Connection).
	Connection string
	Query      []KeyValue
	Headers    []KeyValue
	Body       Body
	Extract    []Extraction
	Assert     []string
	// Expect is the HTTP status the request is meant to answer with: "401", "400-499", "4xx" or a list ("200, 404").
	// Set, the response must match it and the seeded "fail unless 2xx" hook stands aside (see ParseExpect).
	Expect string
	// Trace are assertions on the distributed trace the request produced, read from the tracing backend (trace.url)
	// after the response. A request that has them sends a traceparent header naming a trace of its own (unless the request sets one), so the checks see only its trace. HTTP requests only.
	Trace []TraceCheck
	// Outcomes are the named ways the request can end (see Outcome). None (or an empty list): success and failure.
	Outcomes []Outcome
	Settings Settings
	Hooks    Hooks
	// Variables are the version's default values, read as {{name}} or {{vars.name}}
	// ({{var.name}} is the same thing); the environment's variable of the same name wins.
	Variables []KeyValue
	// Docs is the version's documentation, written as Markdown.
	Docs string
	// Auth, when set, signs or authenticates the request when it is sent: an
	// API key, Digest, OAuth 2.0 or 1.0a, AWS Signature v4, a signed JWT, Hawk
	// or a client certificate. The Authorization header of Headers is the
	// simple form of the same thing.
	Auth *Auth
	// Async, when set, makes this an async (message) request instead of an
	// HTTP one: Method, Query and Body are then unused.
	Async *Async
	// GRPC, when set, makes this a gRPC call instead of an HTTP request. The
	// version's Headers are the call's metadata; Method, URL, Query and Body
	// are unused.
	GRPC *GRPC
	// Dataset, when set, makes this a query of a data store instead of an HTTP
	// request. The version's Headers, Method, URL, Query and Body are unused.
	Dataset *Dataset
	// File, when set, makes this a query over data files (CSV, Excel, Parquet) instead of an HTTP request. A version
	// has one of Dataset and File, not both.
	File *DataFile
}

// SQL is the SQL query of a database or data file version, as the runner takes it: nil for any other kind.
func (v RequestVersion) SQL() *Dataset {
	switch {
	case v.Dataset != nil:
		return v.Dataset
	case v.File != nil:
		d := v.File.AsDataset()
		return &d
	}
	return nil
}

// Async is what an async request version does: it sends a message to a
// channel, receives messages from it, or both (request and reply).
type Async struct {
	Protocol string // ws, sse, mqtt, kafka, amqp or nats
	Server   string // templated; e.g. mqtt://host:1883
	Channel  string // topic, subject, queue, or routing key
	Send     *AsyncSend
	Receive  *AsyncReceive
	// Binding is the protocol's own options (qos, key, exchange, …), in
	// file order; the allowed names depend on the protocol.
	Binding []KeyValue
}

// AsyncSend is the message an async request sends.
type AsyncSend struct {
	Body    Body
	Headers []KeyValue
}

// AsyncReceive says which messages an async request waits for. Count 0 means
// 1, a negative Count means every message until the timeout, and Timeout 0
// means 30s when it runs.
type AsyncReceive struct {
	Count   int
	Timeout time.Duration
	// NoTimeout, only with a negative Count, keeps listening with no timeout until the send is stopped.
	NoTimeout bool
	// Match, when set, is an expression a message must satisfy to count.
	Match string
}

// CanKeepOpen reports whether a request of this kind can keep its connection open between steps: a WebSocket, an event
// stream, MQTT 5 and core NATS can; a queue service, MQTT 3.1.1 and 3.1, and a JetStream stream cannot.
func (a Async) CanKeepOpen() bool {
	binding := func(name string) string {
		for _, kv := range a.Binding {
			if kv.Key == name {
				return kv.Value
			}
		}
		return ""
	}
	switch a.Protocol {
	case ProtocolWS, ProtocolSSE:
		return true
	case ProtocolMQTT:
		return binding("version") == "" || binding("version") == "5"
	case ProtocolNATS:
		return binding("stream") == ""
	}
	return false
}

// Listens reports whether the request receives and can keep its connection open: the kind of request that a flow step
// should keep listening on by default (see RequestCall.Listen).
func (a Async) Listens() bool { return a.Receive != nil && a.CanKeepOpen() }

// The actions an Async version can have.
const (
	AsyncSendOnly     = "send"
	AsyncReceiveOnly  = "receive"
	AsyncRequestReply = "request_reply"
)

// Action is send, receive or request_reply; "" when neither side is set.
func (a Async) Action() string {
	switch {
	case a.Send != nil && a.Receive != nil:
		return AsyncRequestReply
	case a.Send != nil:
		return AsyncSendOnly
	case a.Receive != nil:
		return AsyncReceiveOnly
	}
	return ""
}

// Request is a saved API request with one or more versions. Path is
// relative to requests/ without the .req.yaml suffix, e.g. "auth/login".
type Request struct {
	Meta
	// Tags label the request; the tags of its folders apply as well.
	Tags []string
	// Status is the development status of the request ("review"); "" for none of its own, in which case the nearest
	// folder above it that has one applies (Collection.RequestStatus).
	Status    string
	Path      string
	Operation string // the OpenAPI operationId of its first version; Arazzo steps refer to it
	Default   string
	Versions  []RequestVersion
	Hooks     Hooks
	File      string

	// Edit is the one dirty edit: an autosaved working copy of a version.
	// Runs, serve and the CLI ignore it; only the GUI sends it. EditBase is
	// the label of the version it started from.
	Edit     *RequestVersion
	EditBase string
	// EditOverlay names the flowi overlay the edit was made with laid over
	// its base version: the edit then shows the overlay's changes too, and the
	// window restores the overlay choice with it. "" when there was none.
	EditOverlay string
}
