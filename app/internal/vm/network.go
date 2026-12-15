// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

// The Network view of a response: what happened to the request on its way, apart from what the other tabs show (the
// headers, the body, the timings' bars). It is laid out here, as words and tones, for every kind of request, so the
// window only draws it: a story in steps, then the facts that explain it in sections, then the certificates.
// What was not recorded is left out, never made up: a database connection says what the engine knows of it and no more.

// The tones a fact, a step or a section can carry. The window colours them; none means plain.
const (
	NetOK   = "ok"
	NetWarn = "warn"
	NetBad  = "bad"
	NetInfo = "info"
)

// NetFact is one labelled fact: "Protocol  HTTP/2".
type NetFact struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Tone  string `json:"tone,omitempty"`
	Mono  bool   `json:"mono,omitempty"` // an address, a name or a cipher: set in the code face
	// More is a second line under the value: the other addresses a name led to.
	More []string `json:"more,omitempty"`
}

// NetStep is one thing that happened, in order.
type NetStep struct {
	Stage  string `json:"stage"` // lookup, connect, tls, redirect, request, wait, response, attempt, call, run
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
	Took   string `json:"took,omitempty"` // how long it took, as "12 ms"
	Tone   string `json:"tone,omitempty"`
}

// NetSection is a group of facts under a title.
type NetSection struct {
	ID    string    `json:"id"` // route, connection, security, transfer, call, traffic, result
	Title string    `json:"title"`
	Tone  string    `json:"tone,omitempty"` // the worst tone among its facts, for the mark on its heading
	Facts []NetFact `json:"facts"`
}

// NetCert is one certificate of the chain the server showed.
type NetCert struct {
	Role    string   `json:"role"` // Server, Intermediate or Root
	Subject string   `json:"subject"`
	Issuer  string   `json:"issuer"`
	Valid   string   `json:"valid"`  // "6 Dec 2026 → 6 Mar 2027"
	Expiry  string   `json:"expiry"` // "expires in 81 days", "expired 3 days ago"
	Tone    string   `json:"tone,omitempty"`
	Key     string   `json:"key,omitempty"`
	Signed  string   `json:"signed,omitempty"`
	Names   []string `json:"names,omitempty"`
}

// NetworkView is the Network tab of one response.
type NetworkView struct {
	// Kind is what the tab is about: http, grpc, async, db or file ("" when the record has no network to show).
	Kind     string       `json:"kind"`
	Headline string       `json:"headline"` // "HTTP/2 over TLS 1.3 · 159.89.140.122:443"
	Tone     string       `json:"tone,omitempty"`
	Steps    []NetStep    `json:"steps"`
	Sections []NetSection `json:"sections"`
	Certs    []NetCert    `json:"certs"`
	// Note says what is not shown and why, when that is not obvious.
	Note string `json:"note,omitempty"`
}

// NetworkOf lays out the network side of a response. now is the time the days a certificate has left are counted from.
func NetworkOf(rec *engine.Record, now time.Time) NetworkView {
	if rec == nil {
		return NetworkView{Steps: []NetStep{}, Sections: []NetSection{}, Certs: []NetCert{}}
	}
	var v NetworkView
	switch rec.Kind {
	case engine.KindGRPC:
		v = grpcNetwork(rec)
	case engine.KindAsync:
		v = asyncNetwork(rec)
	case engine.KindDataset:
		v = datasetNetwork(rec)
	default:
		v = httpNetwork(rec)
	}
	if rec.Network != nil && rec.Network.TLS != nil {
		v.Certs = certsOf(rec.Network.TLS.Chain, now)
	}
	if v.Steps == nil {
		v.Steps = []NetStep{}
	}
	if v.Sections == nil {
		v.Sections = []NetSection{}
	}
	if v.Certs == nil {
		v.Certs = []NetCert{}
	}
	for i := range v.Sections {
		v.Sections[i].Tone = netWorst(v.Sections[i].Facts)
	}
	return v
}

