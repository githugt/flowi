// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"encoding/base64"
	"errors"

	"google.golang.org/grpc/codes"

	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

// Playback answers, in a replay, the calls that do not go through Deps.Transport: message, gRPC, database and data file
// requests and GraphQL subscriptions.
type Playback interface {
	// Take gives the record of the next such call of the request: one of kind (a Record's Kind), preferably the one that
	// sent what sent says. ok is false when the recording has none left. It must be safe for concurrent use.
	Take(kind, requestPath, version string, sent SentRequest) (rec Record, ok bool)
}

// playable reports whether the version's exchange goes through Deps.Transport, so a replay can answer it there: an HTTP
// request, or a GraphQL query or mutation. A family added later is not playable until it is listed here.
func (x *execution) playable() bool {
	switch x.exchange().(type) {
	case httpExchange:
		return true
	case graphQLExchange:
		return !isSubscription(x.version)
	}
	return false
}

// playBack stands in for a call that cannot go through the transport: it is answered from its record, without
// connecting to or reading anything, and then treated as the live answer would be (messages, extractions, checks and
// post-hooks). A call with no record fails as ErrNotRecorded does for HTTP.
//
// Before: a replay failed every such step, so a run with one message or database step could not be shown again.
func (x *execution) playBack(ctx context.Context, post []HookRef) {
	call := x.renderForPlayback()
	var rec Record
	found := false
	if x.r.deps.Playback != nil && call.kind != "" {
		rec, found = x.r.deps.Playback.Take(call.kind, x.c.request.Path, x.version.Label, call.sent)
	}
	if call.problems.HasErrors() {
		x.fail(StatusError, call.problems) // it would not have been sent: say why, as a live send does
		return
	}
	if !found {
		x.fail(StatusError, diag.List{diag.New(diag.CodeReplayNotPlayed, diag.Location{}, map[string]string{"request": x.c.request.Path})})
		return
	}
	rec.ID, rec.RunID, rec.At = x.r.deps.NewID(), x.r.runID, x.r.deps.Clock()
	rec.CollectionID, rec.RequestID = x.c.collection.Manifest.ID, x.c.request.ID
	x.r.emit(RequestSent{RunID: x.r.runID, Path: x.c.path, RequestID: string(x.c.request.ID), RequestPath: x.c.request.Path,
		Version: x.version.Label, VersionSource: x.source, Method: rec.Request.Method, URL: x.r.secrets.String(rec.Request.URL), Attempt: 1, Depth: x.c.depth})
	hookErr := x.playMessages(ctx, rec)
	if ctx.Err() != nil || rec.Outcome == OutcomeCancelled {
		x.fail(StatusCancelled, nil)
		return
	}
	x.record = &rec
	failure := ""
	if len(rec.Attempts) > 0 {
		failure = rec.Attempts[len(rec.Attempts)-1].Error
	}
	x.r.emit(ResponseReceived{RunID: x.r.runID, Path: x.c.path, RequestID: string(x.c.request.ID), Duration: rec.Timings.Total, Attempt: 1,
		Depth: x.c.depth, Outcome: rec.Outcome, Error: failure})
	x.observeRecord(rec)
	// A gRPC call whose server answered with an error status has that outcome and no failure: it is checked like any answer.
	if failure != "" || hookErr != nil {
		if rec.Outcome != OutcomeStopped && hookErr == nil { // a failed message hook has reported itself
			x.failRecorded(rec, failure, call.receive)
		}
		x.save()
		return
	}
	x.extractOutputs()
	x.checkAssertions()
	x.checkSubscriptionErrors()
	// Without a failure, fewer messages than asked for means the server ended the subscription itself.
	x.warnSubscriptionEnded(transport.Result{Received: make([]transport.Message, receivedIn(rec)), Ended: true}, call.receive)
	x.runPhase(ctx, post, nodes.PhasePost)
	if ctx.Err() == nil {
		x.save()
		x.checkSchemas()
	}
}

// playbackCall is what a replayed step would have sent.
type playbackCall struct {
	kind     string // the Record kind; "" for an exchange with no recorded form
	sent     SentRequest
	receive  model.AsyncReceive // message requests and subscriptions
	problems diag.List
}

