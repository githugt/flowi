// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/importers/har"
	"github.com/githugt/flowi/lib/webhook"

	"github.com/githugt/flowi/app/internal/vm"
)

// WebhookService sends signed webhooks to a person's service and listens for the ones it sends. What arrives is kept
// in memory only, and the listener answers this machine alone.
type WebhookService struct {
	app *App

	mu       sync.Mutex
	listener *webhook.Listener
	// checks remembers a verdict, so that a look at the inbox does not read the secret again for each message.
	checks map[webhookCheck]webhook.Check
}

type webhookCheck struct {
	id   int
	form WebhookForm
}

// WebhookForm is how webhooks are signed.
type WebhookForm struct {
	Env     string `json:"env"`
	Address string `json:"address"`
	Style   string `json:"style"`
	Secret  string `json:"secret"`
	Header  string `json:"header"`
	Event   string `json:"event"` // the event name of a GitHub delivery
}

// WebhookCopy is a forged or repeated copy that can be sent with the genuine event.
type WebhookCopy struct {
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Expect string `json:"expect"`
	On     bool   `json:"on"` // ticked to start with
}

// WebhookRow is one thing that was sent and what came back.
type WebhookRow struct {
	Label   string `json:"label"`
	Status  int    `json:"status"`
	Verdict string `json:"verdict"`
	Bad     bool   `json:"bad"`
	Detail  string `json:"detail"`
}

// WebhookResult is what came of sending.
type WebhookResult struct {
	Address string       `json:"address"`
	Rows    []WebhookRow `json:"rows"`
}

// WebhookListening is the state of the listener.
type WebhookListening struct {
	On  bool   `json:"on"`
	URL string `json:"url"`
}

// WebhookItem is a received request in the inbox.
type WebhookItem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	At    string `json:"at"`
	State string `json:"state"` // "verified", "bad signature", …
	Tone  string `json:"tone"`  // green, red, amber or grey
}

// WebhookMessage is a received request, opened.
type WebhookMessage struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Path   string `json:"path"`
	Why    string `json:"why"`
	Tone   string `json:"tone"`
	Text   string `json:"text"` // headers and body, credentials masked
}

// Copies are the copies that mean something for a signing style.
func (s *WebhookService) Copies(style string) []WebhookCopy {
	out := []WebhookCopy{}
	for _, kind := range webhook.Kinds(webhook.Style(style)) {
		c := WebhookCopy{Kind: string(kind), Label: webhookLabel(kind), Expect: "expect 400 or 401", On: true}
		switch kind {
		case webhook.Old:
			c.Expect = "expect 400: too old"
		case webhook.Twice:
			c.Expect, c.On = "expect 200; check it is handled once", false
		case webhook.Genuine, webhook.WrongSecret, webhook.NoSignature, webhook.Changed:
		}
		out = append(out, c)
	}
	return out
}

func webhookLabel(kind webhook.Kind) string {
	switch kind {
	case webhook.Genuine:
		return "Genuine event"
	case webhook.WrongSecret:
		return "Wrong signature"
	case webhook.NoSignature:
		return "No signature header"
	case webhook.Old:
		return "Signed an hour ago"
	case webhook.Changed:
		return "Body changed after signing"
	case webhook.Twice:
		return "The same event twice"
	}
	return string(kind)
}

// Secrets names the secrets of an environment.
func (s *WebhookService) Secrets(env string) ([]string, error) {
	names, err := s.app.backend.WebhookSecrets(env)
	if err != nil {
		return nil, errors.New(vm.ErrorText(err))
	}
	if names == nil {
		names = []string{}
	}
	return names, nil
}

func (f WebhookForm) target() flowi.WebhookTarget {
	return flowi.WebhookTarget{Env: f.Env, Address: strings.TrimSpace(f.Address), Style: webhook.Style(f.Style), Secret: f.Secret, Header: strings.TrimSpace(f.Header), Event: strings.TrimSpace(f.Event)}
}

// Send signs the event and posts it, with the copies named by kinds.
func (s *WebhookService) Send(ctx context.Context, form WebhookForm, body string, kinds []string) (WebhookResult, error) {
	wanted := make([]webhook.Kind, len(kinds))
	for i, k := range kinds {
		wanted[i] = webhook.Kind(k)
	}
	sent, err := s.app.backend.SendWebhook(ctx, form.target(), []byte(body), wanted)
	if err != nil {
		return WebhookResult{}, errors.New(vm.ErrorText(err))
	}
	out := WebhookResult{Address: sent.Address, Rows: []WebhookRow{}}
	for _, d := range sent.Deliveries {
		out.Rows = append(out.Rows, WebhookRow{Label: webhookLabel(d.Kind), Status: d.Status, Verdict: string(d.Outcome), Bad: !d.Outcome.Good(), Detail: d.Error})
	}
	return out, nil
}

// Listen starts listening on this machine at port.
func (s *WebhookService) Listen(ctx context.Context, port int) (WebhookListening, error) {
	if port < 0 || port > 65535 {
		return WebhookListening{}, errors.New("a port is a number from 1 to 65535")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		// The listener outlives this call, so it is not bound to the call's context.
		l, err := webhook.Listen(context.WithoutCancel(ctx), port, time.Now, func() { s.app.emit("webhooks", nil) })
		if err != nil {
			return WebhookListening{}, err
		}
		s.listener, s.checks = l, map[webhookCheck]webhook.Check{}
	}
	return WebhookListening{On: true, URL: s.listener.URL()}, nil
}