// worst is the most serious tone among facts.
func netWorst(facts []NetFact) string {
	rank := map[string]int{"": 0, NetInfo: 0, NetOK: 1, NetWarn: 2, NetBad: 3}
	best, tone := 0, ""
	for _, f := range facts {
		if r := rank[f.Tone]; r > best {
			best, tone = r, f.Tone
		}
	}
	return tone
}

// ---- HTTP (and GraphQL, which is HTTP) ----

func httpNetwork(rec *engine.Record) NetworkView {
	n := rec.Network
	v := NetworkView{Kind: "http"}
	plain := strings.HasPrefix(strings.ToLower(rec.Request.URL), "http://")

	v.Steps = append(v.Steps, attemptSteps(rec)...)
	for _, h := range rec.Redirects {
		s := NetStep{Stage: "redirect", Title: fmt.Sprintf("Redirected %d", h.Status), Detail: h.URL + " → " + h.Location, Tone: NetInfo}
		if len(h.Forwarded) > 0 {
			s.Tone = NetWarn
			s.Detail += " · sent on: " + strings.Join(h.Forwarded, ", ")
		}
		v.Steps = append(v.Steps, s)
	}
	t := rec.Timings
	switch {
	case n == nil:
		// A recorded or replayed response: there was no connection of ours to describe.
		v.Note = "This response did not come over a connection of Flowi’s (it was replayed or read from a saved record), so there is no route or handshake to show."
	case n.Reused:
		v.Steps = append(v.Steps, NetStep{Stage: "connect", Title: "Reused an open connection", Detail: "no lookup, connect or handshake was needed · " + n.Remote, Tone: NetInfo})
	default:
		if t.DNS > 0 || len(n.Addrs) > 0 {
			d := n.Host
			if len(n.Addrs) > 0 {
				d += " → " + netCount(len(n.Addrs), "address", "addresses")
			}
			v.Steps = append(v.Steps, NetStep{Stage: "lookup", Title: "Looked up the host", Detail: d, Took: TookText(t.DNS), Tone: NetOK})
		}
		if n.Remote != "" {
			v.Steps = append(v.Steps, NetStep{Stage: "connect", Title: "Connected", Detail: "to " + n.Remote, Took: TookText(t.Connect), Tone: NetOK})
		}
		if n.TLS != nil {
			v.Steps = append(v.Steps, NetStep{Stage: "tls", Title: "Secured the connection", Detail: tlsLine(n.TLS), Took: TookText(t.TLS), Tone: tlsTone(n.TLS)})
		}
	}
	if n != nil && n.Reused && n.TLS != nil {
		v.Steps[len(v.Steps)-1].Detail += " · " + tlsLine(n.TLS)
	}
	if n != nil && n.Wrote > 0 || rec.Request.Method != "" {
		d := rec.Request.Method + " " + netPath(rec.Request.URL)
		if b := rec.Request.Body; b != nil && b.Size > 0 {
			d += " · " + SizeText(b.Size) + " body"
		}
		s := NetStep{Stage: "request", Title: "Sent the request", Detail: strings.TrimSpace(d), Tone: NetOK}
		if n != nil && n.Wrote > 0 {
			s.Took = "at " + TookText(n.Wrote)
		}
		v.Steps = append(v.Steps, s)
	}
	if t.TTFB > 0 {
		wait := t.TTFB
		if n != nil && n.Wrote > 0 && n.Wrote < t.TTFB {
			wait = t.TTFB - n.Wrote
		}
		v.Steps = append(v.Steps, NetStep{Stage: "wait", Title: "Waited for the server", Detail: "until the first byte came", Took: TookText(wait), Tone: waitTone(wait)})
	}
	if rec.Status > 0 {
		d := fmt.Sprintf("%d %s", rec.Status, rec.Proto)
		if rec.Body.RawSize > 0 {
			d += " · " + SizeText(rec.Body.RawSize)
			if rec.Body.Encoding != "" {
				d += " " + rec.Body.Encoding
			}
		}
		v.Steps = append(v.Steps, NetStep{Stage: "response", Title: "Received the response", Detail: strings.TrimSpace(d), Took: TookText(max(0, t.Total-t.TTFB)), Tone: statusTone(rec.Status)})
	}

	if n != nil {
		route := NetSection{ID: "route", Title: "Route"}
		route.Facts = append(route.Facts, NetFact{Label: "Host", Value: n.Host, Mono: true})
		if len(n.Addrs) > 0 {
			f := NetFact{Label: "Resolved to", Value: n.Addrs[0], Mono: true}
			if len(n.Addrs) > 1 {
				f.More = n.Addrs[1:]
			}
			route.Facts = append(route.Facts, f)
		}
		if n.Remote != "" {
			route.Facts = append(route.Facts, NetFact{Label: "Connected to", Value: n.Remote, Mono: true, Tone: NetOK}, NetFact{Label: "IP version", Value: netIPVersion(n.Remote)})
		}
		if n.Local != "" {
			route.Facts = append(route.Facts, NetFact{Label: "From", Value: n.Local, Mono: true})
		}
		route.Facts = append(route.Facts, proxyFact(n.Proxy))
		v.Sections = append(v.Sections, route)

		conn := NetSection{ID: "connection", Title: "Connection"}
		conn.Facts = append(conn.Facts, NetFact{Label: "Protocol", Value: netProto(rec.Proto), Mono: true})
		conn.Facts = append(conn.Facts, NetFact{Label: "Connection", Value: reuseWord(n.Reused), Tone: reuseTone(n.Reused)})
		if rec.Status > 0 {
			conn.Facts = append(conn.Facts, NetFact{Label: "Attempts", Value: netCount(max(1, len(rec.Attempts)), "attempt", "attempts"), Tone: attemptsTone(rec)})
		}
		if len(rec.Redirects) > 0 {
			conn.Facts = append(conn.Facts, NetFact{Label: "Redirects", Value: netCount(len(rec.Redirects), "redirect", "redirects"), Tone: NetInfo})
		}
		v.Sections = append(v.Sections, conn)
	}
	if sec := securitySection(n, plain); sec != nil {
		v.Sections = append(v.Sections, *sec)
	}
	if tr := transferSection(rec); len(tr.Facts) > 0 {
		v.Sections = append(v.Sections, tr)
	}

	v.Headline = netHeadline(netProto(rec.Proto), n)
	v.Tone = netOverall(rec, plain)
	return v
}

