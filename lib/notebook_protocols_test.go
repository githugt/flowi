// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"strings"
	"testing"
)

// protocolRequests is one request of every kind that is not plain HTTP, none of which needs a server to be read.
func protocolRequests() map[string]string {
	head := func(id, name string) string { return "id: " + id + "\nname: " + name + "\nversions:\n  \"1\":\n" }
	return map[string]string{
		"graphql/query": head("01JA00000000000000000001A1", "A query") + "    method: POST\n    url: http://localhost:1/graphql\n    body:\n      graphql:\n        query: \"{ a }\"\n",
		"graphql/ticks": head("01JA00000000000000000001A2", "Ticks") + "    method: POST\n    url: http://localhost:1/graphql\n    body:\n      graphql:\n        query: \"subscription S { tick }\"\n        operation: S\n",
		"grpc/get":      head("01JA00000000000000000001A3", "Get") + "    grpc:\n      server: grpc://localhost:1\n      method: shop.Shop/Get\n      body:\n        json: '{\"id\": \"1\"}'\n",
		"live/socket":   head("01JA00000000000000000001A4", "Socket") + "    async:\n      protocol: ws\n      server: ws://localhost:1\n      channel: /\n      receive:\n        count: 1\n",
		"live/events":   head("01JA00000000000000000001A5", "Events") + "    async:\n      protocol: sse\n      server: http://localhost:1\n      channel: /events\n      receive:\n        count: 1\n",
		"bus/ping":      head("01JA00000000000000000001A6", "Ping") + "    async:\n      protocol: mqtt\n      server: mqtt://localhost:1\n      channel: ping\n      send:\n        body:\n          text: hi\n",
		"db/users":      head("01JA00000000000000000001A7", "Users") + "    dataset:\n      driver: sqlite\n      server: shop.db\n      query: SELECT * FROM users\n",
		"data/people":   head("01JA00000000000000000001A8", "People") + "    file:\n      format: csv\n      path: data/people.csv\n      query: SELECT * FROM people\n",
	}
}

const protocolsNotebook = "# Every kind\n\n" +
	"```flowi\nname: query\nrequest: graphql/query\n```\n\n" +
	"```flowi\nname: ticks\nrequest: graphql/ticks\n```\n\n" +
	"```flowi\nname: get\nrequest: grpc/get\n```\n\n" +
	"```flowi\nname: socket\nrequest: live/socket\n```\n\n" +
	"```flowi\nname: events\nrequest: live/events\n```\n\n" +
	"```flowi\nname: ping\nrequest: bus/ping\n```\n\n" +
	"```flowi\nname: users\nrequest: db/users\n```\n\n" +
	"```flowi\nname: people\nrequest: data/people\n```\n"

func TestNotebooks_Given_requests_of_every_kind_Then_a_notebook_over_them_has_no_problems_and_every_target_knows_its_kind(t *testing.T) {
	// Before: n/a. The notebook tests used HTTP requests, and the one GraphQL query of the example, so what the window showed for a
	// gRPC, WebSocket, MQTT or database request (a grey REQ where its verb belonged) was never in front of a test.
	w := streamWorkspace(t, protocolRequests())
	c := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(c, "every-kind", protocolsNotebook, true); err != nil {
		t.Fatal(err)
	}

	list, err := w.Notebooks().List(c)
	page, readErr := w.Notebooks().Read(c, "every-kind")
	targets, targetsErr := w.Notebooks().Targets(c)

	if err != nil || readErr != nil || targetsErr != nil {
		t.Fatal(err, readErr, targetsErr)
	}
	if len(list) != 1 || list[0].Blocks != 8 || list[0].Problems != 0 {
		t.Errorf("list %+v", list)
	}
	for _, b := range page.Blocks {
		if b.Problem != "" {
			t.Errorf("block %s: %s", b.Name, b.Problem)
		}
	}
	kind := map[string]string{}
	for _, tg := range targets {
		v := tg.Version
		switch {
		case v.GRPC != nil:
			kind[tg.Path] = "grpc"
		case v.Async != nil:
			kind[tg.Path] = v.Async.Protocol
		case v.SQL() != nil && v.File != nil:
			kind[tg.Path] = "file"
		case v.SQL() != nil:
			kind[tg.Path] = "database"
		case v.IsSubscription():
			kind[tg.Path] = "subscription"
		case v.Body.GraphQL != nil:
			kind[tg.Path] = "graphql"
		}
	}
	want := map[string]string{"graphql/query": "graphql", "graphql/ticks": "subscription", "grpc/get": "grpc", "live/socket": "ws", "live/events": "sse", "bus/ping": "mqtt", "db/users": "database", "data/people": "file"}
	for path, k := range want {
		if kind[path] != k {
			t.Errorf("%s is a %q, want %q (all: %v)", path, kind[path], k, kind)
		}
	}
}

func TestNotebooksRun_Given_blocks_over_requests_of_every_kind_Then_each_fails_on_its_own_and_none_stops_the_page(t *testing.T) {
	// Before: n/a. A block over a request that is not plain HTTP was never run in a test, so nothing showed that the page of a
	// collection whose server is not there fails block by block, with a reason, instead of stopping at the first or crashing.
	w := streamWorkspace(t, protocolRequests())
	c := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(c, "every-kind", protocolsNotebook, true); err != nil {
		t.Fatal(err)
	}

	run, err := w.Notebooks().Run(t.Context(), c, "every-kind", NotebookRunOptions{})

	if err != nil {
		t.Fatal(err)
	}
	if len(run.Results) != 8 || run.Passed != 0 {
		t.Fatalf("results %d, passed %d: %+v", len(run.Results), run.Passed, run.Results)
	}
	for i, r := range run.Results {
		if r.Status == "passed" || strings.TrimSpace(strings.Join(r.Lines, " ")) == "" {
			t.Errorf("block %d did not fail with a reason: %+v", i, r)
		}
	}
}
