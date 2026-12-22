// SPDX-License-Identifier: Apache-2.0

package blueprint

import (
	"reflect"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// Variant is a sort of request that starts with hooks of its own: an HTTP read and a write, a GraphQL mutation, a
// server-streaming gRPC call. It is read off the request version itself (VariantOf); no file records it.
type Variant struct {
	ID          string // "http-write"
	Kind        string // the kind it falls back to: "http", "async", "grpc" or "dataset"
	Group       string // "HTTP", "gRPC": what the variants are listed under
	Label       string // "Write"
	Description string // what its hooks do
}

// The variants.
const (
	VariantHTTPRead            = "http-read"
	VariantHTTPWrite           = "http-write"
	VariantGraphQLQuery        = "graphql-query"
	VariantGraphQLMutation     = "graphql-mutation"
	VariantGraphQLSubscription = "graphql-subscription"
	VariantGRPCUnary           = "grpc-unary"
	VariantGRPCServerStream    = "grpc-server-stream"
	VariantGRPCClientStream    = "grpc-client-stream"
	VariantGRPCBidi            = "grpc-bidi"
	VariantMessageSend         = "message-send"
	VariantMessageReceive      = "message-receive"
	VariantMessageReply        = "message-reply"
	VariantDatabase            = "database"
	VariantDataFile            = "datafile"
)

// Variants lists every variant, grouped, in the order they are shown.
func Variants() []Variant {
	return []Variant{
		{VariantHTTPRead, "http", "HTTP", "Read", "GET, HEAD, OPTIONS: logs the status and fails unless it is 2xx."},
		{VariantHTTPWrite, "http", "HTTP", "Write", "POST, PUT, PATCH, DELETE: logs the call and the Location header, and fails unless the status is 2xx."},
		{VariantGraphQLQuery, "http", "GraphQL", "Query", "Fails unless the status is 2xx and the answer has data."},
		{VariantGraphQLMutation, "http", "GraphQL", "Mutation", "Logs the call, then fails unless the status is 2xx and the answer has data."},
		{VariantGraphQLSubscription, "async", "GraphQL", "Subscription", "Logs the events received and fails unless the run ended ok."},
		{VariantGRPCUnary, "grpc", "gRPC", "Unary", "Fails unless the code is OK."},
		{VariantGRPCServerStream, "grpc", "gRPC", "Server streaming", "Fails unless the code is OK and at least one message arrived."},
		{VariantGRPCClientStream, "grpc", "gRPC", "Client streaming", "Logs the call and fails unless the code is OK."},
		{VariantGRPCBidi, "grpc", "gRPC", "Bidirectional streaming", "Logs the messages received and fails unless the code is OK."},
		{VariantMessageSend, "async", "Message", "Send", "Logs the channel and fails unless the message was sent."},
		{VariantMessageReceive, "async", "Message", "Receive", "Logs what it waits on and what arrived, and fails unless the run ended ok."},
		{VariantMessageReply, "async", "Message", "Send and receive", "Logs the reply and fails unless the run ended ok."},
		{VariantDatabase, "dataset", "Database", "Query", "Logs the row count and fails unless the query ran."},
		{VariantDataFile, "dataset", "Data file", "Query", "Logs the file and the row count, and fails unless the query ran."},
	}
}

// FindVariant is the variant with that id.
func FindVariant(id string) (Variant, bool) {
	i := slices.IndexFunc(Variants(), func(v Variant) bool { return v.ID == id })
	if i < 0 {
		return Variant{}, false
	}
	return Variants()[i], true
}

// VariantOf is the variant of the request version v.
func VariantOf(v model.RequestVersion) string {
	switch v.Family() {
	case model.FamilyRPC:
		return grpcVariant(*v.GRPC)
	case model.FamilyDataset:
		return VariantDatabase
	case model.FamilyFile:
		return VariantDataFile
	case model.FamilyMessaging:
		switch v.Async.Action() {
		case model.AsyncSendOnly:
			return VariantMessageSend
		case model.AsyncRequestReply:
			return VariantMessageReply
		}
		return VariantMessageReceive
	case model.FamilyGraphQL:
		return graphQLVariant(v)
	}
	switch strings.ToUpper(v.Method) {
	case "", "GET", "HEAD", "OPTIONS", "QUERY":
		return VariantHTTPRead
	}
	return VariantHTTPWrite
}

func graphQLVariant(v model.RequestVersion) string {
	switch {
	case v.IsSubscription():
		return VariantGraphQLSubscription
	case v.IsMutation():
		return VariantGraphQLMutation
	}
	return VariantGraphQLQuery
}

// grpcVariant tells the call kind from what the version says: a method that streams from the client is given a list of
// messages, and one that streams to it says which messages to keep.
func grpcVariant(g model.GRPC) string {
	many := strings.HasPrefix(strings.TrimSpace(g.Body.JSON+g.Body.Text), "[")
	switch {
	case many && g.Receive != nil:
		return VariantGRPCBidi
	case many:
		return VariantGRPCClientStream
	case g.Receive != nil:
		return VariantGRPCServerStream
	}
	return VariantGRPCUnary
}

// VariantDefaults are the built-in blueprints a new request of a variant starts with: the pre hooks, when the variant
// has any, then the post hooks. It is nil for an unknown id.
func VariantDefaults(id string) []model.Blueprint {
	v, ok := FindVariant(id)
	if !ok {
		return nil
	}
	name := strings.ToLower(v.Group + " " + v.Label)
	var out []model.Blueprint
	if line := preLine(id); line != "" {
		out = append(out, model.Blueprint{
			Meta: model.Meta{Name: "Default " + name + " pre hook", Description: "Logs the request before it runs."}, Phase: "pre",
			Body: model.Flow{Nodes: []model.Node{logNode("request", line)}},
		})
	}
	post := postOf(id)
	post.Meta = model.Meta{Name: "Default " + name + " post hook", Description: v.Description}
	return append(out, post)
}

// preLine is what a variant's pre hook logs, "" for a variant with none.
func preLine(id string) string {
	switch id {
	case VariantHTTPRead, VariantGraphQLQuery:
		return ""
	case VariantGraphQLSubscription:
		return "Subscribing to {{request.url}}"
	case VariantMessageSend:
		return "Sending to {{request.url}}"
	case VariantMessageReceive:
		return "Waiting on {{request.url}}"
	case VariantDatabase:
		return "Query {{request.method}} {{request.url}}"
	case VariantDataFile:
		return "Reading {{request.url}}"
	}
	return "Request {{request.method}} {{request.url}}"
}

// postOf is the post hook of a variant, without its name.
func postOf(id string) model.Blueprint {
	switch id {
	case VariantHTTPWrite:
		bp := Default()
		bp.Body.Nodes[0] = logNode("response", `Response {{response.status}} {{response.headers.location ?? ""}}`)
		return bp
	case VariantGraphQLQuery, VariantGraphQLMutation:
		bp := Default()
		bp.Body.Nodes = append(bp.Body.Nodes, hasData())
		return bp
	case VariantGraphQLSubscription, VariantMessageReceive:
		return DefaultAsync()
	case VariantMessageSend:
		bp := DefaultAsync()
		bp.Body.Nodes[0] = logNode("response", "Sent: {{outcome}}")
		return bp
	case VariantMessageReply:
		bp := DefaultAsync()
		bp.Body.Nodes[0] = logNode("response", "Reply {{outcome}}: {{body}}")
		return bp
	case VariantGRPCUnary, VariantGRPCClientStream:
		return DefaultGRPC()
	case VariantGRPCServerStream, VariantGRPCBidi:
		bp := DefaultGRPC()
		bp.Body.Nodes[0] = logNode("response", "Response {{code}}, {{received}} received")
		if id == VariantGRPCServerStream {
			bp.Body.Nodes = append(bp.Body.Nodes, assertNode("got-messages", "received > 0", "Expected at least one message"))
		}
		return bp
	case VariantDatabase, VariantDataFile:
		return DefaultDataset()
	}
	return Default()
}

func logNode(id, value string) model.Node {
	return model.Node{ID: id, Type: "log", Params: []model.Field{{Key: "value", Value: value}}}
}

func assertNode(id, check, message string) model.Node {
	return model.Node{ID: id, Type: "assert", Params: []model.Field{{Key: "check", Value: check}, {Key: "message", Value: message}}}
}

func hasData() model.Node {
	return assertNode("has-data", "response.body.data != nil", "Expected the answer to have data")
}

// DefaultPost is the built-in post hook of the variant of request v is. The variant decides what "it went well" reads: an
// HTTP status, a gRPC status code, or the outcome of a message exchange or a query.
func DefaultPost(v model.RequestVersion) model.Blueprint {
	defaults := VariantDefaults(VariantOf(v))
	return defaults[len(defaults)-1]
}

// Seeded is the built-in post hook node that n is, unchanged; false for any node the user wrote or edited.
func Seeded(n model.Node) bool {
	for _, v := range Variants() {
		defaults := VariantDefaults(v.ID)
		if slices.ContainsFunc(defaults[len(defaults)-1].Body.Nodes, func(s model.Node) bool { return reflect.DeepEqual(s, n) }) {
			return true
		}
	}
	return false
}

// ExpectsSuccess reports whether n is a seeded check that a request which expects another status must not run: the
// status check, and the check that a GraphQL answer has data.
func ExpectsSuccess(n model.Node) bool {
	return IsStatusCheck(n) || reflect.DeepEqual(n, hasData())
}