// attemptSteps lists the attempts before the last one: each a failure or a status the retry policy tried again.
func attemptSteps(rec *engine.Record) []NetStep {
	if len(rec.Attempts) < 2 {
		return nil
	}
	var out []NetStep
	for i, a := range rec.Attempts[:len(rec.Attempts)-1] {
		s := NetStep{Stage: "attempt", Title: fmt.Sprintf("Attempt %d did not do", i+1), Took: TookText(a.Duration), Tone: NetWarn}
		switch {
		case a.Error != "":
			s.Detail = a.Error
		case a.Status > 0:
			s.Detail = fmt.Sprintf("answered %d", a.Status)
		}
		if a.Wait > 0 {
			s.Detail += " · tried again after " + TookText(a.Wait)
		}
		out = append(out, s)
	}
	return out
}

func securitySection(n *engine.Network, plain bool) *NetSection {
	switch {
	case n != nil && n.TLS != nil:
		t := n.TLS
		sec := NetSection{ID: "security", Title: "Security"}
		sec.Facts = append(sec.Facts,
			NetFact{Label: "TLS", Value: t.Version, Tone: tlsVersionTone(t.Version), Mono: true},
			NetFact{Label: "Cipher", Value: t.Cipher, Mono: true},
		)
		if t.ALPN != "" {
			sec.Facts = append(sec.Facts, NetFact{Label: "Application protocol", Value: t.ALPN, Mono: true})
		}
		if t.ServerName != "" {
			sec.Facts = append(sec.Facts, NetFact{Label: "Server name", Value: t.ServerName, Mono: true})
		}
		sec.Facts = append(sec.Facts, NetFact{Label: "Session", Value: map[bool]string{true: "Resumed an earlier session", false: "Full handshake"}[t.Resumed]})
		if t.Verified {
			sec.Facts = append(sec.Facts, NetFact{Label: "Trust", Value: "Certificate verified", Tone: NetOK})
		} else {
			sec.Facts = append(sec.Facts, NetFact{Label: "Trust", Value: "Not verified against a trusted root", Tone: NetBad})
		}
		return &sec
	case plain:
		return &NetSection{ID: "security", Title: "Security", Facts: []NetFact{{Label: "Encryption", Value: "None: plain HTTP, readable by anyone on the path", Tone: NetWarn}}}
	}
	return nil
}

