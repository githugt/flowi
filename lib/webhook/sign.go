// SPDX-License-Identifier: Apache-2.0

// Package webhook signs, checks, sends and receives webhooks the way the common senders do, to test a service that
// takes them: a genuine event, and the forged ones it should refuse.
package webhook

import (
	"cmp"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Style is how a sender signs.
type Style string

// The signing styles.
const (
	// GitHub signs the body: X-Hub-Signature-256: sha256=<hex>.
	GitHub Style = "github"
	// Stripe signs "<time>.<body>": Stripe-Signature: t=<time>,v1=<hex>.
	Stripe Style = "stripe"
	// Standard is Standard Webhooks: webhook-signature: v1,<base64> over "<id>.<time>.<body>".
	Standard Style = "standard"
	// Own is a plain HMAC-SHA256 of the body, in hex, in a header of your choosing.
	Own Style = "own"
)

// Tolerance is how old a signed time may be before a receiver should refuse it.
const Tolerance = 5 * time.Minute

// Key is what a signature is made with.
type Key struct {
	Style  Style
	Secret string
	// Header is the header of the Own style; X-Signature when empty.
	Header string
	// Event is what the GitHub style names in X-GitHub-Event. GitHub's bodies do not name their event, so it is said
	// here; "ping" when empty.
	Event string
}

// Timed says whether the style signs the time, so that an old signature can be told from a new one.
func (s Style) Timed() bool { return s == Stripe || s == Standard }

// SignatureHeader is the header that carries the signature.
func (k Key) SignatureHeader() string {
	switch k.Style {
	case GitHub:
		return "X-Hub-Signature-256"
	case Stripe:
		return "Stripe-Signature"
	case Standard:
		return "Webhook-Signature"
	case Own:
		if k.Header != "" {
			return http.CanonicalHeaderKey(k.Header)
		}
		return "X-Signature"
	}
	return ""
}

var errStyle = errors.New("unknown webhook signing style")

// material is the bytes of the key. A Standard Webhooks secret is base64 after its whsec_ prefix.
func (k Key) material() ([]byte, error) {
	if k.Secret == "" {
		return nil, errors.New("the signing secret is empty")
	}
	if k.Style != Standard {
		return []byte(k.Secret), nil
	}
	text, prefixed := strings.CutPrefix(k.Secret, "whsec_")
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		if prefixed {
			return nil, errors.New("the secret starts with whsec_ but what follows is not base64")
		}
		return []byte(k.Secret), nil
	}
	return raw, nil
}

func (k Key) mac(parts ...[]byte) ([]byte, error) {
	key, err := k.material()
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, key)
	for _, p := range parts {
		m.Write(p)
	}
	return m.Sum(nil), nil
}

// Sign is the headers a sender of this style puts on body, signed at `at`. id names the event for the styles that
// send one.
func (k Key) Sign(body []byte, at time.Time, id string) (http.Header, error) {
	stamp := strconv.FormatInt(at.Unix(), 10)
	h := http.Header{}
	var sum []byte
	var err error
	switch k.Style {
	case GitHub:
		if sum, err = k.mac(body); err == nil {
			h.Set(k.SignatureHeader(), "sha256="+hex.EncodeToString(sum))
			h.Set("X-Github-Event", cmp.Or(k.Event, "ping"))
			h.Set("X-Github-Delivery", id)
		}
	case Stripe:
		if sum, err = k.mac([]byte(stamp+"."), body); err == nil {
			h.Set(k.SignatureHeader(), "t="+stamp+",v1="+hex.EncodeToString(sum))
		}
	case Standard:
		if sum, err = k.mac([]byte(id+"."+stamp+"."), body); err == nil {
			h.Set("Webhook-Id", id)
			h.Set("Webhook-Timestamp", stamp)
			h.Set(k.SignatureHeader(), "v1,"+base64.StdEncoding.EncodeToString(sum))
		}
	case Own:
		if sum, err = k.mac(body); err == nil {
			h.Set(k.SignatureHeader(), hex.EncodeToString(sum))
		}
	default:
		err = fmt.Errorf("%w: %q", errStyle, k.Style)
	}
	if err != nil {
		return nil, err
	}
	h.Set("Content-Type", "application/json")
	return h, nil
}

