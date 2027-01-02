// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/webhook"
)

// WebhookBackend is what the Webhooks page uses. Signing secrets stay in the library.
type WebhookBackend interface {
	// WebhookSecrets names the secrets of an environment.
	WebhookSecrets(env string) ([]string, error)
	// SendWebhook signs and posts an event and its forged copies (blocking).
	SendWebhook(ctx context.Context, t flowi.WebhookTarget, body []byte, kinds []webhook.Kind) (flowi.WebhookSent, error)
	// VerifyWebhook checks the signature of a received request.
	VerifyWebhook(t flowi.WebhookTarget, got webhook.Received) (webhook.Check, error)
	// NewWebhookRequest keeps a received webhook as a request in Scratch.
	NewWebhookRequest(address string, got webhook.Received) (flowi.RequestTarget, error)
}
