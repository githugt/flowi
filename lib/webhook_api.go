// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/webhook"
)

// Webhooks are signed here so that a signing secret is read from Secrets and used without leaving the library.

// WebhookTarget is where a webhook goes and what it is signed with.
type WebhookTarget struct {
	// Collection is whose settings apply; "" takes the first open one.
	Collection model.ID
	Env        string
	// Address may use the environment's variables ({{env.base_url}}/hooks).
	Address string
	Style   webhook.Style
	// Secret is the name of a secret variable of Env.
	Secret string
	// Header is the signature header of the webhook.Own style.
	Header string
	// Event is the event name the webhook.GitHub style sends.
	Event string
}

// WebhookSent is what came of sending.
type WebhookSent struct {
	Address    string // with the variables filled in
	Deliveries []webhook.Delivery
}

const signingHeader = "X-Flowi-Signing-Secret"

// secretVariableName is what may stand after "secret." in a template: nothing that could close the placeholder.
func secretVariableName() *regexp.Regexp { return regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.\-]*$`) }

// WebhookSecrets names the secret variables of an environment, to pick the signing secret from. It carries no values.
func (fa Sending) WebhookSecrets(env string) ([]string, error) {
	list, err := fa.w.Secrets().List()
	if err != nil {
		return nil, err
	}
	var out []string
	for _, s := range list {
		if s.Environment == env {
			out = append(out, s.Name)
		}
	}
	slices.Sort(out)
	return out, nil
}

// SendWebhook signs body and posts it to the target: the genuine event, then each forged or repeated copy asked for.
func (fa Sending) SendWebhook(ctx context.Context, t WebhookTarget, body []byte, kinds []webhook.Kind) (WebhookSent, error) {
	address, secret, err := fa.signing(t)
	if err != nil {
		return WebhookSent{}, err
	}
	key := webhook.Key{Style: t.Style, Secret: secret, Header: t.Header, Event: t.Event}
	id := "msg_" + string(fa.w.newID())
	got, err := webhook.Send(ctx, http.DefaultTransport, address, key, body, kinds, time.Now(), id)
	if err != nil {
		return WebhookSent{}, err
	}
	return WebhookSent{Address: address, Deliveries: got}, nil
}

// VerifyWebhook says whether a received request is signed with the target's secret. The target's address is not used.
func (fa Sending) VerifyWebhook(t WebhookTarget, got webhook.Received) (webhook.Check, error) {
	t.Address = "http://127.0.0.1/"
	_, secret, err := fa.signing(t)
	if err != nil {
		return webhook.Check{}, err
	}
	return webhook.Key{Style: t.Style, Secret: secret, Header: t.Header}.Verify(got.Header, got.Body, got.At)
}

// NewWebhookRequest keeps a received webhook as an untitled request in Scratch that posts it to address. Headers that
// look like credentials are left out, so that none is written to a file, and so are those of the connection it came
// over.
func (fa Sending) NewWebhookRequest(address string, got webhook.Received) (RequestTarget, error) {
	v := model.RequestVersion{Method: got.Method, URL: address}
	names := slices.Sorted(maps.Keys(got.Header))
	for _, name := range names {
		if credname.Sensitive(name) || connectionHeader(name) {
			continue
		}
		for _, value := range got.Header[name] {
			v.Headers = append(v.Headers, model.KeyValue{Key: name, Value: value})
		}
	}
	switch {
	case len(got.Body) == 0:
	case !utf8.Valid(got.Body) || bytes.Contains(got.Body, []byte("{{")):
		// A body is a template in a request file, and these bytes cannot be written as one.
		return RequestTarget{}, errors.New("this body cannot be kept as a request: it is not text, or it holds {{")
	case json.Valid(got.Body):
		v.Body.JSON = string(got.Body)
	default:
		v.Body.Text = string(got.Body)
	}
	return fa.w.Drafts().NewScratchRequestWith(v)
}

func connectionHeader(name string) bool {
	switch http.CanonicalHeaderKey(name) {
	case "Host", "Content-Length", "Connection", "Keep-Alive", "Accept-Encoding", "Transfer-Encoding", "Upgrade", "Te", "Trailer", "Proxy-Connection", "User-Agent":
		return true
	}
	return false
}

// signing fills in the address and reads the secret, the way a send of a request would.
func (fa Sending) signing(t WebhookTarget) (address, secret string, err error) {
	w := fa.w
	if !secretVariableName().MatchString(t.Secret) {
		return "", "", errors.New("choose the signing secret")
	}
	if strings.Contains(t.Address, "secret.") {
		return "", "", errors.New("the address cannot use a secret")
	}
	collection := t.Collection
	if collection == "" {
		all := w.Collections().List()
		if len(all) == 0 {
			return "", "", errors.New("open a collection first")
		}
		collection = all[0].Manifest.ID
	}
	if err := w.refuseInReplay(collection); err != nil {
		return "", "", err
	}
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return "", "", errors.New("that collection is no longer open")
	}
	placeholder := "{{secret." + t.Secret + "}}"
	r := model.Request{
		Meta: model.Meta{ID: w.newID(), Name: "Webhook"}, Path: "webhook", Default: "1",
		Versions: []model.RequestVersion{{Label: "1", Method: http.MethodPost, URL: t.Address, Headers: []model.KeyValue{{Key: signingHeader, Value: placeholder}}}},
	}
	if err := w.unlockFor(c, t.Env); err != nil {
		return "", "", err
	}
	in, err := sendInput(c, r, SendOptions{Env: t.Env, Hooks: model.HookControl{Mode: "none"}})
	if err != nil {
		return "", "", err
	}
	ro := w.asReplay(collection, RunOptions{Env: t.Env})
	preview := engine.PreviewSend(w.confine(w.engineDeps(), ro, w.runEnviron(c, ro)), in, true)
	if err := preview.Diags.Err(); err != nil {
		return "", "", err
	}
	if preview.Real == nil {
		return "", "", errors.New("the address could not be filled in")
	}
	for _, h := range preview.Real.Headers {
		if strings.EqualFold(h.Name, signingHeader) {
			secret = h.Value
		}
	}
	if secret == "" || secret == placeholder {
		return "", "", fmt.Errorf("the secret %s has no value in the environment %s: set it under Secrets", t.Secret, t.Env)
	}
	if strings.Contains(preview.Real.URL, "{{") {
		return "", "", fmt.Errorf("%s uses a variable that the environment %s does not have", t.Address, t.Env)
	}
	return preview.Real.URL, secret, nil
}
