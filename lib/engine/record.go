// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/unicode"

	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/vault"
)

// Header is one header line, kept in order.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Body is a request or response body as recorded.
type Body struct {
	Text        string `json:"text,omitempty"`        // UTF-8 bodies
	Base64      string `json:"base64,omitempty"`      // other bodies
	JSON        any    `json:"json,omitempty"`        // parsed, when the body is JSON
	ParseErr    string `json:"parse_error,omitempty"` // the body claimed JSON but is not
	File        string `json:"file,omitempty"`        // a streamed download, or an uploaded file
	SHA256      string `json:"sha256,omitempty"`
	Size        int64  `json:"size"`
	RawSize     int64  `json:"raw_size,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	// Encoding is the Content-Encoding the transport decoded ("gzip", "br"): Size is after it, RawSize before.
	Encoding string `json:"encoding,omitempty"`
	// Charset names the encoding Text was decoded from, when it was not UTF-8 ("windows-1252", "utf-16le").
	Charset string `json:"charset,omitempty"`
	// Dropped says why the content was left out of a stored copy ("over 256 KiB"); Size and SHA256 still describe it.
	Dropped string `json:"dropped,omitempty"`
}

// SentRequest is the request as actually sent, masked.
type SentRequest struct {
	Method string   `json:"method"`
	URL    string   `json:"url"`
	Header []Header `json:"headers,omitempty"`
	Body   *Body    `json:"body,omitempty"`
}

// Hop is one redirect.
type Hop struct {
	Status   int      `json:"status"`
	URL      string   `json:"url"`
	Location string   `json:"location"`
	Header   []Header `json:"headers,omitempty"`
	// Forwarded names the credential headers sent on to Location although
	// it is another origin, because http.redirect_credentials or
	// http.redirect_keep_headers allows it.
	Forwarded []string `json:"forwarded,omitempty"`
}

// Timings of the final attempt.
type Timings struct {
	DNS     time.Duration `json:"dns"`
	Connect time.Duration `json:"connect"`
	TLS     time.Duration `json:"tls"`
	TTFB    time.Duration `json:"ttfb"`
	Total   time.Duration `json:"total"`
}

// AttemptRecord is one attempt: a status, or the error that stopped it.
type AttemptRecord struct {
	Status   int           `json:"status,omitempty"`
	Error    string        `json:"error,omitempty"`
	Duration time.Duration `json:"duration"`
	Wait     time.Duration `json:"wait,omitempty"`
}

// Record is a response record (design §6.4). Its JSON form is the saved
// response format.
type Record struct {
	ID            string   `json:"id"`
	RunID         string   `json:"run_id"`
	CollectionID  model.ID `json:"collection_id"`
	RequestID     model.ID `json:"request_id"`
	RequestPath   string   `json:"request_path"`
	Version       string   `json:"version"`
	VersionSource string   `json:"version_source"` // pinned | preferred | default | highest
	// Overlay names the flowi overlay the request was sent with, if any.
	Overlay   string          `json:"overlay,omitempty"`
	At        time.Time       `json:"at"`
	Request   SentRequest     `json:"request"`
	Status    int             `json:"status"`
	Proto     string          `json:"proto,omitempty"`
	Header    []Header        `json:"headers,omitempty"`
	Body      Body            `json:"body"`
	Redirects []Hop           `json:"redirects,omitempty"`
	Timings   Timings         `json:"timings"`
	Attempts  []AttemptRecord `json:"attempts"`
	Outputs   map[string]any  `json:"outputs,omitempty"`

	// Kind is "async" for an async request; "" is an HTTP one. An async
	// record has Status 0, Request.Method is the protocol and Outcome says
	// how it ended. Body is the first message received (else the one sent).
	Kind     string          `json:"kind,omitempty"`
	Outcome  string          `json:"outcome,omitempty"`
	Messages []RecordMessage `json:"messages,omitempty"`

	// A gRPC record ("grpc" kind) is also message based: Messages holds the
	// request as sent and the responses, Header the response metadata, and
	// these the final status (its name, e.g. NOT_FOUND, and message) and the
	// trailers. Status stays 0.
	GRPCCode    string   `json:"grpc_code,omitempty"`
	GRPCMessage string   `json:"grpc_message,omitempty"`
	Trailers    []Header `json:"trailers,omitempty"`
}

// HasMessages reports whether the record is message based (async or gRPC)
// and so has an Outcome and Messages instead of a status.
func (r *Record) HasMessages() bool { return r.Kind == KindAsync || r.Kind == KindGRPC }

// RecordMessage is one message of an async record, masked.
type RecordMessage struct {
	Direction string    `json:"direction"` // sent | received
	At        time.Time `json:"at"`
	Headers   []Header  `json:"headers,omitempty"`
	Body      Body      `json:"body"`
	// Type is the protocol's name for the kind of message (an SSE event name, a WebSocket frame kind), when it has one.
	Type      string `json:"type,omitempty"`
	Key       string `json:"key,omitempty"`
	Partition int32  `json:"partition,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
	Sequence  uint64 `json:"sequence,omitempty"`
}

