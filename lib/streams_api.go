// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
	"github.com/githugt/flowi/lib/vault"
)

// Streams records the messages a message request listens for, and sends recorded ones on. The request says where to
// listen (a topic, a queue, a socket, an event stream), with what credentials, and for which messages (its match); a
// capture only decides how long to keep listening and where to put what arrived.
type Streams struct{ w *Workspace }

// Streams returns the Streams facade of the workspace.
func (w *Workspace) Streams() Streams { return Streams{w} }

// Errors of Streams.
var (
	// ErrStreamPath is a file for a capture that is not inside the collection.
	ErrStreamPath = errors.New("a capture file must be inside the collection")
	// ErrNoCapture is a capture file that cannot be read as one.
	ErrNoCapture = errors.New("not a capture file")
	// ErrStreamNotMessages is a request that does not listen for messages.
	ErrStreamNotMessages = errors.New("the request does not receive messages")
	// ErrNoMessageHeaders is a destination asked to carry headers whose protocol has none on its messages.
	ErrNoMessageHeaders = errors.New("the destination's messages have no headers (a WebSocket, an event stream or a Redis channel): forward without copying them")
)

// CaptureOptions say what to listen to and when to stop.
type CaptureOptions struct {
	Collection string // name or id, "" for the only one
	Request    string // the message request to listen with
	Env        string
	// Max stops the capture after this many messages; 0 listens until the request ends or For passes.
	Max int
	// For stops it after this long; 0 for as long as the request listens (its own timeout).
	For time.Duration
	// Into is a file to write what arrived to, a CSV, relative to the collection's folder: a dataset request can read it
	// from there. "" writes nothing. The file is in your collection, so it is as shared as the collection is.
	Into string
	// OnMessage, when set, is called with each message as it arrives (a live tail); it must return quickly.
	OnMessage func(CapturedMessage)
	// confirm, when set, is Forward's: asked once the listening has ended which of the captured messages to acknowledge
	// on the source, one for one. Only a source that holds messages asks it.
	confirm func([]CapturedMessage) []bool
}

// CapturedMessage is one message that arrived.
type CapturedMessage struct {
	Seq       int
	At        time.Time
	Type, Key string
	Partition int32
	Offset    int64
	Headers   map[string]string
	// Body is the message as text, or in base64 when Binary. A secret the run knows is masked, which is also what
	// Forward sends.
	Body   string
	Binary bool
	// carried are the headers its sender set, which Forward can copy to the destination.
	carried []engine.Header
}

// Capture is what a capture listened to.
type Capture struct {
	Request  string
	Messages []CapturedMessage
	// Stopped says why it ended: "max" (Max messages arrived), "time" (For passed) or "ended" (the request ended itself).
	Stopped string
	// File is the file written, when Into was set.
	File string
	// Problems are what the request said went wrong, e.g. it could not connect; the messages that had arrived are kept.
	Problems []string
}

