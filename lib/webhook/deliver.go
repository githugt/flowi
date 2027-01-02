// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Kind is one thing to send: the genuine event, or a copy a receiver should treat differently.
type Kind string

// The kinds.
const (
	Genuine     Kind = "genuine"
	WrongSecret Kind = "wrong"    // signed with another secret
	NoSignature Kind = "unsigned" // without the signature header
	Old         Kind = "old"      // signed an hour ago
	Changed     Kind = "changed"  // the body altered after signing
	Twice       Kind = "twice"    // the genuine event once more
)

// Kinds lists the copies that can be asked for, for a style: an old signature means nothing to a style that does not
// sign the time.
func Kinds(s Style) []Kind {
	all := []Kind{WrongSecret, NoSignature, Old, Changed, Twice}
	if s.Timed() {
		return all
	}
	return slices.DeleteFunc(all, func(k Kind) bool { return k == Old })
}

// Outcome is what an answer says about the receiver.
type Outcome string

// The outcomes.
const (
	Accepted     Outcome = "accepted"
	Refused      Outcome = "refused"
	ShouldRefuse Outcome = "should refuse"
	ShouldAccept Outcome = "should accept"
	Failed       Outcome = "failed" // no answer, or the receiver broke (5xx)
)

// Good says whether the outcome is what a sound receiver does.
func (o Outcome) Good() bool { return o == Accepted || o == Refused }

// Delivery is one request that was sent and what came back.
type Delivery struct {
	Kind    Kind
	Status  int // 0 when there was no answer
	Millis  int64
	Error   string
	Outcome Outcome
}

const sendTimeout = 30 * time.Second

// Send posts the genuine event and then each of the kinds, in the order Kinds gives them, and judges the answers.
// Redirects are not followed: a webhook sender does not follow them either.
func Send(ctx context.Context, transport http.RoundTripper, target string, key Key, body []byte, kinds []Kind, now time.Time, id string) ([]Delivery, error) {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("give an address that starts with http:// or https://")
	}
	genuine, err := key.Sign(body, now, id)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Transport: transport, Timeout: sendTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	order := append([]Kind{Genuine}, slices.DeleteFunc(Kinds(key.Style), func(k Kind) bool { return !slices.Contains(kinds, k) })...)
	out := make([]Delivery, 0, len(order))
	for _, kind := range order {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		header, sent := genuine.Clone(), body
		switch kind {
		case WrongSecret:
			other := key
			other.Secret = wrongSecret(key)
			header, err = other.Sign(body, now, id)
		case NoSignature:
			header.Del(key.SignatureHeader())
		case Old:
			header, err = key.Sign(body, now.Add(-time.Hour), id+"-old")
		case Changed:
			sent = altered(body)
		case Genuine, Twice:
		}
		if err != nil {
			return nil, err
		}
		out = append(out, post(ctx, client, target, header, sent, kind))
	}
	return out, nil
}

// wrongSecret is a secret that is not the right one, in the form the style reads.
func wrongSecret(k Key) string {
	if k.Style == Standard {
		return "whsec_bm90LXRoZS1zaWduaW5nLXNlY3JldA=="
	}
	return "not-the-signing-secret"
}

// altered is body with one value added, still JSON when it was JSON.
func altered(body []byte) []byte {
	trimmed := bytes.TrimSpace(body)
	if json.Valid(trimmed) && len(trimmed) > 1 && trimmed[0] == '{' {
		rest := bytes.TrimSpace(trimmed[1:])
		out := `{"altered":true`
		if len(rest) > 0 && rest[0] != '}' {
			out += ","
		}
		return append([]byte(out), rest...)
	}
	return append(slices.Clone(body), ' ')
}

func post(ctx context.Context, client *http.Client, target string, header http.Header, body []byte, kind Kind) Delivery {
	d := Delivery{Kind: kind}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		d.Error, d.Outcome = err.Error(), Failed
		return d
	}
	req.Header = header
	req.Header.Set("User-Agent", "flowi-webhook-test")
	start := time.Now()
	res, err := client.Do(req)
	d.Millis = time.Since(start).Milliseconds()
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err // without the address, which is shown already
		}
		d.Error, d.Outcome = err.Error(), Failed
		return d
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10)) // so the connection is used again
	d.Status = res.StatusCode
	d.Outcome = judge(kind, res.StatusCode)
	return d
}

func judge(kind Kind, status int) Outcome {
	accepted := status >= 200 && status < 300
	switch {
	case status >= 500:
		return Failed
	case kind == Genuine || kind == Twice:
		if accepted {
			return Accepted
		}
		return ShouldAccept
	case status >= 400:
		return Refused
	}
	return ShouldRefuse
}

// EventName is the "type" or "event" a JSON body names, "" when it names none.
func EventName(body []byte) string {
	var m struct {
		Type  string `json:"type"`
		Event string `json:"event"`
	}
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	for _, s := range []string{m.Type, m.Event} {
		if s != "" && !strings.ContainsAny(s, "\r\n") {
			return s
		}
	}
	return ""
}
