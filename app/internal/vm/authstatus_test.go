// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

func TestAuthStatus_Given_what_is_known_without_sending_Then_it_says_whether_the_sign_in_would_work(t *testing.T) {
	// Before: nothing on the Authentications screen said whether one would work.
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	key := model.Auth{Type: model.AuthAPIKey, Params: []model.KeyValue{{Key: "value", Value: "{{secret.api_key}}"}}}
	oauth := model.Auth{Type: model.AuthOAuth2, Params: []model.KeyValue{{Key: "client_id", Value: "shop"}}}
	stored := []flowi.SecretInfo{{Environment: "staging", Name: "api_key", Set: true}}
	cases := []struct {
		auth        model.Auth
		infos       []flowi.SecretInfo
		trial       *engine.FlowAuthTrial
		state, text string
	}{
		{key, nil, nil, AuthBad, "api_key is missing"},
		{key, stored, nil, AuthReady, "ready"},
		{model.Auth{Type: model.AuthBasic}, nil, nil, AuthWarn, "not filled in"},
		{oauth, nil, nil, AuthUntested, "not tested"},
		{oauth, nil, &engine.FlowAuthTrial{OK: true, Expires: now.Add(42 * time.Minute)}, AuthReady, "token good for 42 min"},
		{oauth, nil, &engine.FlowAuthTrial{OK: true, Expires: now.Add(-time.Minute)}, AuthWarn, "token has expired"},
		{oauth, nil, &engine.FlowAuthTrial{}, AuthBad, "sign-in failed"},
	}
	for _, c := range cases {
		state, text := AuthStatus(c.auth, "staging", c.infos, c.trial, now)
		if state != c.state || text != c.text {
			t.Errorf("%s: got %s %q, want %s %q", c.auth.Type, state, text, c.state, c.text)
		}
	}
}