func transferSection(rec *engine.Record) NetSection {
	tr := NetSection{ID: "transfer", Title: "Transfer"}
	if b := rec.Request.Body; b != nil && b.Size > 0 {
		tr.Facts = append(tr.Facts, NetFact{Label: "Sent", Value: SizeText(b.Size) + " of body"})
	}
	if rec.Status > 0 {
		b := rec.Body
		switch {
		case b.RawSize > 0 && b.Encoding != "" && b.Size > 0:
			tr.Facts = append(tr.Facts,
				NetFact{Label: "Received", Value: SizeText(b.RawSize) + " on the wire"},
				NetFact{Label: "Compression", Value: fmt.Sprintf("%s: %s once unpacked (%.0f%% saved)", b.Encoding, SizeText(b.Size), 100*(1-float64(b.RawSize)/float64(b.Size))), Tone: NetOK},
			)
		case b.RawSize > 0:
			tr.Facts = append(tr.Facts, NetFact{Label: "Received", Value: SizeText(b.RawSize) + " of body"}, NetFact{Label: "Compression", Value: "None"})
		}
		if t := rec.Timings; t.Total > t.TTFB && t.TTFB > 0 && b.RawSize > 0 {
			if secs := (t.Total - t.TTFB).Seconds(); secs > 0 && b.RawSize >= 1024 {
				tr.Facts = append(tr.Facts, NetFact{Label: "Download rate", Value: SizeText(int64(float64(b.RawSize)/secs)) + "/s"})
			}
		}
	}
	return tr
}

// ---- gRPC ----

func grpcNetwork(rec *engine.Record) NetworkView {
	n := rec.Network
	v := NetworkView{Kind: "grpc"}
	t := rec.Timings
	if n == nil {
		v.Note = "No connection was recorded for this call. A gRPC-Web call goes over HTTP, and one read from a saved record has no handshake to show."
	} else {
		v.Steps = append(v.Steps, NetStep{Stage: "connect", Title: "Connected", Detail: "to " + n.Remote, Took: TookText(t.Connect), Tone: NetOK})
		if n.TLS != nil {
			v.Steps = append(v.Steps, NetStep{Stage: "tls", Title: "Secured the connection", Detail: tlsLine(n.TLS), Took: TookText(t.TLS), Tone: tlsTone(n.TLS)})
		}
	}
	sent, recv := countMessages(rec)
	v.Steps = append(v.Steps, NetStep{Stage: "call", Title: "Called the method", Detail: netMethod(rec.Request.URL) + " · " + netCount(sent, "message", "messages") + " sent", Tone: NetOK})
	codeTone := NetOK
	if rec.GRPCCode != "" && rec.GRPCCode != "OK" {
		codeTone = NetBad
	}
	d := netCount(recv, "message", "messages") + " received"
	if rec.GRPCMessage != "" {
		d += " · " + rec.GRPCMessage
	}
	v.Steps = append(v.Steps, NetStep{Stage: "response", Title: "Finished with " + valueOr(rec.GRPCCode, "no status"), Detail: d, Took: TookText(max(0, t.Total-t.Connect)), Tone: codeTone})

	if n != nil {
		v.Sections = append(v.Sections, NetSection{ID: "route", Title: "Route", Facts: []NetFact{
			{Label: "Server", Value: netServer(rec.Request.URL), Mono: true},
			{Label: "Connected to", Value: n.Remote, Mono: true, Tone: NetOK},
			{Label: "IP version", Value: netIPVersion(n.Remote)},
			{Label: "From", Value: n.Local, Mono: true},
		}})
		v.Sections = append(v.Sections, NetSection{ID: "connection", Title: "Connection", Facts: []NetFact{
			{Label: "Protocol", Value: "gRPC over HTTP/2", Mono: true},
			{Label: "Transport", Value: map[bool]string{true: "TLS", false: "Plaintext"}[n.TLS != nil], Tone: map[bool]string{true: NetOK, false: NetWarn}[n.TLS != nil]},
		}})
	}
	if sec := securitySection(n, false); sec != nil {
		v.Sections = append(v.Sections, *sec)
	} else if n != nil {
		v.Sections = append(v.Sections, NetSection{ID: "security", Title: "Security", Facts: []NetFact{{Label: "Encryption", Value: "None: the call was made in plaintext", Tone: NetWarn}}})
	}
	call := NetSection{ID: "call", Title: "Call", Facts: []NetFact{
		{Label: "Method", Value: netMethod(rec.Request.URL), Mono: true},
		{Label: "Status", Value: valueOr(rec.GRPCCode, "none"), Tone: codeTone, Mono: true},
		{Label: "Messages", Value: fmt.Sprintf("%d sent · %d received", sent, recv)},
	}}
	if len(rec.Trailers) > 0 {
		call.Facts = append(call.Facts, NetFact{Label: "Trailers", Value: netCount(len(rec.Trailers), "entry", "entries")})
	}
	v.Sections = append(v.Sections, call)
	v.Headline = netHeadline("gRPC", n)
	v.Tone = codeTone
	return v
}