// Capture listens with a message request and keeps what arrives, up to Max messages or For long. The files written
// have a credential-named header, and a JSON field named like one, left out ("(redacted)").
func (fa Streams) Capture(ctx context.Context, o CaptureOptions) (Capture, error) {
	w := fa.w
	target, err := w.Requests().Find(o.Request, o.Collection)
	if err != nil {
		return Capture{}, err
	}
	// A request that does not listen is refused before it is sent: sending an HTTP request or a message to find out would
	// do what it does (log in, post) for nothing.
	if !fa.listens(target) {
		return Capture{}, fmt.Errorf("%s: %w", o.Request, ErrStreamNotMessages)
	}
	// A file that cannot be written is found before listening, not after the messages have arrived and would be lost.
	if o.Into != "" {
		if _, err := fa.collectionFile(target.Collection, o.Into); err != nil {
			return Capture{}, err
		}
	}
	listen, cancel := context.WithCancel(ctx)
	defer cancel()
	if o.For > 0 {
		var stop context.CancelFunc
		listen, stop = context.WithTimeout(listen, o.For)
		defer stop()
	}
	so := SendOptions{Env: o.Env}
	var heard error // why listening had ended when the confirmation began, which may outlast For
	confirmed := false
	if o.confirm != nil {
		so.confirm = func(kept []engine.RecordMessage) []bool {
			confirmed, heard = true, listen.Err()
			if o.Max > 0 && len(kept) > o.Max {
				kept = kept[:o.Max] // what arrived past Max stays on the source
			}
			msgs := make([]CapturedMessage, len(kept))
			for i, m := range kept {
				msgs[i] = capturedFrom(i+1, m)
			}
			return o.confirm(msgs)
		}
	}
	send, err := w.Sending().Send(listen, target, so)
	if err != nil {
		return Capture{}, err
	}
	// The events are what arrived, as they arrive: a send that is stopped keeps no record of its messages.
	var out Capture
	hitMax := false
	for e := range send.Events() {
		if m, ok := e.(engine.MessageReceived); ok && (o.Max <= 0 || len(out.Messages) < o.Max) {
			out.Messages = append(out.Messages, capturedFrom(len(out.Messages)+1, m.Message))
			if o.OnMessage != nil {
				o.OnMessage(out.Messages[len(out.Messages)-1])
			}
			if o.Max > 0 && len(out.Messages) >= o.Max && !hitMax {
				hitMax = true
				cancel()
			}
		}
	}
	res := send.Wait()
	out.Request = o.Request
	if !confirmed {
		heard = listen.Err()
	}
	switch {
	case hitMax:
		out.Stopped = "max"
	case o.For > 0 && errors.Is(heard, context.DeadlineExceeded) && ctx.Err() == nil:
		out.Stopped = "time"
	default:
		out.Stopped = "ended"
	}
	if rec := res.Record; rec != nil && !rec.HasMessages() {
		return Capture{}, fmt.Errorf("%s: %w", o.Request, ErrStreamNotMessages)
	}
	if res.Diags.HasErrors() {
		out.Problems = append(out.Problems, errText(res.Diags.Err()))
	}
	if len(out.Messages) == 0 && len(out.Problems) > 0 && out.Stopped == "ended" {
		return out, errors.New(out.Problems[0])
	}
	if o.Into != "" {
		file, err := fa.Save(target.Collection, o.Into, out.Messages)
		if err != nil {
			return out, err
		}
		out.File = file
	}
	return out, nil
}

// listens says whether the message request waits for messages. A request that cannot be found is taken for one that does:
// the send reports it.
func (fa Streams) listens(target RequestTarget) bool {
	_, r, err := fa.w.requestFor(target)
	if err != nil {
		return true
	}
	v := analysis.DefaultVersionOf(r)
	return v.GRPC != nil || (v.Async != nil && v.Async.Receive != nil)
}

func capturedFrom(seq int, m engine.RecordMessage) CapturedMessage {
	c := CapturedMessage{Seq: seq, At: m.At, Type: m.Type, Key: m.Key, Partition: m.Partition, Offset: m.Offset, Body: m.Body.Text, carried: m.Carried}
	if m.Body.Base64 != "" {
		c.Body, c.Binary = m.Body.Base64, true
	}
	if len(m.Headers) > 0 {
		c.Headers = make(map[string]string, len(m.Headers))
		for _, h := range m.Headers {
			c.Headers[h.Name] = h.Value
		}
	}
	return c
}

// captureColumns are the columns every capture file has, which Replay reads back.
func captureColumns() []string {
	return []string{"seq", "at", "type", "key", "partition", "offset", "headers", "body"}
}

// encodingColumn says how the body of a row is written: "base64" for a binary message, else "". Files written before
// messages could be binary do not have it.
const (
	encodingColumn = "encoding"
	encodingBase64 = "base64"
)

// Save writes messages as a capture file inside the collection (a CSV, as Capture writes with Into): for messages that
// were kept some other way, or changed after they were captured. into is relative to the collection's folder and is
// refused when it leaves it. A header or a JSON field named like a credential is written as "(redacted)". It returns
// the path of the file.
func (fa Streams) Save(collection model.ID, into string, msgs []CapturedMessage) (string, error) {
	file, err := fa.collectionFile(collection, into)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write(append(captureColumns(), encodingColumn))
	for _, m := range msgs {
		headers := map[string]string{}
		for k, v := range m.Headers {
			headers[k] = shownHeader(k, v)
		}
		hj, _ := json.Marshal(headers)
		body, encoding := shownBody(m.Body), ""
		if m.Binary {
			body, encoding = shownBinary(m.Body), encodingBase64
		}
		_ = cw.Write([]string{strconv.Itoa(m.Seq), m.At.UTC().Format(time.RFC3339Nano), m.Type, m.Key, strconv.Itoa(int(m.Partition)), strconv.FormatInt(m.Offset, 10), string(hj), body, encoding})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return "", err
	}
	if err := store.Apply([]store.FileChange{{File: file, New: buf.Bytes()}}); err != nil {
		return "", fmt.Errorf("writing the capture: %w", err)
	}
	return file, nil
}

