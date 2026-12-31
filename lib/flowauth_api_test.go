// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Before: only a flow authentication could be tried; the others said they run no flow.
func TestTryAuth_Given_an_unknown_name_or_an_incomplete_scheme_When_tried_Then_it_says_why(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	c, _ := w.loadedCollection(target.Collection)
	c.Auths = append(c.Auths, model.NamedAuth{Meta: model.Meta{Name: "plain"}, Auth: model.Auth{Type: model.AuthAPIKey}})
	w.mu.Lock()
	for i := range w.collections {
		if w.collections[i].Manifest.ID == target.Collection {
			w.collections[i] = c
		}
	}
	w.mu.Unlock()

	_, errCollection := w.Flows().TryAuth(t.Context(), "nope", "x", "")
	_, errAuth := w.Flows().TryAuth(t.Context(), target.Collection, "missing", "")
	trial, err := w.Flows().TryAuth(t.Context(), target.Collection, "plain", "")

	var le *diag.ListError
	if errCollection == nil || !errors.As(errAuth, &le) || le.List[0].Code != diag.CodeAuthUnknown {
		t.Fatalf("errors %v %v", errCollection, errAuth)
	}
	if err != nil || trial.OK || trial.Detail == "" {
		t.Fatalf("trial %+v err %v", trial, err)
	}
}

// Before: nothing said what a key authentication would add, or that it would work, without sending a request; and then
// a key that no server had seen was reported as working.
func TestTryAuth_Given_keys_and_a_grant_that_needs_a_person_When_tried_Then_one_is_ready_and_the_other_is_not_started(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := overlayLoginTarget(t, w)
	c, _ := w.loadedCollection(target.Collection)
	c.Auths = append(c.Auths,
		model.NamedAuth{Meta: model.Meta{Name: "key"}, Auth: model.Auth{Type: model.AuthAPIKey, Params: []model.KeyValue{{Key: "name", Value: "X-Key"}, {Key: "value", Value: "fake-value-for-tests"}}}},
		model.NamedAuth{Meta: model.Meta{Name: "person"}, Auth: model.Auth{Type: model.AuthOAuth2, Params: []model.KeyValue{
			{Key: "grant", Value: "device_code"}, {Key: "token_url", Value: "http://127.0.0.1:1/token"}, {Key: "device_url", Value: "http://127.0.0.1:1/device"}, {Key: "client_id", Value: "tv"}}}})
	w.mu.Lock()
	for i := range w.collections {
		if w.collections[i].Manifest.ID == target.Collection {
			w.collections[i] = c
		}
	}
	w.mu.Unlock()

	key, errKey := w.Flows().TryAuth(t.Context(), target.Collection, "key", "")
	person, errPerson := w.Flows().TryAuth(t.Context(), target.Collection, "person", "")

	if errKey != nil || !key.OK || len(key.Items) != 1 || key.Items[0].Name != "X-Key" || strings.Contains(key.Items[0].Value, "fake-value-for-tests") {
		t.Fatalf("key %+v err %v", key, errKey)
	}
	if key.Proof != engine.ProofBuilt || person.Proof != "" {
		t.Fatalf("a key is only built here, and a failed trial proves nothing: %q %q", key.Proof, person.Proof)
	}
	if errPerson != nil || person.OK || !strings.Contains(person.Detail, "nobody has signed in yet") {
		t.Fatalf("person %+v err %v", person, errPerson)
	}
}