// ---- messaging: MQTT, NATS, WebSocket, SSE, Kafka and the rest ----

func asyncNetwork(rec *engine.Record) NetworkView {
	v := NetworkView{Kind: "async"}
	proto := rec.Request.Method
	sent, recv := countMessages(rec)
	n := rec.Network
	if n != nil {
		v.Steps = append(v.Steps, linkSteps(n, rec.Timings.Connect)...)
	} else if reached := sent+recv > 0 || rec.Outcome == "" || rec.Outcome == engine.OutcomeOK || rec.Outcome == engine.OutcomeTimeout; reached {
		v.Steps = append(v.Steps, NetStep{Stage: "connect", Title: "Connected", Detail: "to " + rec.Request.URL, Tone: NetOK})
	} else {
		d := rec.Request.URL
		if len(rec.Attempts) > 0 && rec.Attempts[0].Error != "" {
			d += " · " + rec.Attempts[0].Error
		}
		v.Steps = append(v.Steps, NetStep{Stage: "connect", Title: "Could not connect", Detail: d, Tone: NetBad})
	}
	if sent > 0 {
		v.Steps = append(v.Steps, NetStep{Stage: "request", Title: "Sent " + netCount(sent, "message", "messages"), Detail: SizeText(msgBytes(rec, "sent")), Tone: NetOK})
	}
	span := msgSpan(rec)
	tone := outcomeTone(rec.Outcome)
	v.Steps = append(v.Steps, NetStep{Stage: "response", Title: "Received " + netCount(recv, "message", "messages"), Detail: SizeText(msgBytes(rec, "received")), Took: TookText(span), Tone: tone})
	v.Steps = append(v.Steps, NetStep{Stage: "run", Title: "Ended: " + valueOr(rec.Outcome, "ok"), Took: TookText(rec.Timings.Total), Tone: tone})

	route := NetSection{ID: "route", Title: "Route", Facts: []NetFact{{Label: "Protocol", Value: proto, Mono: true}, {Label: "Target", Value: rec.Request.URL, Mono: true}}}
	route.Facts = append(route.Facts, linkFacts(n)...)
	v.Sections = append(v.Sections, route)
	if sec := linkSecurity(n); sec != nil {
		v.Sections = append(v.Sections, *sec)
	}
	v.Sections = append(v.Sections,
		NetSection{ID: "traffic", Title: "Traffic", Facts: []NetFact{
			{Label: "Sent", Value: netCount(sent, "message", "messages") + " · " + SizeText(msgBytes(rec, "sent"))},
			{Label: "Received", Value: netCount(recv, "message", "messages") + " · " + SizeText(msgBytes(rec, "received"))},
			{Label: "Outcome", Value: valueOr(rec.Outcome, "ok"), Tone: tone},
		}},
	)
	v.Headline = strings.TrimSpace(proto + " · " + rec.Request.URL)
	if n != nil {
		v.Headline = netHeadline(proto, n)
	} else {
		v.Note = "This protocol’s connection is made by a library Flowi cannot watch, so the address it reached and its handshake are not shown, only what the run itself saw."
	}
	v.Tone = tone
	return v
}