// shownHeader leaves out the value of a header that is a credential.
func shownHeader(name, value string) string {
	if credname.Sensitive(name) && value != "" {
		return importers.Redacted
	}
	return value
}

// shownBinary is shownBody for a binary message, which is kept in base64.
func shownBinary(encoded string) string {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return encoded
	}
	clean := shownBody(string(raw))
	if clean == string(raw) {
		return encoded
	}
	return base64.StdEncoding.EncodeToString([]byte(clean))
}

// shownBody leaves out the credential-named fields of a JSON message; other messages are as they arrived.
func shownBody(body string) string {
	if !json.Valid([]byte(body)) {
		return body
	}
	var v any
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber() // an id too large for a float64 is written as it arrived
	if dec.Decode(&v) != nil {
		return body
	}
	clean, changed := importers.RedactJSON(v)
	if changed == 0 {
		return body
	}
	data, err := json.Marshal(clean)
	if err != nil {
		return body
	}
	return string(data)
}

// collectionFile resolves a path relative to the collection's folder, refusing one that leaves it.
func (fa Streams) collectionFile(collection model.ID, rel string) (string, error) {
	root, err := fa.w.collectionRoot(collection)
	if err != nil {
		return "", err
	}
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", fmt.Errorf("%q: %w", rel, ErrStreamPath)
	}
	file := filepath.Join(root, filepath.FromSlash(rel))
	// A link inside a cloned collection could point anywhere.
	if _, err := rootpath.Resolve(root, filepath.FromSlash(rel)); errors.Is(err, rootpath.ErrOutside) {
		return "", fmt.Errorf("%q: %w", rel, ErrStreamPath)
	} else if err != nil {
		return "", err
	}
	return file, nil
}

// ReplayOptions say which recorded messages to send, and where.
type ReplayOptions struct {
	Collection string
	// From is a capture file, relative to the collection's folder.
	From string
	// To is the message request that sends: it reads {{payload}}, {{key}}, {{type}} and {{seq}}.
	To  string
	Env string
	// Max sends at most this many; 0 sends them all.
	Max int
	// Dry says what would be sent and sends nothing.
	Dry bool
	// OnProgress, when set, is called after each message has been dealt with (sent, failed or skipped), with how many
	// have been and how many there are in all. It runs on the goroutine that sends and must return quickly.
	OnProgress func(done, total int)
	// sent, when set, is Forward's: called with the place of each message that has really been sent.
	sent func(i int)
	// headers is ForwardOptions.Headers.
	headers bool
}

// Replay is what Replay and Forward did.
type Replay struct {
	// Sent are the messages sent (or, with Dry, that would be).
	Sent int
	// Failed are the messages that could not be sent, with why; the rest were still sent.
	Failed []ReplayFailure
	// Skipped are messages not sent because they carry a masked secret: sending them would send the mask.
	Skipped []int
	// Invalid are messages not sent because they are not valid for what the destination sends (a message that is not
	// JSON, for a destination whose body is JSON), with why; the rest were still sent.
	Invalid []ReplayFailure
	// LeftOut are the names of message headers that were not copied because they are named like a credential, sorted.
	LeftOut []string
}

// ReplayFailure is a message that was not sent.
type ReplayFailure struct {
	Seq    int
	Reason string
}

// Replay sends the messages of a capture file with a message request, one at a time, in order.
func (fa Streams) Replay(ctx context.Context, o ReplayOptions) (Replay, error) {
	target, err := fa.w.Requests().Find(o.To, o.Collection)
	if err != nil {
		return Replay{}, err
	}
	file, err := fa.collectionFile(target.Collection, o.From)
	if err != nil {
		return Replay{}, err
	}
	msgs, err := readCapture(file)
	if err != nil {
		return Replay{}, err
	}
	return fa.publish(ctx, target, msgs, o)
}

// ForwardOptions say what to listen to and where to send what arrives.
type ForwardOptions struct {
	Capture CaptureOptions
	// To is the message request that sends each message, as in ReplayOptions.
	To string
	// Dry listens and says what would be sent, and sends nothing.
	Dry bool
	// Headers copies the headers each message's sender set onto what is sent. Those named like a credential are never
	// copied (Replay.LeftOut names them), and the destination request's own headers win. It is refused for a
	// destination whose messages have no headers.
	Headers bool
}