// StyleOf is the style a received request looks signed in, "" for none. own names the header of the Own style.
func StyleOf(h http.Header, own string) Style {
	for _, s := range []Style{Stripe, GitHub, Standard, Own} {
		if h.Get(Key{Style: s, Header: own}.SignatureHeader()) != "" {
			return s
		}
	}
	return ""
}

// Verdict is whether a received signature holds.
type Verdict string

// The verdicts.
const (
	Verified Verdict = "verified"
	Bad      Verdict = "bad"
	Unsigned Verdict = "unsigned"
	// Stale is a signature that holds over a time that is too old or too far ahead.
	Stale Verdict = "stale"
)

// Check is a verdict and, in words, why.
type Check struct {
	Verdict Verdict
	Why     string
}

// Verify checks the signature of a received body against the key, as of now.
func (k Key) Verify(h http.Header, body []byte, now time.Time) (Check, error) {
	given := h.Get(k.SignatureHeader())
	if given == "" {
		return Check{Unsigned, "There is no " + k.SignatureHeader() + " header."}, nil
	}
	if _, err := k.material(); err != nil {
		return Check{}, err
	}
	var at time.Time
	var signed [][]byte
	var offered []string
	switch k.Style {
	case GitHub:
		text, ok := strings.CutPrefix(given, "sha256=")
		if !ok {
			return Check{Bad, "The header does not start with sha256=."}, nil
		}
		signed, offered = [][]byte{body}, []string{text}
	case Own:
		signed, offered = [][]byte{body}, []string{strings.TrimPrefix(given, "sha256=")}
	case Stripe:
		stamp := ""
		for part := range strings.SplitSeq(given, ",") {
			name, value, _ := strings.Cut(strings.TrimSpace(part), "=")
			switch name {
			case "t":
				stamp = value
			case "v1":
				offered = append(offered, value)
			}
		}
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || len(offered) == 0 {
			return Check{Bad, "The header has no t= time with a v1= signature."}, nil
		}
		at, signed = time.Unix(seconds, 0), [][]byte{[]byte(stamp + "."), body}
	case Standard:
		id, stamp := h.Get("Webhook-Id"), h.Get("Webhook-Timestamp")
		seconds, err := strconv.ParseInt(stamp, 10, 64)
		if err != nil || id == "" {
			return Check{Bad, "The webhook-id or webhook-timestamp header is missing or not a number."}, nil
		}
		for part := range strings.FieldsSeq(given) {
			if value, ok := strings.CutPrefix(part, "v1,"); ok {
				offered = append(offered, value)
			}
		}
		at, signed = time.Unix(seconds, 0), [][]byte{[]byte(id + "." + stamp + "."), body}
	default:
		return Check{}, fmt.Errorf("%w: %q", errStyle, k.Style)
	}
	sum, err := k.mac(signed...)
	if err != nil {
		return Check{}, err
	}
	want := hex.EncodeToString(sum)
	if k.Style == Standard {
		want = base64.StdEncoding.EncodeToString(sum)
	}
	matches := false
	for _, o := range offered {
		matches = matches || hmac.Equal([]byte(o), []byte(want))
	}
	age := now.Sub(at)
	if !matches {
		why := "The signature does not match this body with the chosen secret."
		if !at.IsZero() && age.Abs() <= Tolerance {
			why += " The time in it is fine, so check which secret the sender uses."
		}
		return Check{Bad, why}, nil
	}
	if !at.IsZero() && age.Abs() > Tolerance {
		return Check{Stale, fmt.Sprintf("The signature matches, but its time is %s from now. A receiver should refuse more than %d minutes.", age.Abs().Round(time.Second), int(Tolerance.Minutes()))}, nil
	}
	return Check{Verified, "The signature matches this body."}, nil
}
