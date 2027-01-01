// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: a secret could be stored in one environment at a time, and nothing said which others had it.
func TestSecretsService_Keep_Given_some_environments_Then_only_those_get_the_value(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Environments = []model.Environment{{Name: "local", File: "l"}, {Name: "staging", File: "s"}, {Name: "prod", File: "p"}}
	backend := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(backend, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	problem := app.Secrets().Keep("hook_token", []bridge.SecretValueView{
		{Environment: "local", Value: "fake-local"}, {Environment: "staging", Value: "fake-staging"}, {Environment: "prod"},
	})

	if problem != "" {
		t.Fatal(problem)
	}
	states := map[string]string{}
	for _, p := range app.Secrets().Places("hook_token") {
		states[p.Environment] = p.State
	}
	if states["local"] != "stored" || states["staging"] != "stored" || states["prod"] != "absent" {
		t.Errorf("states %v", states)
	}
	if bad := app.Secrets().Keep("no spaces", nil); bad == "" {
		t.Error("a bad name was accepted")
	}
}