// The kinds of record, and the outcomes of an async one.
const (
	KindAsync      = "async"
	KindGRPC       = "grpc"
	KindDataset    = "dataset"
	OutcomeOK      = "ok"
	OutcomeTimeout = "timeout"
	OutcomeError   = "error"
	// OutcomeCancelled is a message-based run the user stopped; the messages that
	// had arrived are kept.
	OutcomeCancelled = "cancelled"
	// OutcomeStopped is a message-based run a message hook ended: the messages kept up to
	// the one that failed its check are the record.
	OutcomeStopped = "stopped"
	directionSent  = transport.DirectionSent
	directionRecvd = transport.DirectionReceived
)

func (m RecordMessage) masked(mk vault.Masker) RecordMessage {
	out := m
	out.Headers = maskHeaders(m.Headers, mk)
	out.Body = m.Body.masked(mk)
	out.Key = mk.String(m.Key)
	return out
}

// Masked returns a deep copy with every known secret masked in every
// string the record holds.
func (r Record) Masked(m vault.Masker) Record {
	out := r
	out.Request = r.Request.masked(m)
	out.Header = maskHeaders(r.Header, m)
	out.Body = r.Body.masked(m)
	out.Redirects = make([]Hop, len(r.Redirects))
	for i, h := range r.Redirects {
		out.Redirects[i] = Hop{Status: h.Status, URL: m.String(h.URL), Location: m.String(h.Location), Header: maskHeaders(h.Header, m), Forwarded: h.Forwarded}
	}
	if r.Redirects == nil {
		out.Redirects = nil
	}
	out.Attempts = slices.Clone(r.Attempts)
	for i := range out.Attempts {
		out.Attempts[i].Error = m.String(out.Attempts[i].Error)
	}
	if r.Outputs != nil {
		out.Outputs = maskValue(r.Outputs, m).(map[string]any)
	}
	if r.Messages != nil {
		out.Messages = make([]RecordMessage, len(r.Messages))
		for i, msg := range r.Messages {
			out.Messages[i] = msg.masked(m)
		}
	}
	return out
}

func (s SentRequest) masked(m vault.Masker) SentRequest {
	out := SentRequest{Method: s.Method, URL: m.String(s.URL), Header: maskHeaders(s.Header, m)}
	if s.Body != nil {
		b := s.Body.masked(m)
		out.Body = &b
	}
	return out
}

func (b Body) masked(m vault.Masker) Body {
	out := b
	out.Text = m.String(b.Text)
	out.ParseErr = m.String(b.ParseErr)
	out.JSON, _ = maskShared(b.JSON, m)
	if b.Base64 != "" {
		if raw, err := base64.StdEncoding.DecodeString(b.Base64); err == nil {
			out.Base64 = base64.StdEncoding.EncodeToString(m.Bytes(raw))
		}
	}
	return out
}

func maskHeaders(hs []Header, m vault.Masker) []Header {
	if hs == nil {
		return nil
	}
	out := make([]Header, len(hs))
	for i, h := range hs {
		out[i] = Header{Name: h.Name, Value: m.String(h.Value)}
	}
	return out
}

// maskValue deep-copies a decoded JSON value with its strings masked.
func maskValue(v any, m vault.Masker) any {
	switch x := v.(type) {
	case string:
		return m.String(x)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[m.String(k)] = maskValue(val, m)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = maskValue(val, m)
		}
		return out
	}
	return v
}

// maskShared is maskValue for a value nobody changes in place (a decoded body): it copies only the maps and lists on
// the way to a string that changed, and shares the rest with v. It reports whether anything changed.
// Before: a body was deep-copied for every send, so a 320 KB response cost about 8 million allocations per 1000 sends
// whether or not it held a secret, and a secret is rarely in the body.
func maskShared(v any, m vault.Masker) (any, bool) {
	switch x := v.(type) {
	case string:
		if out := m.String(x); out != x {
			return out, true
		}
		return v, false // v itself: boxing x again would allocate for every string of the body
	case map[string]any:
		var out map[string]any // a copy, made at the first entry that changes
		for k, val := range x {
			nk := m.String(k)
			nv, changed := maskShared(val, m)
			if nk == k && !changed {
				continue
			}
			if out == nil {
				out = maps.Clone(x)
			}
			if nk != k {
				delete(out, k)
			}
			out[nk] = nv
		}
		if out == nil {
			return x, false
		}
		return out, true
	case []any:
		var out []any
		for i, val := range x {
			nv, changed := maskShared(val, m)
			if !changed {
				continue
			}
			if out == nil {
				out = slices.Clone(x)
			}
			out[i] = nv
		}
		if out == nil {
			return x, false
		}
		return out, true
	}
	return v, false
}

