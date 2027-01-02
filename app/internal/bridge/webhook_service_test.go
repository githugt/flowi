// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"net/http"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/webhook"
)

// Before: n/a. There was no Webhooks page.

func TestWebhookText_Given_credential_headers_Then_they_are_masked(t *testing.T) {
	got := webhook.Received{Header: http.Header{"Authorization": {"Bearer abc123"}, "X-Github-Event": {"push"}}, Body: []byte(`{"a":1}`)}

	text := webhookText(got)

	if strings.Contains(text, "abc123") || !strings.Contains(text, "x-github-event: push") || !strings.HasSuffix(text, "\n\n{\"a\":1}") {
		t.Errorf("text %q", text)
	}
	if webhookTitle(got) != "push" {
		t.Errorf("title %q", webhookTitle(got))
	}
}

func TestWebhookServiceCopies_Given_a_style_without_a_time_Then_there_is_no_old_copy(t *testing.T) {
	s := &WebhookService{}

	github, stripe := s.Copies("github"), s.Copies("stripe")

	if len(github) != 4 || len(stripe) != 5 || stripe[2].Expect != "expect 400: too old" || stripe[4].On {
		t.Errorf("github %+v, stripe %+v", github, stripe)
	}
}