// Listening says whether the listener runs.
func (s *WebhookService) Listening() WebhookListening {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return WebhookListening{}
	}
	return WebhookListening{On: true, URL: s.listener.URL()}
}

// Stop stops listening and forgets what arrived.
func (s *WebhookService) Stop() {
	s.mu.Lock()
	l := s.listener
	s.listener, s.checks = nil, nil
	s.mu.Unlock()
	if l != nil {
		_ = l.Close()
	}
}

func (s *WebhookService) received() []webhook.Received {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener == nil {
		return nil
	}
	return s.listener.Received()
}

func (s *WebhookService) find(id int) (webhook.Received, error) {
	all := s.received()
	if i := slices.IndexFunc(all, func(r webhook.Received) bool { return r.ID == id }); i >= 0 {
		return all[i], nil
	}
	return webhook.Received{}, errors.New("that request is no longer kept")
}

// check verifies a received request with the chosen secret, in the style its headers look signed in.
func (s *WebhookService) check(form WebhookForm, got webhook.Received) (webhook.Check, string, error) {
	if style := webhook.StyleOf(got.Header, form.Header); style != "" {
		form.Style = string(style)
	} else {
		return webhook.Check{Verdict: webhook.Unsigned, Why: "There is no signature header."}, "", nil
	}
	if form.Secret == "" {
		return webhook.Check{Why: "Choose the signing secret to check the signature."}, form.Style, nil
	}
	form.Address = ""
	key := webhookCheck{got.ID, form}
	s.mu.Lock()
	check, ok := s.checks[key]
	s.mu.Unlock()
	if ok {
		return check, form.Style, nil
	}
	check, err := s.app.backend.VerifyWebhook(form.target(), got)
	if err != nil {
		return webhook.Check{}, form.Style, errors.New(vm.ErrorText(err))
	}
	s.mu.Lock()
	if s.checks != nil {
		s.checks[key] = check
	}
	s.mu.Unlock()
	return check, form.Style, nil
}

func verdictWords(v webhook.Verdict) (state, tone string) {
	switch v {
	case webhook.Verified:
		return "verified", "green"
	case webhook.Bad:
		return "bad signature", "red"
	case webhook.Stale:
		return "too old", "amber"
	case webhook.Unsigned:
		return "no signature", "amber"
	}
	return "not checked", "grey"
}

func webhookTitle(got webhook.Received) string {
	if name := got.Header.Get("X-Github-Event"); name != "" {
		return name
	}
	if name := webhook.EventName(got.Body); name != "" {
		return name
	}
	return got.Method + " " + got.Path
}

// Inbox lists what arrived, newest last.
func (s *WebhookService) Inbox(form WebhookForm) ([]WebhookItem, error) {
	out := []WebhookItem{}
	var failed error
	for _, got := range s.received() {
		check, _, err := s.check(form, got)
		if err != nil {
			failed = err
		}
		state, tone := verdictWords(check.Verdict)
		out = append(out, WebhookItem{ID: got.ID, Title: webhookTitle(got), At: got.At.Format(time.TimeOnly), State: state, Tone: tone})
	}
	return out, failed
}

// Message is one received request with why its signature does or does not hold.
func (s *WebhookService) Message(form WebhookForm, id int) (WebhookMessage, error) {
	got, err := s.find(id)
	if err != nil {
		return WebhookMessage{}, err
	}
	check, _, err := s.check(form, got)
	if err != nil {
		check = webhook.Check{Why: err.Error()}
	}
	_, tone := verdictWords(check.Verdict)
	return WebhookMessage{ID: id, Method: got.Method, Path: got.Path, Why: check.Why, Tone: tone, Text: webhookText(got)}, nil
}

// webhookText is the headers and the body of a received request, as shown: credentials are masked.
func webhookText(got webhook.Received) string {
	var out strings.Builder
	for _, name := range slices.Sorted(maps.Keys(got.Header)) {
		for _, value := range got.Header[name] {
			if importers.SensitiveHeader(name) {
				value = har.Masked
			}
			fmt.Fprintf(&out, "%s: %s\n", strings.ToLower(name), value)
		}
	}
	body, _ := importers.RedactText(string(got.Body), har.Masked)
	out.WriteString("\n" + body)
	if got.Cut {
		out.WriteString("\n… (cut)")
	}
	return out.String()
}

// Save keeps a received request as a request in Scratch and opens it.
func (s *WebhookService) Save(id int) error {
	got, err := s.find(id)
	if err != nil {
		return err
	}
	address := s.Listening().URL
	s.app.actor.Do(func() {
		s.app.workspace.CreateWebhookRequest(address, got,
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
	return nil
}

// Forward sends a received request on to address as it came and answers with the status.
func (s *WebhookService) Forward(ctx context.Context, id int, address string) (int, error) {
	got, err := s.find(id)
	if err != nil {
		return 0, err
	}
	return webhook.Forward(ctx, http.DefaultTransport, strings.TrimSpace(address), got)
}
