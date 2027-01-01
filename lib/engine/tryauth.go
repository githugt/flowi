// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"net/http"
	"time"

	"github.com/githugt/flowi/lib/internal/authx"
	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/model"
)

// expiring is a Signer that knows how long what it added stays good (OAuth 2.0).
type expiring interface{ Expires() time.Time }

// TryAuth works out what authentication a (of collection c) would put on a request in environment env, without sending
// that request. Every value it reads is resolved, so a missing secret or variable is found here. An OAuth 2.0 block asks
// its token endpoint for a token, or uses a kept one; a grant that needs a person is never started. A flow block runs its
// flow. The result is not kept, apart from the OAuth token, as a send would keep it.
func TryAuth(ctx context.Context, d Deps, c model.Collection, a model.Auth, env string) FlowAuthTrial {
	if a.Type == model.AuthFlow {
		return TryFlowAuth(ctx, d, c, a, env)
	}
	start := d.Clock()
	r := newRunState(d, 0, nil)
	r.closed = true // a trial is not a send: nothing listens to its events
	r.env = env
	probe := model.Request{Path: "(trial)", Default: "1", Versions: []model.RequestVersion{{Label: "1", Method: http.MethodGet, URL: "http://localhost/", Auth: &a}}}
	x, diags := r.prepare(call{collection: c, request: probe})
	done := func(t FlowAuthTrial) FlowAuthTrial {
		t.Took = elapsed(d.Clock, start)
		return t
	}
	if diags.HasErrors() {
		return done(FlowAuthTrial{Detail: errText(diags)})
	}
	b, diags := x.render(false)
	diags = append(diags, x.r.secrets.problems(x.env, b.missingSecrets)...)
	if diags.HasErrors() {
		return done(FlowAuthTrial{Detail: errText(diags)})
	}
	switch {
	case b.auth == nil:
		return done(FlowAuthTrial{OK: true, Proof: ProofSendOnly, Detail: "it adds nothing to a request"})
	case b.auth.Type == model.AuthMutualTLS:
		return done(FlowAuthTrial{OK: true, Proof: ProofSendOnly, Detail: "its certificate is presented when a request connects; only a send proves it"})
	}
	if !x.checkAuthFetchDestination(b.auth) {
		return done(FlowAuthTrial{Detail: errText(x.diags)})
	}
	authEnv := x.authEnv()
	authEnv.NoPerson = true
	signer, err := authx.New(*b.auth, authEnv)
	if err != nil {
		return done(FlowAuthTrial{Detail: x.r.secrets.String(err.Error())})
	}
	req := httpx.Request{Method: http.MethodGet, URL: "http://localhost/", Header: http.Header{}}
	applied, err := signer.Apply(ctx, &req)
	if err != nil {
		return done(FlowAuthTrial{Detail: x.r.secrets.String(err.Error())})
	}
	t := FlowAuthTrial{OK: true, Proof: ProofBuilt, Detail: "ready"}
	if b.auth.Type == model.AuthOAuth2 {
		t.Proof = ProofSignedIn // the token endpoint issued it, now or earlier
	}
	for _, ap := range applied {
		if ap.Secret {
			x.r.secrets.derived(ap.Value)
		}
		t.Items = append(t.Items, FlowAuthItem{Where: ap.Where, Name: ap.Name, Value: x.r.secrets.String(ap.Value)})
	}
	if e, ok := signer.(expiring); ok && !e.Expires().IsZero() {
		t.Expires, t.Detail = e.Expires(), "signed in"
	}
	if len(t.Items) == 0 {
		t.Proof, t.Detail = ProofSendOnly, "it is added when the server asks for it; only a send proves it"
	}
	return done(t)
}
