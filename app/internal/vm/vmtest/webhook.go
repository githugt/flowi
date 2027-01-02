// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"errors"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/webhook"
)

// WebhookSecrets answers with no secrets.
func (f *Backend) WebhookSecrets(string) ([]string, error) {
	f.record("WebhookSecrets")
	return nil, nil
}

// SendWebhook answers that nothing was sent.
func (f *Backend) SendWebhook(context.Context, flowi.WebhookTarget, []byte, []webhook.Kind) (flowi.WebhookSent, error) {
	f.record("SendWebhook")
	return flowi.WebhookSent{}, errors.New("no webhook")
}

// VerifyWebhook answers that there is no signature.
func (f *Backend) VerifyWebhook(flowi.WebhookTarget, webhook.Received) (webhook.Check, error) {
	f.record("VerifyWebhook")
	return webhook.Check{Verdict: webhook.Unsigned}, nil
}

// NewWebhookRequest answers that nothing was kept.
func (f *Backend) NewWebhookRequest(string, webhook.Received) (flowi.RequestTarget, error) {
	f.record("NewWebhookRequest")
	return flowi.RequestTarget{}, errors.New("no webhook")
}
