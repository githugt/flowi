// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// Before: n/a. "Try it" says why there is nothing to try instead of running something else.
func TestTryFlowAuth_should_refuse_an_unknown_collection_or_authentication_and_say_when_the_scheme_runs_no_flow(t *testing.T) {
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