// ---- databases and data files ----

func datasetNetwork(rec *engine.Record) NetworkView {
	file := isFileDriver(rec.Proto)
	v := NetworkView{Kind: "db"}
	title, what := "Ran the query", "Server"
	if file {
		v.Kind, title, what = "file", "Read the file", "File"
	}
	rows, truncated := rec.Rows()
	tone := NetOK
	if rec.Outcome != "" && rec.Outcome != engine.OutcomeOK {
		tone = NetBad
	}
	n := rec.Network
	if n != nil {
		v.Steps = append(v.Steps, linkSteps(n, 0)...)
	}
	v.Steps = append(v.Steps, NetStep{Stage: "run", Title: title, Detail: rec.Request.URL, Took: TookText(rec.Timings.Total), Tone: tone})
	if tone == NetOK {
		d := netCount(rows, "row", "rows")
		if truncated {
			d += " · the store had more"
		}
		v.Steps = append(v.Steps, NetStep{Stage: "response", Title: "Got the rows", Detail: d, Tone: map[bool]string{true: NetWarn, false: NetOK}[truncated]})
	} else if len(rec.Attempts) > 0 && rec.Attempts[0].Error != "" {
		v.Steps = append(v.Steps, NetStep{Stage: "response", Title: "Failed", Detail: rec.Attempts[0].Error, Tone: NetBad})
	}
	src := NetSection{ID: "route", Title: "Source", Facts: []NetFact{{Label: map[bool]string{true: "Format", false: "Driver"}[file], Value: rec.Proto, Mono: true}, {Label: what, Value: rec.Request.URL, Mono: true}}}
	src.Facts = append(src.Facts, linkFacts(n)...)
	v.Sections = append(v.Sections, src)
	if sec := linkSecurity(n); sec != nil {
		v.Sections = append(v.Sections, *sec)
	}
	res := NetSection{ID: "result", Title: "Result", Facts: []NetFact{{Label: "Rows", Value: fmt.Sprint(rows)}}}
	if truncated {
		res.Facts = append(res.Facts, NetFact{Label: "Limit", Value: "Stopped at the row limit; the store had more", Tone: NetWarn})
	}
	if rec.Body.Size > 0 {
		res.Facts = append(res.Facts, NetFact{Label: "Size", Value: SizeText(rec.Body.Size)})
	}
	v.Sections = append(v.Sections, res)
	v.Headline = strings.TrimSpace(rec.Proto + " · " + rec.Request.URL)
	if n != nil {
		v.Headline = netHeadline(rec.Proto, n)
	}
	v.Tone = tone
	if !file && n == nil && !isLocalDriver(rec.Proto) {
		v.Note = "No connection was noted for this query: it failed before one was made, or the driver connected in a way Flowi cannot watch."
	}
	return v
}

// isLocalDriver says whether a database driver opens a file on this machine (it has no network to show).
func isLocalDriver(driver string) bool { return strings.EqualFold(driver, "sqlite") }