// headerList flattens an http.Header in a stable order (by name).
func headerList(h http.Header) []Header {
	names := make([]string, 0, len(h))
	for name := range h {
		names = append(names, name)
	}
	slices.Sort(names)
	var out []Header
	for _, name := range names {
		for _, v := range h[name] {
			out = append(out, Header{Name: name, Value: v})
		}
	}
	return out
}

// responseBody records a received body: text or base64, parsed when it is
// JSON, and parse errors kept rather than failing the record.
func responseBody(resp *httpx.Response) Body {
	ctype := resp.Header.Get("Content-Type")
	b := Body{File: resp.File, SHA256: resp.SHA256, Size: resp.Size, RawSize: resp.RawSize, ContentType: ctype, Encoding: resp.Encoding}
	if resp.File != "" {
		return b
	}
	text, charset, ok := decodeText(ctype, resp.Body)
	if ok {
		b.Text, b.Charset = text, charset
	} else {
		b.Base64 = base64.StdEncoding.EncodeToString(resp.Body)
	}
	body := jsonSource(resp.Body, charset, ok, text)
	if len(resp.Body) == 0 || !looksJSON(ctype, body) {
		return b
	}
	parsed, err := decodeJSON(body)
	if err != nil {
		b.ParseErr = err.Error()
		return b
	}
	b.JSON = parsed
	return b
}

// jsonSource is the bytes the JSON decoder reads for a body whose text decodeText gave. A byte-order mark or another
// charset would break the decoder, so those read the decoded text. Before: the text was always copied back to bytes,
// a second copy of every JSON response; a plain UTF-8 body (the usual one) is read in place now.
func jsonSource(raw []byte, charset string, isText bool, text string) []byte {
	switch {
	case !isText:
		return raw
	case charset != "":
		return []byte(text)
	case bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}):
		return raw[3:] //nolint:gosec // HasPrefix above guarantees the three bytes
	}
	return raw
}

// decodeText reads a body as text: UTF-8 (a byte-order mark dropped), UTF-16 by its mark, or the charset the
// Content-Type names. charset is "" for UTF-8. ok is false for a body that is not text in any of those.
//
// Before: only valid UTF-8 counted as text, so a Latin-1 or Shift-JIS page showed as binary, and a BOM made a JSON
// body fail to parse.
func decodeText(contentType string, body []byte) (text, charset string, ok bool) {
	switch {
	case bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}):
		body = body[3:]
	case bytes.HasPrefix(body, []byte{0xFF, 0xFE}) && textual(contentType):
		return decodeWith(unicode.UTF16(unicode.LittleEndian, unicode.UseBOM), "utf-16le", body)
	case bytes.HasPrefix(body, []byte{0xFE, 0xFF}) && textual(contentType):
		return decodeWith(unicode.UTF16(unicode.BigEndian, unicode.UseBOM), "utf-16be", body)
	}
	if _, params, err := mime.ParseMediaType(contentType); err == nil {
		if name := params["charset"]; name != "" && !strings.EqualFold(name, "utf-8") && !strings.EqualFold(name, "utf8") {
			if enc, err := htmlindex.Get(name); err == nil {
				if canonical, _ := htmlindex.Name(enc); canonical != "utf-8" {
					return decodeWith(enc, canonical, body)
				}
			}
		}
	}
	if utf8.Valid(body) {
		return string(body), "", true
	}
	return "", "", false
}

// textual is true for a media type that carries text, or none at all. Binary types are not sniffed for a UTF-16
// mark: four bytes of a PNG or a protobuf can start with one.
func textual(contentType string) bool {
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return contentType == ""
	}
	return strings.HasPrefix(media, "text/") || strings.Contains(media, "json") || strings.Contains(media, "xml") ||
		strings.Contains(media, "javascript")
}

func decodeWith(enc encoding.Encoding, name string, body []byte) (string, string, bool) {
	out, err := enc.NewDecoder().Bytes(body)
	if err != nil || !utf8.Valid(out) {
		return "", "", false
	}
	return string(out), name, true
}

// decodeJSON parses a body keeping numbers exact (json.Number): float64
// would corrupt integer ids above 2^53, and the record is what is saved
// and compared later.
func decodeJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the JSON value")
	}
	return v, nil
}

