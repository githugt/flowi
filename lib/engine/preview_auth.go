// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/authx"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
)

// previewAuthTypes are the schemes a preview can show: they are worked out from the auth block alone, with no call to
// a token endpoint, no prompt and no challenge from the server. The others (OAuth 2.0, Digest, NTLM and the schemes
// that sign the finished request) are added only when the request is sent.
func previewAuthTypes() []string { return []string{model.AuthAPIKey, model.AuthBasic, model.AuthJWT} }

// previewAuth adds what the request's auth block puts on the request (a header, a query parameter or a cookie) to the
// preview, so a code snippet carries the credential the send will. Before: a preview showed the request without it, so
// the cURL of an authenticated request (an SSE stream, a WebSocket, an HTTP call) was refused by the server.
//
// A block whose values are still unresolved templates (the vault is locked and the preview is masked) shows them as
// written for an API key; a scheme that has to encode the values first (Basic, JWT) shows nothing then, as it would
// encode the template text.
func (x *execution) previewAuth(p *Preview, includeSecrets bool) {
	a := p.auth
	if a == nil || !slices.Contains(previewAuthTypes(), a.Type) {
		return
	}
	if a.Type != model.AuthAPIKey && hasTemplate(a.Params) {
		return
	}
	signer, err := authx.New(*a, x.authEnv())
	if err != nil {
		return
	}
	apply := func(side *PreviewRequest, mask bool) {
		req := httpx.Request{Method: http.MethodGet, URL: side.URL, Header: http.Header{}}
		applied, err := signer.Apply(context.Background(), &req)
		if err != nil {
			return
		}
		for _, ap := range applied {
			value := ap.Value
			if mask && includeSecrets && ap.Secret {
				x.r.secrets.derived(ap.Value)
				value = x.r.secrets.String(ap.Value)
			}
			switch ap.Where {
			case "header", "cookie":
				name := ap.Name
				if ap.Where == "cookie" {
					name = "Cookie"
				}
				side.Headers = replaceHeader(side.Headers, Header{Name: name, Value: value})
			case "query":
				side.URL = withQueryParam(side.URL, ap.Name, value)
			}
		}
	}
	apply(&p.Masked, true)
	if p.Real != nil {
		apply(p.Real, false)
	}
}

func hasTemplate(params []model.KeyValue) bool {
	for _, kv := range params {
		if strings.Contains(kv.Value, "{{") {
			return true
		}
	}
	return false
}
