// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type published struct {
	mu    sync.Mutex // the session writer emits notices from its own goroutine
	names []string
	last  map[string]any
}

func (p *published) emit(name string, data any) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.names = append(p.names, name)
	if p.last == nil {
		p.last = map[string]any{}
	}
	p.last[name] = data
}

func fixture(t *testing.T) (*bridge.App, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	return app, pub
}

func findNode(nodes []bridge.TreeNode, kind string) (bridge.TreeNode, bool) {
	for _, n := range nodes {
		if n.Kind == kind {
			return n, true
		}
		if c, ok := findNode(n.Children, kind); ok {
			return c, true
		}
	}
	return bridge.TreeNode{}, false
}

func openSignup(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	app, pub := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return flows, v, pub
}

func lastView(pub *published) bridge.FlowView { return pub.last["flow"].(bridge.FlowView) }

// order is the step ids of a view, in the order the cards are laid out.
func order(v bridge.FlowView) string {
	var ids []string
	for _, u := range v.Diagram.Units {
		ids = append(ids, u.Nodes...)
	}
	return strings.Join(ids, ",")
}

func openRunnable(t *testing.T, events []engine.Event) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	return openRunnableEnding(t, events, engine.StatusPassed)
}

// openRunnableEnding is openRunnable for a run that ends with status.
func openRunnableEnding(t *testing.T, events []engine.Event, status engine.Status) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log"},
	}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}, NextRun: &vmtest.Running{EventList: events, Result: engine.RunResult{Status: status, RunID: "r1", Seed: 7}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return flows, v, pub
}

func openLogin(t *testing.T) (*bridge.RequestService, bridge.RequestView, *published, *vmtest.Backend) {
	t.Helper()
	reqs, v, pub, _, b := openLoginWith(t)
	return reqs, v, pub, b
}

// openLoginWith is openLogin that also returns the app (to pick an environment).
func openLoginWith(t *testing.T) (*bridge.RequestService, bridge.RequestView, *published, *bridge.App, *vmtest.Backend) {
	t.Helper()
	return openLoginOptions(t)
}

// openLoginOptions is openLoginWith for an app built with opts.
func openLoginOptions(t *testing.T, opts ...bridge.Option) (*bridge.RequestService, bridge.RequestView, *published, *bridge.App, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Values = map[string]any{"defaults.environment": "staging"}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Seed: 7,
		Record: &engine.Record{Status: 200, Version: "1", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": true}}}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit, opts...)
	app.Start(t.Context())
	var node bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children { // requests > auth
		for _, c := range n.Children {
			if c.Label == "Login" {
				node = c
			}
		}
	}
	reqs := app.Requests()
	v, err := reqs.Open(node.ID)
	if err != nil {
		t.Fatalf("%v (node %+v)", err, node)
	}
	return reqs, v, pub, app, b
}

func openTwoUnits(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	return openPair(t, nil)
}

// openPair is openTwoUnits with login waiting for loginNeeds (a file written by hand may make it wait for a later step).
func openPair(t *testing.T, loginNeeds []string) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Pair"}, Path: "pair", File: "/c/flows/pair.arazzo.yaml", Nodes: []model.Node{
		{ID: "login", Type: "request", Needs: loginNeeds, Request: &model.RequestCall{Request: model.Ref{ID: "R1", Path: "auth/login"}}},
		{ID: "wait", Type: "delay", Params: []model.Field{{Key: "duration", Value: "1s"}}},
		{ID: "verify", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "R2", Path: "auth/verify"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app.Flows(), v, pub
}

func countCalls(b *vmtest.Backend, call string) int {
	n := 0
	for _, c := range b.CallLog() {
		if c == call {
			n++
		}
	}
	return n
}

// await polls until cond holds, for at most a few seconds (the runner changes state on
// its own goroutines, and the app's actor runs what they post).
func await(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		runtime.Gosched()
	}
}

func paramOf(v bridge.FlowView, name string) string {
	for _, p := range v.Form.Step.Params {
		if p.Name == name {
			return p.Value
		}
	}
	return ""
}

func lastViewOr(pub *published, v bridge.FlowView) bridge.FlowView {
	if got, ok := pub.last["flow"].(bridge.FlowView); ok {
		return got
	}
	return v
}