// lastScoped is the last body scopeBody converted. The source is kept with it (a tree kept alive cannot have its
// address reused by another), so a hit means the very same tree. One entry is enough: the conversions that repeat are
// those of one record in a row, and a few more at the same moment only lose the saving, not correctness.
//
// Before: the entry stayed until the next send, so the last response body (source and converted copy, up to hundreds
// of megabytes) was held for the life of the process. Now it is dropped scopedMemoTTL after it was made, which is
// longer than the steps of one send read it. The memo cannot live on the record yet: scopeBody is called with the
// bare tree from several engine files, so tying it to the record means changing their calls.
var lastScoped struct { //nolint:gochecknoglobals // a one-entry memo guarded by its own mutex
	mu       sync.Mutex
	src, out any
	ptr      uintptr
	n        int
	gen      uint64 // which store made the entry, so an old timer never drops a newer one
}

// scopedMemoTTL is how long the converted body is kept after it was made.
const scopedMemoTTL = 20 * time.Second

// scopeBody is scopeValue for the decoded body of a record, which several steps of one send read in turn: the send
// itself, then its checks, extractions, outcomes and reads, again when the window asks what a check would say.
// Before: each of those made its own copy of the whole tree, five or more per send for a big response. The result is
// shared, so callers must only read it, as they already do: nothing changes a body in place.
func scopeBody(v any) any {
	var ptr uintptr
	var n int
	switch x := v.(type) {
	case map[string]any:
		ptr, n = reflect.ValueOf(x).Pointer(), len(x)
	case []any:
		ptr, n = reflect.ValueOf(x).Pointer(), len(x)
	default:
		return scopeValue(v)
	}
	lastScoped.mu.Lock()
	if lastScoped.ptr == ptr && lastScoped.n == n && lastScoped.src != nil && sameKind(lastScoped.src, v) {
		out := lastScoped.out
		lastScoped.mu.Unlock()
		return out
	}
	lastScoped.mu.Unlock()
	out := scopeValue(v)
	lastScoped.mu.Lock()
	lastScoped.gen++
	gen := lastScoped.gen
	lastScoped.src, lastScoped.out, lastScoped.ptr, lastScoped.n = v, out, ptr, n
	lastScoped.mu.Unlock()
	// Not stopped when the entry is replaced: a timer that finds a newer entry does nothing.
	time.AfterFunc(scopedMemoTTL, func() { dropScoped(gen) })
	return out
}

// dropScoped releases the memo entry made by store gen, unless a later one replaced it.
func dropScoped(gen uint64) {
	lastScoped.mu.Lock()
	defer lastScoped.mu.Unlock()
	if lastScoped.gen == gen {
		lastScoped.src, lastScoped.out, lastScoped.ptr, lastScoped.n = nil, nil, 0, 0
	}
}

// sameKind says a and b are both maps or both lists.
func sameKind(a, b any) bool {
	_, am := a.(map[string]any)
	_, bm := b.(map[string]any)
	return am == bm
}

// scopeValue converts exact JSON numbers for templates: integers become
// int (comparisons like response.body.n == 1 work), other numbers float64.
func scopeValue(v any) any {
	switch x := v.(type) {
	case json.Number:
		// Before: Int64 was tried on every number, and for a fractional one it failed with a new error value each
		// time, which was thousands of allocations for a list of prices.
		if !strings.ContainsAny(string(x), ".eE") {
			if n, err := x.Int64(); err == nil && int64(int(n)) == n {
				return int(n)
			}
		}
		if f, err := x.Float64(); err == nil {
			return f
		}
		return x.String()
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = scopeValue(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = scopeValue(e)
		}
		return out
	}
	return v
}

// looksJSON is true for a JSON media type (application/json, *+json), or
// no media type with a body that starts like JSON.
func looksJSON(contentType string, body []byte) bool {
	media, _, err := mime.ParseMediaType(contentType)
	if err == nil {
		return media == "application/json" || strings.HasSuffix(media, "+json")
	}
	trimmed := strings.TrimSpace(string(body[:min(len(body), 1)]))
	return contentType == "" && (trimmed == "{" || trimmed == "[")
}

// attemptRecords converts httpx attempts; error text is masked later
// with the record.
func attemptRecords(attempts []httpx.Attempt) []AttemptRecord {
	out := make([]AttemptRecord, len(attempts))
	for i, a := range attempts {
		out[i] = AttemptRecord{Duration: a.Duration, Wait: a.Wait}
		if a.Err != nil {
			out[i].Error = a.Err.Error()
		} else {
			out[i].Status = a.Response.Status
		}
	}
	return out
}

// fillResponse copies the final response into the record.
func fillResponse(r *Record, resp *httpx.Response) {
	r.Status, r.Proto = resp.Status, resp.Proto
	r.Header = headerList(resp.Header)
	r.Body = responseBody(resp)
	for _, h := range resp.Redirects {
		r.Redirects = append(r.Redirects, Hop{Status: h.Status, URL: h.URL, Location: h.Location, Header: headerList(h.Header), Forwarded: h.Forwarded})
	}
	t := resp.Timings
	r.Timings = Timings{DNS: t.DNS, Connect: t.Connect, TLS: t.TLS, TTFB: t.TTFB, Total: t.Total}
}
