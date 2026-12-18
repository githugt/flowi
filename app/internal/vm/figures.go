// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

const (
	kilobyte = 1000
	megabyte = 1000 * kilobyte
)

// TookText is how long a send took, in the unit that reads best: "820 µs", "142 ms", "1.24 s".
// A zero duration means nothing was measured and gives "".
func TookText(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d < time.Millisecond:
		return fmt.Sprintf("%d µs", d.Microseconds())
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2f s", d.Seconds())
}

// SizeText is a body's size as "512 B", "1.2 KB" or "3.4 MB". A negative size means unknown and gives "";
// an empty body is "0 B" because that is a fact worth showing.
func SizeText(n int64) string {
	switch {
	case n < 0:
		return ""
	case n < kilobyte:
		return fmt.Sprintf("%d B", n)
	case n < megabyte:
		return fmt.Sprintf("%.1f KB", float64(n)/kilobyte)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/megabyte)
}

// FactRow is one line of the response's detail popover: what it is, its value, and a sentence for the hover that says
// what the label means (the strip has no room to, and a code such as "br" is the server's word, not the reader's).
type FactRow struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint"`
}

// ResponseDetail is what the strip says of how a response came: the protocol and the compression stay on the strip, and
// the rest opens from the compression's button. Empty for a message exchange or a gRPC call, which have no such facts.
//
// Before: one line, "HTTP/2 · br 3.0 KB → 40.3 KB · 2 redirects", in a pill that did not say which size was which.
type ResponseDetail struct {
	Proto     string    `json:"proto"`     // "HTTP/2"; "" when unknown
	Encoding  string    `json:"encoding"`  // "br", "gzip"; "" when the body was not compressed
	Redirects string    `json:"redirects"` // "2 redirects"; "" when there were none
	Rows      []FactRow `json:"rows"`
}

// ResponseDetailOf reads the detail from a record. at and origin are the time it came and where it was kept ("saved earlier").
func ResponseDetailOf(rec *engine.Record, at, origin string) ResponseDetail {
	out := ResponseDetail{Rows: []FactRow{}}
	if rec == nil || rec.HasMessages() || rec.Kind != "" {
		return out
	}
	out.Proto, out.Encoding = protoText(rec.Proto), rec.Body.Encoding
	if out.Proto != "" {
		out.Rows = append(out.Rows, FactRow{"Protocol", out.Proto, "The version of HTTP the server answered with."})
	}
	if out.Encoding != "" && rec.Body.RawSize > 0 {
		out.Rows = append(out.Rows,
			FactRow{"Compression", encodingName(out.Encoding), "How the server packed the body to send it. br is Brotli; gzip, deflate and zstd are the others."},
			FactRow{"On the wire", SizeText(rec.Body.RawSize), "The bytes that crossed the network."},
			FactRow{"Unpacked", unpackedText(rec.Body.RawSize, rec.Body.Size), "The size of the body once it was unpacked, which is what you read."})
	} else if rec.Body.Size >= 0 {
		out.Rows = append(out.Rows, FactRow{"Body size", SizeText(rec.Body.Size), "The size of the body. It was not compressed."})
	}
	if n := len(rec.Redirects); n > 0 {
		out.Redirects = plural(n, "redirect")
		out.Rows = append(out.Rows, FactRow{"Redirects", out.Redirects, "The hops this response passed through."})
	}
	if at != "" {
		out.Rows = append(out.Rows, FactRow{"Received", strings.TrimSpace(at + " " + origin), "When the response came, and where it was kept if it is an earlier one."})
	}
	return out
}

// unpackedText is the unpacked size with how much smaller the wire size was: "40.3 KB (13× smaller on the wire)".
func unpackedText(wire, unpacked int64) string {
	text := SizeText(unpacked)
	if wire > 0 && unpacked >= 2*wire {
		text += fmt.Sprintf(" (%d× smaller on the wire)", (unpacked+wire/2)/wire)
	}
	return text
}

// encodingName writes a Content-Encoding the way people say it, with the code the server used: "Brotli (br)".
func encodingName(e string) string {
	switch strings.ToLower(e) {
	case "br":
		return "Brotli (br)"
	case "zstd":
		return "Zstandard (zstd)"
	}
	return e
}

// protoText writes the protocol the way people say it: "HTTP/2", not "HTTP/2.0".
func protoText(p string) string {
	return strings.TrimSuffix(p, ".0")
}

// RedirectLines lists the hops of a response as "301 /a → /b", one for each redirect, with a note on any credential
// header that went on to another origin.
func RedirectLines(rec *engine.Record) []string {
	if rec == nil {
		return nil
	}
	out := make([]string, 0, len(rec.Redirects))
	for _, h := range rec.Redirects {
		line := fmt.Sprintf("%d %s → %s", h.Status, h.URL, h.Location)
		if len(h.Forwarded) > 0 {
			line += " (credentials forwarded: " + strings.Join(h.Forwarded, ", ") + ")"
		}
		out = append(out, line)
	}
	return out
}