// renderForPlayback renders what the step would send, to find its record by. Nothing is connected to.
func (x *execution) renderForPlayback() playbackCall {
	switch x.exchange().(type) {
	case rpcExchange:
		b, diags := x.renderGRPC(false)
		return playbackCall{kind: KindGRPC, sent: b.sent, problems: append(diags, x.r.secrets.problems(x.env, b.missing)...)}
	case messagingExchange:
		b, diags := x.renderAsync(false)
		return playbackCall{kind: KindAsync, sent: b.sent, receive: b.receive, problems: append(diags, x.r.secrets.problems(x.env, b.missing)...)}
	case graphQLExchange:
		b, diags := x.renderSubscription(false)
		return playbackCall{kind: KindAsync, sent: b.sent, receive: b.receive, problems: append(diags, x.r.secrets.problems(x.env, b.missing)...)}
	case datasetExchange:
		b, diags := x.renderDataset(false)
		return playbackCall{kind: KindDataset, sent: b.sent, problems: append(diags, x.r.secrets.problems(x.env, b.missing)...)}
	}
	return playbackCall{}
}

// playMessages reports the recorded messages as they arrived the first time, and runs the message hooks on them. The
// error is a hook's, which has reported itself and ends the step.
func (x *execution) playMessages(ctx context.Context, rec Record) error {
	seq := 0
	for _, m := range rec.Messages {
		if m.Direction != directionRecvd {
			continue
		}
		seq++
		x.r.emit(MessageReceived{RunID: x.r.runID, Path: x.c.path, RequestID: string(x.c.request.ID), Seq: seq, Depth: x.c.depth, Message: m})
		if len(x.messageHooks) > 0 {
			if err := x.runMessageHooks(ctx, seq, transportMessage(m)); err != nil {
				return err
			}
		}
	}
	return nil
}

func receivedIn(rec Record) int {
	n := 0
	for _, m := range rec.Messages {
		if m.Direction == directionRecvd {
			n++
		}
	}
	return n
}

// observeRecord makes the recorded answer visible to extraction, assertions and post-hooks, as the live one is.
func (x *execution) observeRecord(rec Record) {
	switch rec.Kind {
	case KindAsync:
		x.observeAsync(transport.Result{Total: rec.Timings.Total})
	case KindGRPC:
		x.observeGRPC(grpcx.Result{Total: rec.Timings.Total})
	case KindDataset:
		body, _ := rec.Body.Scoped().(map[string]any)
		if rec.Body.Parsed() == nil {
			body = map[string]any{}
		}
		x.observeRows(body, rec.Timings.Total)
	}
}

// failRecorded reports the failure the recording ended in, in the words the live call would use.
func (x *execution) failRecorded(rec Record, failure string, rc model.AsyncReceive) {
	err := errors.New(failure)
	received := receivedIn(rec)
	switch rec.Kind {
	case KindDataset:
		if rec.Outcome == OutcomeTimeout {
			err = dataset.ErrTimeout
		}
		x.failDataset(err)
	case KindGRPC:
		if rec.Outcome == OutcomeTimeout {
			err = transport.ErrTimeout
		}
		x.failGRPC(err, builtGRPC{}, grpcx.Result{Code: codes.Unknown, Messages: make([]transport.Message, 0, received)})
	default:
		if rec.Outcome == OutcomeTimeout {
			err = transport.ErrTimeout
		}
		x.failAsync(err, transport.Result{Received: make([]transport.Message, received)}, rc)
	}
}

// transportMessage is a recorded message as a transport hands one over.
func transportMessage(m RecordMessage) transport.Message {
	out := transport.Message{Direction: m.Direction, At: m.At, Type: m.Type, Key: m.Key, Partition: m.Partition, Offset: m.Offset, Sequence: m.Sequence,
		Body: []byte(m.Body.Text)}
	if m.Body.Base64 != "" {
		out.Body, _ = base64.StdEncoding.DecodeString(m.Body.Base64)
	}
	for _, h := range m.Headers {
		out.Headers = append(out.Headers, transport.Header{Name: h.Name, Value: h.Value})
	}
	return out
}