// Forward listens with one message request and, once it has stopped, sends each message that arrived with another, so
// a topic can be copied to another, a queue drained into a dev one, or production traffic to a test environment.
// Nothing is written unless Capture.Into is set.
//
// A message is removed from a source that holds them (a queue, a consumer group) only when it has been sent. One that
// failed, was skipped or was not valid, and everything of a Dry run, stays there: nothing is lost, and a message can
// arrive twice (when sending outlasts the source's lock, or on Kafka after an earlier one of its partition failed).
func (fa Streams) Forward(ctx context.Context, o ForwardOptions) (Capture, Replay, error) {
	// The destination is found before listening: a mistyped name must not cost a whole capture.
	target, err := fa.w.Requests().Find(o.To, o.Capture.Collection)
	if err != nil {
		return Capture{}, Replay{}, err
	}
	if o.Headers && !fa.destinationOf(target).headers {
		return Capture{}, Replay{}, fmt.Errorf("%s: %w", o.To, ErrNoMessageHeaders)
	}
	send := ReplayOptions{Env: o.Capture.Env, Dry: o.Dry, headers: o.Headers}
	var r Replay
	var sendErr error
	sentWhileHeld := false
	listen := o.Capture
	// A source that holds its messages asks, while it still holds them, which ones to let go of: send them then.
	listen.confirm = func(msgs []CapturedMessage) []bool {
		sentWhileHeld = true
		sent := make([]bool, len(msgs))
		held := send
		held.sent = func(i int) { sent[i] = true }
		r, sendErr = fa.publish(ctx, target, msgs, held)
		return sent
	}
	c, err := fa.Capture(ctx, listen)
	if sentWhileHeld {
		if err == nil {
			err = sendErr
		}
		return c, r, err
	}
	if err != nil {
		return c, Replay{}, err
	}
	r, err = fa.publish(ctx, target, c.Messages, send)
	return c, r, err
}

// PublishOptions say which messages to send, and where.
type PublishOptions struct {
	// Collection is the id of the collection that holds the request To.
	Collection model.ID
	// To is the message request that sends each message, as in ReplayOptions.
	To  string
	Env string
	// Messages are sent in the order given; one that carries a masked secret is skipped, as Forward does.
	Messages []CapturedMessage
	// Dry says what would be sent and sends nothing.
	Dry bool
	// OnProgress is called as in ReplayOptions.
	OnProgress func(done, total int)
}

// Publish sends messages the caller holds (for instance ones it let the person edit) with a message request, one at a
// time, in order. It is Replay without the file.
func (fa Streams) Publish(ctx context.Context, o PublishOptions) (Replay, error) {
	target, err := fa.w.Requests().Find(o.To, string(o.Collection))
	if err != nil {
		return Replay{}, err
	}
	return fa.publish(ctx, target, o.Messages, ReplayOptions{Env: o.Env, Dry: o.Dry, OnProgress: o.OnProgress})
}

// Messages reads the messages of a capture file of the collection, as Replay would send them. from is relative to the
// collection's folder and is refused when it leaves it.
func (fa Streams) Messages(collection model.ID, from string) ([]CapturedMessage, error) {
	file, err := fa.collectionFile(collection, from)
	if err != nil {
		return nil, err
	}
	return readCapture(file)
}

// IsCaptureFile says whether the file at path is a capture file: a CSV whose first line holds the columns of one (what
// Capture and Save write). It reads that line only, and says false for a file that is missing or cannot be read.
func IsCaptureFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	cr := csv.NewReader(io.LimitReader(f, captureHeaderRead))
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return false
	}
	for _, want := range captureColumns() {
		if !slices.Contains(head, want) {
			return false
		}
	}
	return true
}

// captureHeaderRead is how much of a file is read to see its columns.
const captureHeaderRead = 4096

// destination is what a message request sends, as far as a message has to suit it.
type destination struct {
	// json says the request's message is a JSON body, so a message sent with it must be valid JSON.
	json bool
	// headers says its messages can carry headers.
	headers bool
}

