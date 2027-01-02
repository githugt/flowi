// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/webhook"
)

func (b *Workspace) WebhookSecrets(env string) ([]string, error) {
	b.guard.Check("WebhookSecrets")
	return b.w().Sending().WebhookSecrets(env)
}

func (b *Workspace) SendWebhook(ctx context.Context, t flowi.WebhookTarget, body []byte, kinds []webhook.Kind) (flowi.WebhookSent, error) {
	b.guard.Check("SendWebhook")
	return b.w().Sending().SendWebhook(ctx, t, body, kinds)
}

func (b *Workspace) VerifyWebhook(t flowi.WebhookTarget, got webhook.Received) (webhook.Check, error) {
	b.guard.Check("VerifyWebhook")
	return b.w().Sending().VerifyWebhook(t, got)
}

func (b *Workspace) NewWebhookRequest(address string, got webhook.Received) (flowi.RequestTarget, error) {
	b.guard.Check("NewWebhookRequest")
	return b.w().Sending().NewWebhookRequest(address, got)
}
