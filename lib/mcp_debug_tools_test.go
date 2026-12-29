// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// dbgSecretSentinel is the value of the fixture's secret: it must never appear in any output.
const dbgSecretSentinel = "sentinel-secret-value-7431"

type dbgFx struct {
	t    *testing.T
	w    *Workspace
	m    *mcpTools
	call func(name, args string) (string, *mcp.Failure)
}

// dbgFixture is the demo collection with requests that fail in known ways, and an environment (staging) that sets a
// variable (region) the local one does not.
func dbgFixture(t *testing.T, o MCPOptions) dbgFx {
	t.Helper()
	w := demoWorkspace(t)
	if err := w.Secrets().Set("local", "password", dbgSecretSentinel); err != nil {
		t.Fatal(err)
	}
	col := w.Collections().List()[0].Manifest.ID
	add := func(path string, v model.RequestVersion) {
		target, err := w.Requests().New(col, path)
		if err != nil {
			t.Fatal(err)
		}
		r := requestOf(t, w, target)
		v.Label = r.Versions[0].Label
		r.Versions[0], r.Default = v, ""
		if err := w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
			t.Fatal(err)
		}
	}
	add("probe/missing", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/status/404", Assert: []string{"status == 200"}})
	add("probe/echo", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo?n={{with.n}}"})
	add("probe/region", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo?r={{env.region}}"})
	add("probe/secret", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/echo", Headers: []model.KeyValue{{Key: "X-Token", Value: "{{secret.password}}"}}, Assert: []string{"status == 500"}})
	for _, e := range w.Environments().List() {
		if e.Name == "staging" {
			e.Vars = append(e.Vars, model.EnvVar{Name: "region", Value: "eu"})
			if err := w.Environments().Save(e, SaveOptions{}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if o.AllowEnvs == nil {
		o.AllowEnvs = []string{AllEnvs}
	}
	m, err := newMCPTools(w, o)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]mcp.Tool{}
	for _, tl := range m.tools() {
		byName[tl.Name] = tl
	}
	fx := dbgFx{t: t, w: w, m: m}
	fx.call = func(name, args string) (string, *mcp.Failure) {
		tl, ok := byName[name]
		if !ok {
			t.Fatalf("no tool %s", name)
		}
		res, err := tl.Handler(t.Context(), json.RawMessage(args))
		var f *mcp.Failure
		if errors.As(err, &f) {
			return f.Text(), f
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return res.Text, nil
	}
	return fx
}

// ok calls a tool that must succeed and returns its result as a map.
func (fx dbgFx) ok(name, args string) map[string]any {
	fx.t.Helper()
	text, f := fx.call(name, args)
	if f != nil {
		fx.t.Fatalf("%s %s: %s", name, args, text)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		fx.t.Fatalf("%s: not JSON: %v\n%s", name, err, text)
	}
	return out
}

func (fx dbgFx) addFlow(path string, nodes []model.Node) FlowTarget {
	fx.t.Helper()
	col := fx.w.Collections().List()[0].Manifest.ID
	ft, err := fx.w.Flows().New(col, path)
	if err != nil {
		fx.t.Fatal(err)
	}
	fx.saveFlow(ft, path, nodes)
	return ft
}

func (fx dbgFx) saveFlow(ft FlowTarget, path string, nodes []model.Node) {
	fx.t.Helper()
	fl := model.Flow{Meta: model.Meta{ID: ft.Flow, Name: path}, Path: path, Nodes: nodes}
	if err := fx.w.Flows().Save(ft, fl, SaveOptions{}); err != nil {
		fx.t.Fatal(err)
	}
}

func (fx dbgFx) requestNode(id, path string, with ...model.KeyValue) model.Node {
	fx.t.Helper()
	c := fx.w.Collections().List()[0]
	for _, r := range c.Requests {
		if r.Path == path {
			return model.Node{ID: id, Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}, With: with}}
		}
	}
	fx.t.Fatalf("no request %s", path)
	return model.Node{}
}

func dbgNextTools(out map[string]any) []string {
	var names []string
	next, _ := out["next"].([]any)
	for _, n := range next {
		names = append(names, n.(map[string]any)["tool"].(string))
	}
	return names
}

func TestMCPSend_Given_a_variable_no_environment_defines_When_sent_Then_the_failure_names_it_and_nothing_goes_out(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	text, f := fx.call("flowi_send", `{"request":"probe/echo","env":"local"}`)

	// Before: the send came back as a result whose problems held the raw text of the diagnostic.
	if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Message, "`with.n`") || !strings.Contains(f.Message, "was not sent") {
		t.Fatalf("%s", text)
	}
	if !strings.Contains(text, "with.n") || !strings.Contains(text, "next: flowi_explain") {
		t.Errorf("the failure says how to pass the value and what to call next:\n%s", text)
	}
}

func TestMCPSend_Given_a_variable_only_staging_defines_When_sent_in_local_Then_staging_is_suggested_with_a_ready_call(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	text, f := fx.call("flowi_send", `{"request":"probe/region","env":"local"}`)

	if f == nil || len(f.Suggest) == 0 || f.Suggest[0] != "staging" || !strings.Contains(f.Message, "`env.region`") {
		t.Fatalf("%s", text)
	}
	if !strings.Contains(text, `next: flowi_send {"env":"staging","request":"probe/region"}`) {
		t.Errorf("a ready call with the environment that defines it was expected:\n%s", text)
	}
}

func TestMCPSend_Given_the_environment_is_not_allowed_Then_it_is_not_suggested(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowEnvs: []string{"local"}})

	_, f := fx.call("flowi_send", `{"request":"probe/region","env":"local"}`)

	if f == nil || len(f.Suggest) != 0 {
		t.Errorf("staging is not allowed for this server, so it is not offered: %+v", f)
	}
}

func TestMCPExplain_Given_a_request_never_sent_Then_it_says_so_and_what_a_send_would_miss(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	out := fx.ok("flowi_explain", `{"request":"probe/echo"}`)

	if out["status"] != "no_record" || !strings.Contains(out["verdict"].(string), "with.n") {
		t.Fatalf("%v", out)
	}
	und := out["undefined"].([]any)
	if len(und) != 1 || und[0].(map[string]any)["kind"] != "with" {
		t.Errorf("undefined: %v", und)
	}
	if next := dbgNextTools(out); next[0] != "flowi_explain" {
		t.Errorf("next: %v", next)
	}
}