// linkSteps are the steps of a run whose connection was watched: where it connected and, over TLS, the handshake.
func linkSteps(n *engine.Network, connect time.Duration) []NetStep {
	steps := []NetStep{{Stage: "connect", Title: "Connected", Detail: "to " + n.Remote, Took: TookText(connect), Tone: NetOK}}
	if n.TLS != nil {
		steps = append(steps, NetStep{Stage: "tls", Title: "Secured the connection", Detail: tlsLine(n.TLS), Tone: tlsTone(n.TLS)})
	}
	return steps
}

// linkFacts are the route facts of a watched connection; none when it was not watched.
func linkFacts(n *engine.Network) []NetFact {
	if n == nil || n.Remote == "" {
		return nil
	}
	return []NetFact{
		{Label: "Connected to", Value: n.Remote, Mono: true, Tone: NetOK},
		{Label: "IP version", Value: netIPVersion(n.Remote)},
		{Label: "From", Value: n.Local, Mono: true},
	}
}

// linkSecurity is the security card of a watched connection: the handshake, or a warning that there was none.
func linkSecurity(n *engine.Network) *NetSection {
	switch {
	case n == nil:
		return nil
	case n.TLS != nil:
		return securitySection(n, false)
	}
	return &NetSection{ID: "security", Title: "Security", Facts: []NetFact{{Label: "Encryption", Value: "None: the connection was not encrypted", Tone: NetWarn}}}
}

// isFileDriver says whether a dataset record's driver reads a file rather than asking a server.
func isFileDriver(driver string) bool {
	switch strings.ToLower(driver) {
	case "postgres", "mysql", "mariadb", "sqlite", "":
		return false
	}
	return true
}

// ---- certificates ----

func certsOf(chain []engine.CertRecord, now time.Time) []NetCert {
	out := make([]NetCert, 0, len(chain))
	for i, c := range chain {
		role := "Intermediate"
		switch {
		case i == 0:
			role = "Server"
		case c.Subject == c.Issuer:
			role = "Root"
		}
		expiry, tone := certExpiry(c.NotAfter, now)
		if now.Before(c.NotBefore) {
			expiry, tone = "not valid until "+c.NotBefore.Format("2 Jan 2006"), NetBad
		}
		out = append(out, NetCert{
			Role: role, Subject: certName(c.Subject), Issuer: certName(c.Issuer),
			Valid: c.NotBefore.Format("2 Jan 2006") + " → " + c.NotAfter.Format("2 Jan 2006"), Expiry: expiry, Tone: tone,
			Key: c.Key, Signed: c.Signature, Names: c.Names,
		})
	}
	return out
}

// expiryOf says when a certificate ends and how worried to be: under two weeks is a warning, past is bad.
func certExpiry(end, now time.Time) (string, string) {
	days := int(end.Sub(now).Hours() / 24)
	switch {
	case end.Before(now):
		ago := int(now.Sub(end).Hours() / 24)
		return fmt.Sprintf("expired %s ago", netCount(max(ago, 0), "day", "days")), NetBad
	case days < 14:
		return "expires in " + netCount(max(days, 0), "day", "days"), NetWarn
	}
	return "expires in " + netCount(days, "day", "days"), NetOK
}

// nameOf is the readable name of a distinguished name: its common name, else the organisation, else all of it.
func certName(dn string) string {
	var org string
	for _, part := range strings.Split(dn, ",") {
		k, val, ok := strings.Cut(strings.TrimSpace(part), "=")
		switch {
		case ok && k == "CN":
			return val
		case ok && k == "O":
			org = val
		}
	}
	return valueOr(org, dn)
}

// ---- small helpers ----

func tlsLine(t *engine.TLSRecord) string {
	parts := []string{t.Version}
	if t.Cipher != "" {
		parts = append(parts, t.Cipher)
	}
	if t.ALPN != "" {
		parts = append(parts, t.ALPN)
	}
	return strings.Join(parts, " · ")
}

func tlsVersionTone(v string) string {
	switch v {
	case "TLS 1.3", "TLS 1.2":
		return NetOK
	}
	return NetBad
}

func tlsTone(t *engine.TLSRecord) string {
	if !t.Verified {
		return NetBad
	}
	return tlsVersionTone(t.Version)
}

