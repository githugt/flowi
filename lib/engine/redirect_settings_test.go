// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

func TestNewConfig_Given_user_and_request_redirect_settings_When_resolved_Then_the_request_layer_cannot_change_them(t *testing.T) {
	// Before: these were settable from a collection or request file, so a cloned collection could make a redirect
	// carry the person's credentials to another host. Now only the person's own settings count.
	user := settings.LayerValues{Layer: settings.LayerUser, Source: "user", Values: model.Settings{
		"http.redirect_credentials":  "same_site",
		"http.redirect_keep_headers": []string{"X-Api-Key"},
	}}
	request, rejected := settings.FromBlock(settings.Schema(), settings.LayerRequest, "request", map[string]any{
		"http.redirect_credentials":  "keep",
		"http.redirect_keep_headers": []any{"Authorization"},
	})
	if len(rejected) != 2 {
		t.Fatalf("a request file must not set the redirect settings, diags %v", rejected)
	}

	forRequest := newConfig(settings.Resolve(settings.Schema(), user, request))
	elsewhere := newConfig(settings.Resolve(settings.Schema(), user))
	defaults := newConfig(settings.Resolve(settings.Schema()))

	if forRequest.redirectCreds != "same_site" || !slices.Equal(forRequest.redirectKeep, []string{"X-Api-Key"}) {
		t.Errorf("request layer: %q %v", forRequest.redirectCreds, forRequest.redirectKeep)
	}
	if elsewhere.redirectCreds != "same_site" {
		t.Errorf("user layer: %q", elsewhere.redirectCreds)
	}
	if defaults.redirectCreds != "strip" || len(defaults.redirectKeep) != 0 {
		t.Errorf("defaults: %q %v", defaults.redirectCreds, defaults.redirectKeep)
	}
}
