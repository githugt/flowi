// SPDX-License-Identifier: Apache-2.0

package webhook

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Before: n/a. Flowi could not sign or check a webhook.

const testSecret = "example-signing-secret"

func testNow() time.Time { return time.Unix(1_800_000_000, 0) }

func TestSign_Given_GitHubs_published_example_Then_the_signature_matches(t *testing.T) {
	// GitHub's documented example of validating a delivery.
	gh, err := Key{Style: GitHub, Secret: "It's a Secret to Everybody"}.Sign([]byte("Hello, World!"), testNow(), "1")
	if err != nil {
		t.Fatal(err)
	}
	if got := gh.Get("X-Hub-Signature-256"); got != "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17" {
		t.Errorf("GitHub %q", got)
	}
}

func TestSign_Given_Standard_Webhooks_published_example_Then_the_signature_matches(t *testing.T) {
	// The signing test of the specification's own library: the key is what follows whsec_, base64 decoded.
	// Before: only GitHub's signature was held to a published value.
	key := Key{Style: Standard, Secret: "whsec_" + "MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"}

	got, err := key.Sign([]byte(`{"test": 2432232314}`), time.Unix(1_614_265_330, 0), "msg_p5jXN8AQM9LWM0D4loKWxJek")

	if err != nil {
		t.Fatal(err)
	}
	if v := got.Get("Webhook-Signature"); v != "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE=" {
		t.Errorf("Standard %q", v)
	}
}

func TestSign_Given_a_Stripe_secret_with_its_prefix_Then_the_whole_text_is_the_key(t *testing.T) {
	// As Stripe's libraries do, and unlike Standard Webhooks: whsec_ is part of the key and nothing is decoded.
	// The value is HMAC-SHA256 of "1800000000.{}" with that text.
	// Before: nothing held this to how Stripe reads its secret.
	got, err := Key{Style: Stripe, Secret: "whsec_" + "example"}.Sign([]byte(`{}`), testNow(), "1")

	if err != nil {
		t.Fatal(err)
	}
	if v := got.Get("Stripe-Signature"); v != "t=1800000000,v1=2e9b747c359160ea3af44ff2315b370ab5ef53d7f62a811ff45bc3bb4944d47f" {
		t.Errorf("Stripe %q", v)
	}
}

func TestSign_Given_a_GitHub_event_name_Then_the_header_says_it(t *testing.T) {
	// Before: a GitHub delivery whose body named no type went out as a ping, which a receiver ignores, and there was
	// no way to say which event it was: GitHub puts the name in a header, not in the body.
	body := []byte(`{"action":"opened","type":"User"}`)
	named, err := Key{Style: GitHub, Secret: testSecret, Event: "pull_request"}.Sign(body, testNow(), "1")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := Key{Style: GitHub, Secret: testSecret}.Sign(body, testNow(), "1")
	if err != nil {
		t.Fatal(err)
	}

	if a, b := named.Get("X-Github-Event"), plain.Get("X-Github-Event"); a != "pull_request" || b != "ping" {
		t.Errorf("events %q and %q", a, b)
	}
}

func TestVerify_Given_each_style_When_the_request_is_changed_Then_the_verdict_says_how(t *testing.T) {
	body := []byte(`{"type":"invoice.paid"}`)
	for _, style := range []Style{GitHub, Stripe, Standard, Own} {
		// Arrange
		key := Key{Style: style, Secret: testSecret}
		h, err := key.Sign(body, testNow(), "evt_1")
		if err != nil {
			t.Fatal(style, err)
		}

		// Act
		good, _ := key.Verify(h, body, testNow())
		changed, _ := key.Verify(h, []byte(`{"type":"invoice.voided"}`), testNow())
		other, _ := Key{Style: style, Secret: "another-secret"}.Verify(h, body, testNow())
		later, _ := key.Verify(h, body, testNow().Add(time.Hour))
		none, _ := key.Verify(http.Header{}, body, testNow())

		// Assert
		want := Verified
		if style.Timed() {
			want = Stale
		}
		if good.Verdict != Verified || changed.Verdict != Bad || other.Verdict != Bad || later.Verdict != want || none.Verdict != Unsigned {
			t.Errorf("%s: good %s changed %s other %s later %s none %s", style, good.Verdict, changed.Verdict, other.Verdict, later.Verdict, none.Verdict)
		}
		if StyleOf(h, "") != style {
			t.Errorf("%s detected as %q", style, StyleOf(h, ""))
		}
	}
}

func TestSend_Given_a_receiver_that_forgets_the_time_When_sent_Then_only_the_old_copy_is_called_out(t *testing.T) {
	// Arrange: a receiver that checks the signature but not how old it is.
	key := Key{Style: Stripe, Secret: testSecret}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		check, _ := key.Verify(r.Header, body, testNow())
		if check.Verdict == Bad || check.Verdict == Unsigned {
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()

	// Act
	got, err := Send(context.Background(), http.DefaultTransport, srv.URL, key, []byte(`{"id":"evt_1"}`), Kinds(Stripe), testNow(), "evt_1")
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	var said []string
	for _, d := range got {
		said = append(said, string(d.Kind)+"="+string(d.Outcome))
	}
	want := []string{"genuine=accepted", "wrong=refused", "unsigned=refused", "old=should refuse", "changed=refused", "twice=accepted"}
	if !slices.Equal(said, want) {
		t.Errorf("%q", said)
	}
}

func TestSend_Given_an_address_that_is_not_http_Then_nothing_is_sent(t *testing.T) {
	_, err := Send(context.Background(), http.DefaultTransport, "{{env.base_url}}/hooks", Key{Style: GitHub, Secret: testSecret}, nil, nil, testNow(), "1")
	if err == nil {
		t.Fatal("no error")
	}
}

func TestListener_Given_a_webhook_When_received_Then_it_is_kept_and_can_be_sent_on(t *testing.T) {
	// Arrange
	told := make(chan struct{}, 1)
	l, err := Listen(context.Background(), 0, testNow, func() { told <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var forwarded []byte
	var signature string
	target := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		forwarded, _ = io.ReadAll(r.Body)
		signature = r.Header.Get("X-Hub-Signature-256")
	}))
	defer target.Close()
	key := Key{Style: GitHub, Secret: testSecret}

	// Act
	sent, err := Send(context.Background(), http.DefaultTransport, l.URL(), key, []byte(`{"type":"push"}`), nil, testNow(), "d1")
	if err != nil {
		t.Fatal(err)
	}
	<-told
	kept := l.Received()
	if len(kept) != 1 {
		t.Fatalf("kept %d", len(kept))
	}
	status, err := Forward(context.Background(), http.DefaultTransport, target.URL, kept[0])

	// Assert
	if !strings.HasPrefix(l.URL(), "http://127.0.0.1:") || sent[0].Status != 200 || kept[0].Path != "/hook" || EventName(kept[0].Body) != "push" {
		t.Errorf("url %s, sent %+v, kept %+v", l.URL(), sent, kept[0])
	}
	if err != nil || status != 200 || !bytes.Equal(forwarded, kept[0].Body) || signature == "" {
		t.Errorf("forward %d %v %q %q", status, err, forwarded, signature)
	}
}