// destinationOf says what the message request sends. A request that cannot be found takes anything: the send reports it.
func (fa Streams) destinationOf(target RequestTarget) destination {
	_, r, err := fa.w.requestFor(target)
	if err != nil {
		return destination{headers: true}
	}
	v := analysis.DefaultVersionOf(r)
	a := v.Async
	if a == nil {
		return destination{}
	}
	headers := a.Protocol != model.ProtocolWS && a.Protocol != model.ProtocolSSE
	if a.Protocol == model.ProtocolRedis {
		headers = slices.ContainsFunc(a.Binding, func(kv model.KeyValue) bool { return kv.Key == "mode" && kv.Value == "stream" })
	}
	return destination{json: a.Send != nil && a.Send.Body.JSON != "", headers: headers}
}

// problemWith says why the message cannot be sent to the destination, "" when it can: a destination whose body is
// JSON takes only messages that are JSON.
func (d destination) problemWith(body string) string {
	if !d.json {
		return ""
	}
	var v any
	err := json.Unmarshal([]byte(body), &v)
	if err == nil {
		return ""
	}
	return "not valid JSON, which this destination sends (" + err.Error() + ")"
}

func (fa Streams) publish(ctx context.Context, target RequestTarget, msgs []CapturedMessage, o ReplayOptions) (out Replay, _ error) {
	to := fa.destinationOf(target)
	done := 0
	progress := func() {
		done++
		if o.OnProgress != nil {
			o.OnProgress(done, len(msgs))
		}
	}
	leftOut := map[string]bool{}
	defer func() { out.LeftOut = slices.Sorted(maps.Keys(leftOut)) }()
	for i, m := range msgs {
		if o.Max > 0 && out.Sent+len(out.Failed) >= o.Max {
			break
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		body := m.Body
		if m.Binary {
			raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(m.Body))
			if err != nil {
				out.Invalid = append(out.Invalid, ReplayFailure{Seq: m.Seq, Reason: "a binary message is written in base64, and this is not"})
				progress()
				continue
			}
			body = string(raw)
		}
		var headers []engine.Header
		masked := strings.Contains(body, vault.Mask)
		if o.headers {
			for _, h := range m.carried {
				if credname.Sensitive(h.Name) {
					leftOut[h.Name] = true
					continue
				}
				masked = masked || strings.Contains(h.Value, vault.Mask)
				headers = append(headers, h)
			}
		}
		if masked {
			out.Skipped = append(out.Skipped, m.Seq)
			progress()
			continue
		}
		if why := to.problemWith(body); why != "" {
			out.Invalid = append(out.Invalid, ReplayFailure{Seq: m.Seq, Reason: why})
			progress()
			continue
		}
		if o.Dry {
			out.Sent++
			progress()
			continue
		}
		send, err := fa.w.Sending().Send(ctx, target, SendOptions{Env: o.Env, messageHeaders: headers, literal: map[string]string{"payload": body, "key": m.Key, "type": m.Type, "seq": strconv.Itoa(m.Seq)}})
		if err != nil {
			return out, err
		}
		for range send.Events() {
		}
		res := send.Wait()
		if res.Status != engine.StatusPassed {
			reason := string(res.Status)
			if res.Diags.HasErrors() {
				reason = errText(res.Diags.Err())
			}
			out.Failed = append(out.Failed, ReplayFailure{Seq: m.Seq, Reason: reason})
			progress()
			continue
		}
		out.Sent++
		if o.sent != nil {
			o.sent(i)
		}
		progress()
	}
	return out, nil
}

// readCapture reads a capture file back.
func readCapture(file string) ([]CapturedMessage, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("reading the capture: %w", err)
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	head, err := cr.Read()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), ErrNoCapture)
	}
	col := map[string]int{}
	for i, h := range head {
		col[h] = i
	}
	if _, ok := col["body"]; !ok {
		return nil, fmt.Errorf("%s has no body column: %w", filepath.Base(file), ErrNoCapture)
	}
	get := func(rec []string, name string) string {
		if i, ok := col[name]; ok && i < len(rec) {
			return rec[i]
		}
		return ""
	}
	var out []CapturedMessage
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(file), ErrNoCapture)
		}
		seq, _ := strconv.Atoi(get(rec, "seq"))
		if seq == 0 {
			seq = len(out) + 1
		}
		out = append(out, CapturedMessage{Seq: seq, Type: get(rec, "type"), Key: get(rec, "key"), Body: get(rec, "body"), Binary: get(rec, encodingColumn) == encodingBase64})
	}
	return out, nil
}