func waitTone(d time.Duration) string {
	switch {
	case d >= 2*time.Second:
		return NetBad
	case d >= 800*time.Millisecond:
		return NetWarn
	}
	return NetOK
}

func statusTone(status int) string {
	switch {
	case status >= 500:
		return NetBad
	case status >= 400:
		return NetWarn
	}
	return NetOK
}

func outcomeTone(o string) string {
	switch o {
	case "", engine.OutcomeOK:
		return NetOK
	case engine.OutcomeCancelled, engine.OutcomeStopped:
		return NetWarn
	}
	return NetBad
}

func attemptsTone(rec *engine.Record) string {
	if len(rec.Attempts) > 1 {
		return NetWarn
	}
	return ""
}

func reuseWord(reused bool) string {
	if reused {
		return "Reused (kept alive from an earlier request)"
	}
	return "New"
}

func reuseTone(reused bool) string {
	if reused {
		return NetInfo
	}
	return ""
}

func proxyFact(proxy string) NetFact {
	if proxy == "" {
		return NetFact{Label: "Proxy", Value: "None: direct"}
	}
	return NetFact{Label: "Proxy", Value: proxy, Mono: true, Tone: NetInfo}
}

func netIPVersion(hostport string) string {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		return "IPv6"
	}
	return "IPv4"
}

// protoName writes the protocol of a response the way people say it: "HTTP/2" for "HTTP/2.0".
func netProto(p string) string {
	if p == "HTTP/2.0" {
		return "HTTP/2"
	}
	if p == "HTTP/3.0" {
		return "HTTP/3"
	}
	return p
}

func netHeadline(proto string, n *engine.Network) string {
	parts := []string{proto}
	if n != nil && n.TLS != nil {
		parts[0] += " over " + n.TLS.Version
	}
	if n != nil && n.Remote != "" {
		parts = append(parts, n.Remote)
	}
	return strings.Join(parts, " · ")
}

// overall is the tone of the whole tab: the worst thing that went wrong on the way.
func netOverall(rec *engine.Record, plain bool) string {
	switch {
	case rec.Network != nil && rec.Network.TLS != nil && !rec.Network.TLS.Verified:
		return NetBad
	case rec.Status >= 500:
		return NetBad
	case plain, len(rec.Attempts) > 1, rec.Status >= 400:
		return NetWarn
	}
	return NetOK
}

func netCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func netPath(url string) string {
	rest := url
	if _, after, ok := strings.Cut(url, "://"); ok {
		rest = after
	}
	if i := strings.IndexAny(rest, "/?"); i >= 0 {
		return rest[i:]
	}
	return "/"
}

// serverOf and methodOf split a recorded gRPC target ("grpc://host:port/pkg.Service/Method") into the server and the method.
func netServer(target string) string {
	rest := target
	if _, after, ok := strings.Cut(target, "://"); ok {
		rest = after
	}
	host, _, _ := strings.Cut(rest, "/")
	return host
}

func netMethod(target string) string {
	rest := target
	if _, after, ok := strings.Cut(target, "://"); ok {
		rest = after
	}
	if _, m, ok := strings.Cut(rest, "/"); ok {
		return "/" + m
	}
	return ""
}

func countMessages(rec *engine.Record) (sent, recv int) {
	for _, m := range rec.Messages {
		if m.Direction == "sent" {
			sent++
		} else {
			recv++
		}
	}
	return sent, recv
}

func msgBytes(rec *engine.Record, direction string) int64 {
	var n int64
	for _, m := range rec.Messages {
		if m.Direction == direction {
			n += m.Body.Size
		}
	}
	return n
}

// spanOf is how long the messages took to come: from the first to the last.
func msgSpan(rec *engine.Record) time.Duration {
	var first, last time.Time
	for _, m := range rec.Messages {
		if m.At.IsZero() {
			continue
		}
		if first.IsZero() || m.At.Before(first) {
			first = m.At
		}
		if m.At.After(last) {
			last = m.At
		}
	}
	return last.Sub(first)
}
