// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// listenFlow opens an empty flow in a collection that has a WebSocket request that receives (R-watch), one that only
// sends (R-send), an MQTT 3.1.1 subscription (R-old) and a plain HTTP request (R1).
func listenFlow(t *testing.T) (*bridge.FlowService, bridge.FlowView, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	ws := func(a model.Async) []model.RequestVersion {
		a.Server = "ws://h"
		return []model.RequestVersion{{Label: "1", Async: &a}}
	}
	c.Requests = append(c.Requests,
		model.Request{Meta: model.Meta{ID: "R-watch", Name: "Watch events"}, Path: "events/watch", File: "/c/requests/events/watch.req.yaml", Versions: ws(model.Async{Protocol: "ws", Receive: &model.AsyncReceive{Count: 1}})},
		model.Request{Meta: model.Meta{ID: "R-send", Name: "Publish"}, Path: "events/publish", File: "/c/requests/events/publish.req.yaml", Versions: ws(model.Async{Protocol: "ws", Send: &model.AsyncSend{}})},
		model.Request{Meta: model.Meta{ID: "R-old", Name: "Old broker"}, Path: "events/old", File: "/c/requests/events/old.req.yaml", Versions: ws(model.Async{Protocol: "mqtt", Receive: &model.AsyncReceive{Count: 1}, Binding: []model.KeyValue{{Key: "version", Value: "3.1.1"}}})},
	)
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Listen"}, Path: "listen", File: "/c/flows/listen.arazzo.yaml"}}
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

func TestAddRequestStep_Given_a_request_that_receives_Then_the_new_step_keeps_listening_under_a_name_of_its_own(t *testing.T) {
	// Before: a new step waited for a count of messages and the connection was gone, so a flow that sent something
	// while watching had to run the two side by side.
	flows, v, pub := listenFlow(t)

	first, err1 := flows.AddRequestStep(v.Node, "R-watch")
	second, err2 := flows.AddRequestStep(v.Node, "R-watch")
	flows.Select(v.Node, first)
	one := lastView(pub).Form.Step.Call
	flows.Select(v.Node, second)
	two := lastView(pub).Form.Step.Call

	if err1 != nil || err2 != nil || !one.Listen || one.Open != "watch" || !one.CanListen {
		t.Fatalf("first %+v (%v)", one, err1)
	}
	if !two.Listen || two.Open != "watch-2" {
		t.Fatalf("a second step must not take the first one's name: %+v", two)
	}
}

func TestAddRequestStep_Given_a_request_that_cannot_listen_Then_the_new_step_is_a_plain_one(t *testing.T) {
	flows, v, pub := listenFlow(t)

	var calls []*bridge.Call
	for _, id := range []string{"R-send", "R-old", "R1"} {
		step, err := flows.AddRequestStep(v.Node, id)
		if err != nil {
			t.Fatal(err)
		}
		flows.Select(v.Node, step)
		calls = append(calls, lastView(pub).Form.Step.Call)
	}

	for i, c := range calls {
		if c.Listen || c.Open != "" || c.CanListen {
			t.Errorf("step %d: %+v, want a plain step (a send, MQTT 3.1.1 and HTTP cannot keep listening)", i, c)
		}
	}
}

func TestSetListen_Given_a_step_that_waits_Then_turning_it_on_names_a_connection_and_off_keeps_the_name(t *testing.T) {
	// A step already in a flow keeps waiting until someone turns the option on.
	flows, v, pub := listenFlow(t)
	step, _ := flows.AddRequestStep(v.Node, "R-watch")
	flows.Select(v.Node, step)
	flows.SetListen(v.Node, false)
	_ = flows.SetText(v.Node, "open", "")
	plain := lastView(pub).Form.Step.Call

	flows.SetListen(v.Node, true)
	on := lastView(pub).Form.Step.Call
	flows.SetListen(v.Node, false)
	off := lastView(pub).Form.Step.Call

	if plain.Listen || plain.Open != "" {
		t.Fatalf("plain %+v", plain)
	}
	if !on.Listen || on.Open != "watch" {
		t.Fatalf("on %+v", on)
	}
	if off.Listen || off.Open != "watch" {
		t.Fatalf("off %+v: turning it off must leave the name", off)
	}
}
