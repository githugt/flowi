// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

func templateRequest(t *testing.T, w *Workspace, path string, v model.RequestVersion) string {
	t.Helper()
	rt := newSeedRequest(t, w, path)
	_, r, _ := w.requestFor(rt)
	v.Label = r.Versions[0].Label
	r.Versions[0] = v
	if err := w.Requests().Save(rt, r, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := w.Requests().SeedHooks(rt); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTemplates_should_make_flows_that_validate_and_pass(t *testing.T) {
	var polls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/bad"):
			rw.WriteHeader(http.StatusBadRequest)
		case strings.HasPrefix(r.URL.Path, "/slow") && polls.Add(1) < 2:
			_, _ = rw.Write([]byte(`{"status":"pending"}`))
			return
		}
		_, _ = rw.Write([]byte(`{"access_token":"tok","refresh_token":"ref","expires_in":60,"id":"7","status":"ready","rows":[{"n":1},{"n":2}]}`))
	}))
	t.Cleanup(srv.Close)
	w := demoWorkspace(t)
	flow, _ := onboardingFlow(t, w)
	get := func(path, url string) string {
		return templateRequest(t, w, path, model.RequestVersion{Method: "GET", URL: srv.URL + url})
	}
	ok, bad, slow := get("tpl/ok", "/ok"), get("tpl/bad", "/bad"), get("tpl/slow", "/slow")
	listen := templateRequest(t, w, "tpl/listen", model.RequestVersion{Async: &model.Async{
		Protocol: model.ProtocolWS, Server: "ws://127.0.0.1:1", Channel: "events", Receive: &model.AsyncReceive{},
	}})
	values := map[string]map[string]string{
		"sign-in-then-call":  {"sign_in": ok, "call": ok},
		"token-sign-in":      {"sign_in": ok},
		"token-refresh":      {"refresh": ok},
		"create-read-delete": {"create": ok, "read": ok, "delete": ok},
		"positive-negative":  {"good": ok, "bad": bad},
		"data-driven":        {"rows": ok, "call": ok},
		"poll-until-ready":   {"check": slow},
		"retry-with-wait":    {"call": ok},
		"publish-and-await":  {"subscribe": listen, "publish": ok},
	}
	if len(values) != len(blueprint.Templates()) {
		t.Fatalf("a template has no case: %d templates", len(blueprint.Templates()))
	}

	for _, tpl := range blueprint.Templates() {
		name := strings.TrimPrefix(tpl.Path, "templates/")
		t.Run(name, func(t *testing.T) {
			bt, err := w.Blueprints().Find(string(tpl.ID), "")
			if err != nil {
				t.Fatal(err)
			}
			made, err := w.Blueprints().NewFlow(bt, flow.Collection, "made/"+name, values[name])
			if err != nil {
				t.Fatal(err)
			}
			if diags := w.Maintenance().Validate(); diags.HasErrors() {
				t.Fatalf("errors after instantiating: %v", diags)
			}
			if name == "publish-and-await" {
				return // needs a broker; the connection rules are what validation checks
			}
			inputs := map[string]string{}
			if name == "token-refresh" {
				inputs["refresh_token"] = "ref"
			}
			run, err := w.Flows().Run(context.Background(), made, RunOptions{Env: "local", Inputs: inputs})
			if err != nil {
				t.Fatal(err)
			}
			go func() {
				for range run.Events() {
				}
			}()
			res := run.Wait()
			if res.Status != engine.StatusPassed {
				t.Fatalf("status %v diags %v", res.Status, res.Diags)
			}
			if strings.HasPrefix(name, "token-") && !strings.Contains(fmt.Sprintf("%v", res.Report), "tok") {
				t.Fatalf("outputs %+v", res.Report)
			}
		})
	}
}
